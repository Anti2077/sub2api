package service

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/pkg/asyncvideo"
)

var (
	ErrVideoExpired      = errors.New("video expired")
	ErrVideoPriceChanged = errors.New("video price changed")
	ErrVideoConflict     = errors.New("video idempotency conflict")
	ErrVideoUnavailable  = errors.New("video capacity or funds unavailable")
	ErrVideoNotFound     = errors.New("video not found")
)

type VideoJob struct {
	Variant, Digest                                              string
	Width, Height, ReferenceSeconds                              int
	Spend                                                        *float64
	VendorResolvedModel                                          string
	MonoMedia                                                    bool
	ExpiresAt                                                    int64
	RefundedCNY                                                  float64
	ID, Token, Hash, Fingerprint, Model, Resolution, Unit, Ratio string
	UserID, KeyID, GroupID, AccountID                            int64
	Seconds, Attempts                                            int
	Multiplier                                                   float64
	Quote                                                        asyncvideo.Quote
	Status                                                       asyncvideo.State
	UpstreamID, Ciphertext                                       string
}

type VideoJobs interface {
	ImagePurchases
	VideoGroupIDs(context.Context) ([]int64, error)
	ListUserVideoTasks(context.Context, int64, VideoTaskFilter) (VideoTaskPage, error)
	UserVideoResult(context.Context, int64, string) (VideoJob, error)
	ListVideoOrders(ctx context.Context, q, status, before string) (VideoOrderPage, error)
	FindVideo(ctx context.Context, user, key, group int64, id, token string) (VideoJob, error)
	ReserveVideo(ctx context.Context, j VideoJob) (VideoJob, bool, error)
	ClaimVideo(ctx context.Context) (VideoJob, error)
	UpdateVideo(ctx context.Context, j VideoJob, status asyncvideo.State, upstream, ciphertext string) (VideoJob, error)
}
