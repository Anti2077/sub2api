package operatingledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/shopspring/decimal"
	"time"
)

// Only equal-credit batch items use last-item remainder. Other ledger
// operations retain their existing largest-remainder policy.
func AllocateBatchCents(total decimal.Decimal, count int) ([]decimal.Decimal, error) {
	if count < 1 || count > 100 || total.IsNegative() || !total.Equal(total.Truncate(2)) {
		return nil, invalid("allocation", "invalid batch total or count")
	}
	each := total.Div(decimal.NewFromInt(int64(count))).Truncate(2)
	result := make([]decimal.Decimal, count)
	for i := range result {
		result[i] = each
	}
	result[count-1] = total.Sub(each.Mul(decimal.NewFromInt(int64(count - 1))))
	return result, nil
}

type BatchAllocation struct {
	FaceValueCNY      *string `json:"face_value_cny"`
	ReceivedAmountCNY *string `json:"received_amount_cny"`
}
type BatchEstimate struct {
	ReportVersion     string            `json:"report_version"`
	FaceValueCredit   string            `json:"face_value_credit"`
	CreditUnit        string            `json:"credit_unit"`
	FaceValueCNY      *string           `json:"face_value_cny"`
	ReceivedAmountCNY *string           `json:"received_amount_cny"`
	EstimatedCostCNY  *string           `json:"estimated_cost_cny"`
	GrossMarginCNY    *string           `json:"gross_margin_cny"`
	LossWarning       bool              `json:"loss_warning"`
	Status            string            `json:"status"`
	Warning           string            `json:"warning"`
	Allocations       []BatchAllocation `json:"allocations"`
}

// Issuance identifies neither a future upstream/model/consumption mix nor FX
// evidence. Selling price and face credit alone cannot establish supplier cost.
// Unknowns are explicit and survive persistence and replay.
func batchEstimate(p Payload) *BatchEstimate {
	q := &BatchEstimate{ReportVersion: "redeem-estimate-v1-pending-basis", CreditUnit: "site_balance", FaceValueCredit: parseDecimal(p.Credit).Mul(decimal.NewFromInt(int64(p.Count))).StringFixed(8), ReceivedAmountCNY: p.ReceivedAmountCNY, Status: "pending", Warning: "人民币面值换算与批次上游成本依据待核；成本、毛利及亏损待核，售价差额不代表亏损。预估不计入凭证成本。", Allocations: make([]BatchAllocation, p.Count)}
	if p.ReceivedAmountCNY != nil {
		values, _ := AllocateBatchCents(parseDecimal(*p.ReceivedAmountCNY), p.Count)
		for i, v := range values {
			amount := v.StringFixed(2)
			q.Allocations[i].ReceivedAmountCNY = &amount
		}
	}
	return q
}

type DeliveredCode struct {
	ID        string      `json:"id"`
	Code      string      `json:"code"`
	Type      string      `json:"type"`
	Value     json.Number `json:"value"`
	Status    string      `json:"status"`
	ExpiresAt *time.Time  `json:"expires_at"`
}
type BatchDelivery struct {
	*Result
	Codes []DeliveredCode `json:"codes,omitempty"`
}

// Handler must verify original batches, sales and explicit code_delivery grants.
// The result is actor/key bound. Cleartext never enters operations or audit;
// each successful retrieval is audited. Failure after issuance is recovered by
// same-key lookup, never by creating a second batch.
func (s *Store) DeliverBatch(ctx context.Context, actor, key string) (*BatchDelivery, error) {
	if actor == "" || len(key) < 1 || len(key) > 128 {
		return nil, invalid("idempotency_key", "1..128 characters required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT result FROM operating_ledger_operations WHERE actor=$1 AND operation='redeem-batches' AND idempotency_key=$2`, actor, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return &BatchDelivery{Result: &Result{Status: "not_found"}}, nil
	}
	if err != nil {
		return nil, err
	}
	var result Result
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	if result.Operation != "redeem-batches" || result.Status != "succeeded" || result.OperatingLedger == nil || len(result.CodeIDs) < 1 || len(result.CodeIDs) > 100 {
		return nil, conflict("LEDGER_BATCH_LEGACY_RECEIPT")
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id::text,r.code,r.type,r.value::text,r.status,r.expires_at,r.expires_at IS NOT NULL AND r.expires_at<=clock_timestamp()
 FROM operating_ledger_code_items i JOIN operating_ledger_batches b ON b.id=i.batch_id JOIN redeem_codes r ON r.id=i.code_id WHERE i.batch_id=$1 AND b.actor=$2 ORDER BY i.item_order FOR SHARE OF r`, result.ID, actor)
	if err != nil {
		return nil, err
	}
	d := &BatchDelivery{Result: &result}
	for rows.Next() {
		var c DeliveredCode
		var value string
		var expired bool
		if err = rows.Scan(&c.ID, &c.Code, &c.Type, &value, &c.Status, &c.ExpiresAt, &expired); err != nil {
			_ = rows.Close()
			return nil, err
		}
		i := len(d.Codes)
		if i >= len(result.CodeIDs) || result.CodeIDs[i] != c.ID || c.Status != "unused" || c.Type != "balance" || expired {
			_ = rows.Close()
			return nil, conflict("LEDGER_CODE_DELIVERY_UNAVAILABLE")
		}
		c.Value = json.Number(value)
		d.Codes = append(d.Codes, c)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	if len(d.Codes) != len(result.CodeIDs) {
		return nil, conflict("LEDGER_CODE_DELIVERY_UNAVAILABLE")
	}
	detail, _ := json.Marshal(map[string]any{"result_id": result.ID, "code_count": len(d.Codes), "issuance_audit_id": result.AuditID})
	if _, err = tx.ExecContext(ctx, `INSERT INTO operating_ledger_audit(actor,operation,target_id,reason,detail) VALUES($1,'redeem-batches-delivery',$2,'authorized actor-bound code delivery',$3)`, actor, result.ID, string(detail)); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return d, nil
}
