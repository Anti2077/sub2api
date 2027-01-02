package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Private supplier ledger. Only a validated result enters customer billing.
type ImagePurchase struct {
	RequestID, TokenHash, Model, Size, UpstreamID, State string
	UserID, KeyID, GroupID, AccountID, Expires           int64
	Width, Height                                        int
	Cost                                                 *float64
}

type ImagePurchases interface {
	ClaimImagePurchase(context.Context, ImagePurchase) (bool, error)
	RecordImagePurchase(context.Context, ImagePurchase) error
}

const monoRequestHeader = "X-Image-Request-Id"

var ErrImageReconcile = errors.New("image request already submitted or requires reconciliation; do not resubmit")

func (r *OpenAIImagesRequest) IsMonoImage() bool {
	return r != nil && (r.mono != nil || isMonoImageModel(r.Model))
}

func monoToken(h http.Header) string {
	v := h.Values(monoRequestHeader)
	if len(v) != 1 {
		return ""
	}
	id, e := uuid.Parse(v[0])
	if e != nil || id.Version() != 4 || id.Variant() != uuid.RFC4122 || id.String() != v[0] {
		return ""
	}
	return HashIdempotencyKey(v[0])
}

func (p *ImagePurchase) save(ctx context.Context, store ImagePurchases, state string) error {
	p.State = state
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := store.RecordImagePurchase(persist, *p); err != nil {
		// Never log the payload, credential, signed media link or database error.
		slog.Error("image receipt persistence failed", "request_id", p.RequestID, "state", state)
		return ErrImageReconcile
	}
	return nil
}

// Decode identity and spend separately from media, even for a failed HTTP status
// or an invalid result. A poll cannot replace the original task identifier.
func (p *ImagePurchase) capture(data []byte, key string) bool {
	var receipt struct {
		ID      string          `json:"id"`
		Usage   json.RawMessage `json:"usage"`
		Expires json.RawMessage `json:"expires_at"`
	}
	if json.Unmarshal(data, &receipt) != nil || !monoImageID.MatchString(receipt.ID) || strings.Contains(receipt.ID, key) || (p.UpstreamID != "" && p.UpstreamID != receipt.ID) {
		return false
	}
	p.UpstreamID = receipt.ID
	var expires int64
	if json.Unmarshal(receipt.Expires, &expires) == nil && expires > 0 {
		p.Expires = expires
	}
	var u struct {
		Currency string   `json:"currency"`
		Cost     *float64 `json:"cost_rmb"`
	}
	if json.Unmarshal(receipt.Usage, &u) == nil && u.Currency == "CNY" && u.Cost != nil && *u.Cost >= 0 && *u.Cost < 1e8 && !math.IsInf(*u.Cost, 0) && (p.Cost == nil || *u.Cost > *p.Cost) {
		p.Cost = u.Cost
	}
	return true
}
