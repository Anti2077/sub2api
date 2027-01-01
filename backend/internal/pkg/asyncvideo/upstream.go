package asyncvideo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type State string

const (
	Queued    State = "queued"
	Running   State = "in_progress"
	Completed State = "completed"
	Failed    State = "failed"
	Unknown   State = "unknown"
)

// Result contains no raw vendor errors, prompts or credentials.
type Result struct {
	ID            string
	Spend         *float64
	Model         string
	ResolvedModel string
	Status        State
	URL           string
	ExpiresAt     int64
	RefundedCNY   float64
}

type Transport func(*http.Request) (*http.Response, error)

var (
	ErrUncertain = errors.New("video result unavailable")
	resolvedName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	taskID       = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.:-]{0,255}$`)
)

// Exchange submits exactly once (input != nil) or checks an existing order.
// The caller supplies the gateway's public-host-only, no-redirect transport.
// An ambiguous POST is never automatically submitted again.
func Exchange(ctx context.Context, do Transport, base, key, id string, input *Request) (Result, error) {
	return ExchangeProtocol(ctx, do, base, key, id, input, IsMono(base))
}

// ExchangeProtocol uses the same selected contract for submission and polling.
func ExchangeProtocol(ctx context.Context, do Transport, base, key, id string, input *Request, receipts bool) (Result, error) {
	endpoint, err := Endpoint(base)
	if err != nil || do == nil || strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
		return Result{}, ErrConfig
	}
	var body io.Reader
	method := http.MethodGet
	if input != nil {
		if id != "" {
			return Result{}, ErrRequest
		}
		method = http.MethodPost
		b, err := json.Marshal(input)
		if err != nil {
			return Result{}, ErrRequest
		}
		if _, err = Decode(b); err != nil {
			return Result{}, err
		}
		if input.VariantID != "" || len(input.Assets) > 0 {
			if !receipts {
				return Result{}, ErrRequest
			}
			b, err = input.supplierBody()
			if err != nil {
				return Result{}, err
			}
		}
		body = bytes.NewReader(b)
	} else {
		if !taskID.MatchString(id) {
			return Result{}, ErrRequest
		}
		endpoint += "/" + id
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return Result{}, ErrConfig
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
		req.GetBody = nil
	}
	resp, err := do(req)
	if err != nil || resp == nil || resp.Body == nil {
		return Result{Status: Unknown}, ErrUncertain
	}
	defer func() { _ = resp.Body.Close() }()
	const limit = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return Result{Status: Unknown}, ErrUncertain
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// A valid handle takes precedence over an HTTP rejection. Only an
		// explicit, final refund can release this hold without a GET.
		if receipts {
			r, e := parseResult(data, id)
			if strings.Contains(r.ResolvedModel, key) {
				r.ResolvedModel = ""
			}
			if e == nil && r.ID != "" {
				if strings.Contains(r.ID, key) {
					return Result{Status: Unknown}, ErrUncertain
				}
				if r.RefundedCNY > 0 && r.Status == Failed && (input != nil || monoPollIdentity(data, id)) {
					return r, nil
				}
				if input != nil {
					return Result{ID: r.ID, Status: Running, ResolvedModel: r.ResolvedModel}, nil
				}
			}
		}
		// Only definite validation/auth refusals release a hold. In particular
		// a 408, 409, 429, gateway error or failed poll is not a failed job.
		if input != nil {
			switch resp.StatusCode {
			case 400, 401, 403, 404, 405, 413, 415, 422:
				return Result{Status: Failed}, nil
			}
		}
		return Result{Status: Unknown}, ErrUncertain
	}
	if id != "" && receipts {
		// Never infer a terminal MonoAI task from a response without its own ID.
		if !monoPollIdentity(data, id) {
			return Result{Status: Unknown}, ErrUncertain
		}
	}
	result, err := parseResult(data, id)
	if !receipts || strings.Contains(result.ResolvedModel, key) {
		result.ResolvedModel = ""
	}
	if strings.Contains(result.URL, key) || strings.Contains(result.ID, key) {
		return Result{Status: Unknown}, ErrUncertain
	}
	return result, err
}

func monoPollIdentity(data []byte, id string) bool {
	var identity struct {
		ID string `json:"id"`
	}
	return json.Unmarshal(data, &identity) == nil && identity.ID == id
}

func IsMono(base string) bool {
	endpoint, err := Endpoint(base)
	return err == nil && (endpoint == "https://ops.monoai.cc/v1/videos" || endpoint == "https://monoai.cc/v1/videos")
}

func parseResult(data []byte, expected string) (Result, error) {
	var wire struct {
		ID       string          `json:"id"`
		Model    string          `json:"model"`
		Usage    json.RawMessage `json:"usage"`
		TaskID   string          `json:"task_id"`
		Status   string          `json:"status"`
		URL      string          `json:"url"`
		VideoURL string          `json:"video_url"`
		Expires  json.RawMessage `json:"expires_at"`
		Resolved json.RawMessage `json:"resolved_model"`
		Billing  json.RawMessage `json:"billing"`
		Error    json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &wire) != nil || (wire.ID != "" && wire.TaskID != "" && wire.ID != wire.TaskID) {
		return Result{Status: Unknown}, ErrUncertain
	}
	if wire.ID == "" {
		wire.ID = wire.TaskID
	}
	if wire.ID == "" {
		wire.ID = expected
	}
	if !taskID.MatchString(wire.ID) || (expected != "" && expected != wire.ID) {
		return Result{Status: Unknown}, ErrUncertain
	}
	r := Result{ID: wire.ID, Model: wire.Model}
	var usage struct {
		Currency string
		Cost     *float64 `json:"cost_rmb"`
	}
	if json.Unmarshal(wire.Usage, &usage) == nil && usage.Currency == "CNY" && usage.Cost != nil && *usage.Cost >= 0 && *usage.Cost < 1e8 {
		r.Spend = usage.Cost
	}
	// Provider-reported alias is diagnostic only. It never determines the
	// requested product, media permissions, customer price or duration.
	var resolved string
	if json.Unmarshal(wire.Resolved, &resolved) == nil && resolvedName.MatchString(resolved) {
		r.ResolvedModel = resolved
	}
	state := strings.ToLower(strings.TrimSpace(wire.Status))
	// Malformed optional billing data must not discard a valid task ID.
	var billing struct {
		Status   string   `json:"status"`
		Cost     *float64 `json:"cost_rmb"`
		Refunded float64  `json:"refunded_rmb"`
	}
	var failure struct {
		Code      string `json:"code"`
		Retryable *bool  `json:"retryable"`
	}
	if (state == "" || state == "failed") && json.Unmarshal(wire.Billing, &billing) == nil && billing.Status == "refunded" && billing.Cost != nil && *billing.Cost == 0 && validRate(billing.Refunded) && json.Unmarshal(wire.Error, &failure) == nil && failure.Code == "generation_failed" && failure.Retryable != nil && !*failure.Retryable {
		r.RefundedCNY = billing.Refunded
		state = "failed"
	}
	switch state {
	case "queued", "pending", "submitted":
		r.Status = Queued
	case "processing", "running", "in_progress":
		r.Status = Running
	case "failed", "cancelled", "canceled", "failure", "expired", "rejected":
		r.Status = Failed
	case "completed", "succeeded":
		if wire.URL != "" && wire.VideoURL != "" && wire.URL != wire.VideoURL {
			return Result{ID: r.ID, Status: Running}, nil
		}
		if len(wire.Expires) > 0 && string(wire.Expires) != "null" && (json.Unmarshal(wire.Expires, &r.ExpiresAt) != nil || r.ExpiresAt <= 0) {
			return Result{ID: r.ID, Status: Running}, nil
		}
		if wire.URL == "" {
			wire.URL = wire.VideoURL
		}
		if !PublicURL(wire.URL) {
			r.Status = Running
			return r, nil
		}
		r.Status = Completed
		r.URL = wire.URL
	default:
		// A valid task identifier is enough to start polling, never to bill.
		r.Status = Running
	}
	return r, nil
}
