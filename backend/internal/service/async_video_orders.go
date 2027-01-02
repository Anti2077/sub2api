package service

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
	"github.com/google/uuid"
)

// VideoOrder is a read-only projection. Never serialize VideoJob to a panel.
type VideoOrder struct {
	ID                  string           `json:"id"`
	Username            string           `json:"username"`
	Account             string           `json:"account"`
	VendorResolvedModel string           `json:"vendor_resolved_model,omitempty"`
	Model               string           `json:"model"`
	Resolution          string           `json:"resolution"`
	Seconds             int              `json:"seconds"`
	Charge              string           `json:"amount"`
	Status              asyncvideo.State `json:"status"`
	Created             time.Time        `json:"created_at"`
	Updated             time.Time        `json:"updated_at"`
}

type VideoOrderPage struct {
	Items []VideoOrder `json:"items"`
	Next  string       `json:"next"`
}

const VideoOrderLimit = 20

func (s *OpenAIGatewayService) VideoOrders(ctx context.Context, q, status, before string) (VideoOrderPage, error) {
	q = strings.TrimSpace(q)
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > 128 || strings.IndexFunc(q, unicode.IsControl) >= 0 {
		return VideoOrderPage{}, asyncvideo.ErrRequest
	}
	switch asyncvideo.State(status) {
	case "", "submitting", asyncvideo.Queued, asyncvideo.Running, asyncvideo.Completed, asyncvideo.Failed, asyncvideo.Unknown:
	default:
		return VideoOrderPage{}, asyncvideo.ErrRequest
	}
	if before != "" {
		id, err := uuid.Parse(strings.TrimPrefix(before, "vid_"))
		if err != nil || before != "vid_"+id.String() {
			return VideoOrderPage{}, asyncvideo.ErrRequest
		}
	}
	if s == nil || s.video == nil || s.video.jobs == nil {
		return VideoOrderPage{}, ErrVideoUnavailable
	}
	return s.video.jobs.ListVideoOrders(ctx, q, status, before)
}
