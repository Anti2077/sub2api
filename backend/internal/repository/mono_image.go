package repository

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The claim is committed before submission. The user scope survives key or account changes.
func (r *videoJobs) ClaimImagePurchase(ctx context.Context, p service.ImagePurchase) (bool, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO image_purchase_receipts
 (request_id,user_id,api_key_id,group_id,account_id,token_hash,model,requested_size,state)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'submitting')
 ON CONFLICT(user_id,token_hash) DO NOTHING`, p.RequestID, p.UserID, p.KeyID, p.GroupID, p.AccountID, p.TokenHash, p.Model, p.Size)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (r *videoJobs) RecordImagePurchase(ctx context.Context, p service.ImagePurchase) error {
	res, err := r.db.ExecContext(ctx, `UPDATE image_purchase_receipts SET
 upstream_id=COALESCE(upstream_id,NULLIF($2,'')),purchase_cny=COALESCE($3,purchase_cny),
 upstream_expires_at=COALESCE(NULLIF($4::bigint,0),upstream_expires_at),
 output_width=NULLIF($5,0),output_height=NULLIF($6,0),state=$7,updated_at=now()
 WHERE request_id=$1 AND state IN ('submitting','acknowledged')
 AND (upstream_id IS NULL OR upstream_id=$2)`, p.RequestID, p.UpstreamID, p.Cost, p.Expires, p.Width, p.Height, p.State)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("image purchase receipt conflict")
	}
	return nil
}
