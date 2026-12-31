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
	ID     string
	Status State
	URL    string
}

type Transport func(*http.Request) (*http.Response, error)

var (
	ErrUncertain = errors.New("video result unavailable")
	taskID       = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.:-]{0,255}$`)
)

// Exchange submits exactly once (input != nil) or checks an existing order.
// The caller supplies the gateway's public-host-only, no-redirect transport.
// An ambiguous POST is never automatically submitted again.
func Exchange(ctx context.Context, do Transport, base, key, id string, input *Request) (Result, error) {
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
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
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
	const limit = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return Result{Status: Unknown}, ErrUncertain
	}
	result, err := parseResult(data, id)
	if strings.Contains(result.URL, key) || strings.Contains(result.ID, key) {
		return Result{Status: Unknown}, ErrUncertain
	}
	return result, err
}

func parseResult(data []byte, expected string) (Result, error) {
	var wire struct {
		ID       string `json:"id"`
		TaskID   string `json:"task_id"`
		Status   string `json:"status"`
		URL      string `json:"url"`
		VideoURL string `json:"video_url"`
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
	r := Result{ID: wire.ID}
	switch strings.ToLower(strings.TrimSpace(wire.Status)) {
	case "queued", "pending", "submitted":
		r.Status = Queued
	case "processing", "running", "in_progress":
		r.Status = Running
	case "failed", "cancelled", "canceled", "failure", "expired", "rejected":
		r.Status = Failed
	case "completed":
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
