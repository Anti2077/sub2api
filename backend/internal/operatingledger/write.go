package operatingledger

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Error struct {
	Status               int
	Code, Field, Message string
}

func (e *Error) Error() string        { return e.Code + ": " + e.Message }
func invalid(field, msg string) error { return &Error{400, "LEDGER_INVALID_INPUT", field, msg} }
func conflict(code string) error      { return &Error{409, code, "", "Ledger object or preview changed"} }
func missing() error                  { return &Error{404, "LEDGER_NOT_FOUND", "", "Ledger object not found"} }

func business(field, msg string) error { return &Error{422, "LEDGER_CONSTRAINT", field, msg} }

type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db} }

// InitializationStatus reads financial cutover and runtime processing as
// separate facts. Runtime activation is never used to infer financial cutover.
func (s *Store) InitializationStatus(ctx context.Context) (financialCutover, runtimeStatus string, err error) {
	if !s.Available() {
		return "unknown", "unknown", errors.New("ledger unavailable")
	}
	err = s.db.QueryRowContext(ctx, `SELECT
 CASE WHEN EXISTS(SELECT 1 FROM operating_ledger_financial_cutover WHERE singleton) THEN 'recorded_unreconciled' ELSE 'not_initialized' END,
 COALESCE((SELECT status FROM operating_ledger_runtime WHERE id=1),'unavailable')`).Scan(&financialCutover, &runtimeStatus)
	return financialCutover, runtimeStatus, err
}

// Payload is a closed command schema. Empty fields are removed by normalization.
// All monetary values, ids and versions are strings on the wire.
type Payload struct {
	// Server-only immutable policy snapshot, rejected from client commands by normalize.
	BatchCostPolicy        *BatchCostPolicy  `json:"batch_cost_policy,omitempty"`
	FeeCNY                 string            `json:"fee_cny,omitempty"`
	OpeningAvailableCredit string            `json:"opening_available_credit,omitempty"`
	OpeningFrozenCredit    string            `json:"opening_frozen_credit,omitempty"`
	OpeningDeferredCNY     string            `json:"opening_deferred_cny,omitempty"`
	OriginalAmount         string            `json:"original_amount,omitempty"`
	OriginalCurrency       string            `json:"original_currency,omitempty"`
	ExchangeRate           string            `json:"exchange_rate,omitempty"`
	ExchangeRef            string            `json:"exchange_ref,omitempty"`
	PreviousProcurementID  string            `json:"previous_procurement_id,omitempty"`
	Supplier               string            `json:"supplier,omitempty"`
	ProcurementID          string            `json:"procurement_id,omitempty"`
	ExpiresInDays          int               `json:"expires_in_days,omitempty"`
	Count                  int               `json:"count,omitempty"`
	Credit                 string            `json:"credit,omitempty"`
	ExpectedTotal          *string           `json:"expected_total,omitempty"`
	ReceivedAmountCNY      *string           `json:"received_amount_cny,omitempty"`
	Currency               string            `json:"currency,omitempty"`
	CodeIDs                []string          `json:"code_ids,omitempty"`
	SaleID                 string            `json:"sale_id,omitempty"`
	FinalTotal             *string           `json:"final_total,omitempty"`
	Amount                 string            `json:"amount,omitempty"`
	ReceivedAt             string            `json:"received_at,omitempty"`
	IncurredAt             string            `json:"incurred_at,omitempty"`
	PaidAt                 string            `json:"paid_at,omitempty"`
	EffectiveAt            string            `json:"effective_at,omitempty"`
	Category               string            `json:"category,omitempty"`
	Channel                string            `json:"channel,omitempty"`
	ExternalRef            string            `json:"external_ref,omitempty"`
	TargetID               string            `json:"target_id,omitempty"`
	TargetType             string            `json:"target_type,omitempty"`
	Kind                   string            `json:"kind,omitempty"`
	Reason                 string            `json:"reason"`
	ExpectedVersions       map[string]string `json:"expected_versions,omitempty"`
}
type Preview struct {
	*BatchEstimate
	Token         string    `json:"preview_token"`
	ExpiresAt     time.Time `json:"expires_at"`
	Payload       Payload   `json:"payload"`
	Items         []string  `json:"allocated_amounts,omitempty"`
	ReceivedItems []string  `json:"received_allocations_cny,omitempty"`
	Warnings      []string  `json:"warnings"`
}
type CommitInput struct {
	PreviewToken   string `json:"preview_token"`
	IdempotencyKey string `json:"idempotency_key"`
}
type Result struct {
	OperatingLedger        *BatchEstimate    `json:"operating_ledger,omitempty"`
	ID                     string            `json:"id"`
	Operation              string            `json:"operation"`
	CodeIDs                []string          `json:"code_ids,omitempty"`
	Versions               map[string]string `json:"versions"`
	AuditID                string            `json:"audit_id"`
	Status                 string            `json:"status"`
	ReceivedAmountCNY      *string           `json:"received_amount_cny,omitempty"`
	ReceivedAllocationsCNY []string          `json:"received_allocations_cny,omitempty"`
	ExpectedAmountCNY      *string           `json:"expected_amount_cny,omitempty"`
	RevenueDifferenceCNY   *string           `json:"revenue_difference_cny,omitempty"`
	LossWarning            bool              `json:"loss_warning"`
}

func stamp(value string) error {
	t, e := time.Parse(time.RFC3339Nano, value)
	if e != nil || t.Year() < 1970 || t.Year() > 9999 {
		return invalid("date", "RFC3339 timestamp required")
	}
	return nil
}
func validID(s string) bool {
	n, e := strconv.ParseInt(s, 10, 64)
	return e == nil && n > 0 && strconv.FormatInt(n, 10) == s
}
func canonicalMoney(s string, places int, positive bool) (string, error) {
	d, e := amount(s, places, positive)
	return d.StringFixed(int32(places)), e
}
func normalize(op string, p Payload) (Payload, error) {
	p.Reason = strings.TrimSpace(p.Reason)
	if len(p.Reason) < 1 || len(p.Reason) > 1000 || len(p.ExternalRef) > 200 || len(p.Channel) > 100 || len(p.Category) > 100 {
		return p, invalid("reason", "reason required; text limits exceeded")
	}
	// Reject irrelevant fields instead of silently storing a command whose intent
	// differs from its preview. Whitelists also prevent hidden future fields.
	allowed := map[string]string{
		"runtime":                       "kind reason expected_versions",
		"subscription-settlements":      "target_id original_amount original_currency amount currency fee_cny paid_at external_ref reason",
		"subscription-refunds":          "target_id original_amount amount currency fee_cny effective_at external_ref reason expected_versions",
		"subscription-refund-reversals": "target_id effective_at external_ref reason expected_versions",
		"financial-cutover":             "kind opening_available_credit opening_frozen_credit opening_deferred_cny external_ref reason expected_versions",
		"redeem-batches":                "count credit expected_total received_amount_cny expires_in_days currency reason",
		"sale-amendments":               "target_id final_total currency external_ref reason expected_versions",
		"sales":                         "code_ids sale_id final_total amount currency received_at channel external_ref reason expected_versions",
		"expenses":                      "amount currency incurred_at paid_at category external_ref reason",
		"expense-reversals":             "target_id effective_at reason expected_versions",
		"expense-payments":              "target_id amount currency paid_at external_ref reason expected_versions",
		"procurements":                  "supplier amount currency paid_at external_ref reason original_amount original_currency exchange_rate exchange_ref",
		"income-evidence":               "target_id sale_id kind amount currency external_ref reason expected_versions",
		"cost-evidence":                 "target_id procurement_id previous_procurement_id kind amount currency external_ref reason expected_versions",
		"request-cost-evidence":         "target_id procurement_id previous_procurement_id kind amount currency external_ref reason expected_versions",
		"adjustments":                   "target_id target_type kind amount currency effective_at external_ref reason expected_versions",
	}
	keys, ok := allowed[op]
	if !ok {
		return p, invalid("operation", "unsupported operation")
	}
	data, _ := json.Marshal(p)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	for key := range fields {
		if !strings.Contains(" "+keys+" ", " "+key+" ") {
			return p, invalid(key, "field not accepted for operation")
		}
	}
	var e error
	switch op {
	case "subscription-settlements", "subscription-refunds", "subscription-refund-reversals", "financial-cutover":
		return p, normalizeSubscriptionFinance(op, &p)
	case "runtime":
		if p.Kind != "activate" && p.Kind != "pause" && p.Kind != "resume" {
			return p, invalid("kind", "activate, pause or resume required")
		}
	case "redeem-batches":
		if p.ExpiresInDays < 0 || p.ExpiresInDays > 3650 {
			return p, invalid("expires_in_days", "1..3650 days, or omit for no expiry")
		}
		if p.Count < 1 || p.Count > 100 {
			return p, invalid("count", "1..100 required")
		}
		p.Credit, e = canonicalMoney(p.Credit, 8, true)
		if e != nil {
			return p, e
		}
		if p.ExpectedTotal != nil {
			v, er := canonicalMoney(*p.ExpectedTotal, 2, false)
			if er != nil {
				return p, er
			}
			p.ExpectedTotal = &v
			if p.Currency != "CNY" {
				return p, invalid("currency", "CNY required")
			}
		} else if p.Currency != "" {
			return p, invalid("currency", "expected_total required")
		}
		if p.ReceivedAmountCNY != nil {
			v, er := canonicalMoney(*p.ReceivedAmountCNY, 2, false)
			if er != nil {
				return p, invalid("received_amount_cny", "nonnegative CNY amount with at most two decimals required")
			}
			p.ReceivedAmountCNY = &v
		}
	case "sale-amendments":
		if _, e = uuid.Parse(p.TargetID); e != nil || p.FinalTotal == nil {
			return p, invalid("final_total", "sale UUID and explicit final_total required")
		}
		v, er := canonicalMoney(*p.FinalTotal, 2, false)
		if er != nil {
			return p, er
		}
		p.FinalTotal = &v
		p.ExternalRef = strings.TrimSpace(p.ExternalRef)
		if p.ExternalRef == "" {
			return p, invalid("external_ref", "evidence identity required")
		}
	case "sales":
		if p.SaleID == "" {
			if len(p.CodeIDs) == 0 || len(p.CodeIDs) > 100 {
				return p, invalid("code_ids", "1..100 code ids required")
			}
			sort.Slice(p.CodeIDs, func(i, j int) bool {
				a, _ := strconv.ParseInt(p.CodeIDs[i], 10, 64)
				b, _ := strconv.ParseInt(p.CodeIDs[j], 10, 64)
				return a < b
			})
			for i, id := range p.CodeIDs {
				if !validID(id) || (i > 0 && id == p.CodeIDs[i-1]) {
					return p, invalid("code_ids", "unique positive ids required")
				}
			}
			if p.FinalTotal != nil {
				v, er := canonicalMoney(*p.FinalTotal, 2, false)
				if er != nil {
					return p, er
				}
				p.FinalTotal = &v
			}
		} else {
			if _, er := uuid.Parse(p.SaleID); er != nil || len(p.CodeIDs) > 0 || p.FinalTotal != nil {
				return p, invalid("sale_id", "existing sale receipt cannot replace sale items or final total")
			}
		}
		p.Amount, e = canonicalMoney(p.Amount, 2, false)
		if e != nil {
			return p, e
		}
		if e = stamp(p.ReceivedAt); e != nil {
			return p, e
		}
	case "expenses":
		p.Amount, e = canonicalMoney(p.Amount, 2, false)
		if e != nil {
			return p, e
		}
		if e = stamp(p.IncurredAt); e != nil {
			return p, e
		}
		if p.PaidAt != "" {
			if e = stamp(p.PaidAt); e != nil {
				return p, e
			}
		}
		if strings.TrimSpace(p.Category) == "" {
			return p, invalid("category", "category required")
		}
	case "expense-reversals":
		if _, e = uuid.Parse(p.TargetID); e != nil {
			return p, invalid("target_id", "UUID required")
		}
		if e = stamp(p.EffectiveAt); e != nil {
			return p, e
		}
	case "expense-payments":
		if _, e = uuid.Parse(p.TargetID); e != nil {
			return p, invalid("target_id", "UUID required")
		}
		p.Amount, e = canonicalMoney(p.Amount, 2, true)
		if e != nil {
			return p, e
		}
		if e = stamp(p.PaidAt); e != nil {
			return p, e
		}
	case "procurements", "income-evidence", "cost-evidence", "request-cost-evidence":
		if e = normalizeEvidence(op, &p); e != nil {
			return p, e
		}
	case "adjustments":
		if (p.TargetType != "sale" && p.TargetType != "expense" && p.TargetType != "procurement") || p.Kind != "cash_refund" {
			return p, invalid("kind", "only separately evidenced sale/expense/procurement cash_refund supported")
		}
		if _, e = uuid.Parse(p.TargetID); e != nil {
			return p, invalid("target_id", "UUID required")
		}
		p.Amount, e = canonicalMoney(p.Amount, 2, true)
		if e != nil {
			return p, e
		}
		if e = stamp(p.EffectiveAt); e != nil {
			return p, e
		}
	}
	unknownEvidence := p.Kind == "unknown" && (op == "income-evidence" || op == "cost-evidence" || op == "request-cost-evidence")
	if op != "runtime" && op != "redeem-batches" && op != "expense-reversals" && !unknownEvidence && p.Currency != "CNY" {
		return p, invalid("currency", "CNY required")
	}
	return p, nil
}
func payloadHash(p Payload) string {
	b, _ := json.Marshal(p)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
func keysFor(op string, p Payload) []string {
	switch op {
	case "financial-cutover":
		return []string{"financial-cutover:1"}
	case "subscription-refunds":
		return []string{"subscription-settlement:" + p.TargetID}
	case "subscription-refund-reversals":
		return []string{"subscription-refund:" + p.TargetID}
	case "runtime":
		return []string{"runtime:1"}
	case "sales":
		if p.SaleID != "" {
			return []string{"sale:" + p.SaleID}
		}
		r := make([]string, len(p.CodeIDs))
		for i, id := range p.CodeIDs {
			r[i] = "code:" + id
		}
		return r
	case "sale-amendments":
		return []string{"sale:" + p.TargetID}
	case "expense-reversals", "expense-payments":
		return []string{"expense:" + p.TargetID}
	case "income-evidence":
		r := []string{"lot:" + p.TargetID}
		if p.SaleID != "" {
			r = append(r, "sale:"+p.SaleID)
		}
		return r
	case "cost-evidence", "request-cost-evidence":
		target := "allocation:"
		if op == "request-cost-evidence" {
			target = "billing-fact:"
		}
		r := []string{target + p.TargetID, "procurement:" + p.ProcurementID}
		if p.PreviousProcurementID != "" {
			r = append(r, "procurement:"+p.PreviousProcurementID)
		}
		return r
	case "adjustments":
		return []string{p.TargetType + ":" + p.TargetID}
	}
	return nil
}
func (s *Store) Preview(ctx context.Context, actor, op string, p Payload) (*Preview, error) {
	if actor == "" {
		return nil, invalid("actor", "actor required")
	}
	p, e := normalize(op, p)
	if e != nil {
		return nil, e
	}
	if op == "redeem-batches" {
		p.BatchCostPolicy, e = configuredBatchCostPolicy(time.Now())
		if e != nil {
			return nil, e
		}
	}
	if e = s.checkVersions(ctx, s.db, op, p, false); e != nil {
		return nil, e
	}
	token := uuid.NewString()
	data, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	var expires time.Time
	e = s.db.QueryRowContext(ctx, `INSERT INTO operating_ledger_previews(token,actor,operation,payload,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '10 minutes') RETURNING expires_at`, token, actor, op, string(data)).Scan(&expires)
	if e != nil {
		return nil, e
	}
	r := &Preview{Token: token, ExpiresAt: expires, Payload: p, Warnings: []string{"preview_is_not_authorization", "shadow_fifo_is_a_proposal", "historical_sources_and_procurement_cost_unknown"}}
	if op == "redeem-batches" && p.ExpectedTotal != nil {
		d, _ := decimal.NewFromString(*p.ExpectedTotal)
		v, er := AllocateBatchCents(d, p.Count)
		if er != nil {
			return nil, er
		}
		for _, x := range v {
			r.Items = append(r.Items, x.StringFixed(2))
		}
	}
	if op == "redeem-batches" && p.ReceivedAmountCNY != nil {
		total, _ := decimal.NewFromString(*p.ReceivedAmountCNY)
		v, er := AllocateBatchCents(total, p.Count)
		if er != nil {
			return nil, er
		}
		for _, x := range v {
			r.ReceivedItems = append(r.ReceivedItems, x.StringFixed(2))
		}
	}
	if op == "redeem-batches" {
		r.BatchEstimate = batchEstimate(p)
	}
	return r, nil
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) checkVersions(ctx context.Context, q rowQuery, op string, p Payload, lock bool) error {
	keys := keysFor(op, p)
	sort.Strings(keys)
	if len(keys) != len(p.ExpectedVersions) {
		return invalid("expected_versions", "exact versions for all targets required")
	}
	for _, key := range keys {
		parts := strings.SplitN(key, ":", 2)
		var version string
		if lock && parts[0] == "code" {
			var id string
			er := q.QueryRowContext(ctx, `SELECT id::text FROM redeem_codes WHERE id=$1 FOR UPDATE`, parts[1]).Scan(&id)
			if errors.Is(er, sql.ErrNoRows) {
				return missing()
			}
			if er != nil {
				return er
			}
		}
		sqlq := `SELECT version::text FROM operating_ledger_versions WHERE target_type=$1 AND target_id=$2`
		if lock {
			sqlq += " FOR UPDATE"
		}
		e := q.QueryRowContext(ctx, sqlq, parts[0], parts[1]).Scan(&version)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if p.ExpectedVersions[key] != version {
			return conflict("LEDGER_VERSION_CONFLICT")
		}
	}
	return nil
}

// Commit first replays a durable result by actor+operation+key. This works even
// after preview expiry or a lost response. The original token is still checked
// against the operation payload, so a different body with the same key is 409.
func (s *Store) Commit(ctx context.Context, actor, op string, in CommitInput) (*Result, error) {
	return s.CommitTarget(ctx, actor, op, in, "")
}
func (s *Store) CommitTarget(ctx context.Context, actor, op string, in CommitInput, target string) (*Result, error) {
	if actor == "" || len(in.IdempotencyKey) < 1 || len(in.IdempotencyKey) > 128 {
		return nil, invalid("idempotency_key", "1..128 characters required")
	}
	if _, e := uuid.Parse(in.PreviewToken); e != nil {
		return nil, invalid("preview_token", "UUID required")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer func() { _ = tx.Rollback() }()
	// Serializes only the command key. PostgreSQL releases the lock at rollback.
	_, e = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, actor+"\x1f"+op+"\x1f"+in.IdempotencyKey)
	if e != nil {
		return nil, e
	}
	var raw []byte
	var expired bool
	e = tx.QueryRowContext(ctx, `SELECT payload, expires_at<=clock_timestamp() FROM operating_ledger_previews WHERE token=$1 AND actor=$2 AND operation=$3`, in.PreviewToken, actor, op).Scan(&raw, &expired)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, conflict("LEDGER_PREVIEW_INVALID")
	}
	if e != nil {
		return nil, e
	}
	var p Payload
	if e = json.Unmarshal(raw, &p); e != nil {
		return nil, e
	}
	if target != "" && target != p.TargetID {
		return nil, conflict("LEDGER_PREVIEW_TARGET_MISMATCH")
	}
	hash := payloadHash(p)
	var priorHash string
	var prior []byte
	e = tx.QueryRowContext(ctx, `SELECT payload_hash,result FROM operating_ledger_operations WHERE actor=$1 AND operation=$2 AND idempotency_key=$3`, actor, op, in.IdempotencyKey).Scan(&priorHash, &prior)
	if e == nil {
		if priorHash != hash {
			return nil, conflict("LEDGER_IDEMPOTENCY_CONFLICT")
		}
		var r Result
		e = json.Unmarshal(prior, &r)
		return &r, e
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return nil, e
	}
	if expired {
		return nil, conflict("LEDGER_PREVIEW_EXPIRED")
	}
	if e = s.checkVersions(ctx, tx, op, p, true); e != nil {
		return nil, e
	}
	r := &Result{ID: uuid.NewString(), Operation: op, Versions: map[string]string{}, Status: "succeeded", ReceivedAmountCNY: p.ReceivedAmountCNY, ExpectedAmountCNY: p.ExpectedTotal}
	if p.ExpectedTotal != nil && p.ReceivedAmountCNY != nil {
		expected, _ := decimal.NewFromString(*p.ExpectedTotal)
		received, _ := decimal.NewFromString(*p.ReceivedAmountCNY)
		difference := expected.Sub(received).StringFixed(2)
		r.RevenueDifferenceCNY = &difference
		// Price variance is separate from cost-based loss; do not infer profit here.
	}
	if op == "redeem-batches" {
		r.OperatingLedger = batchEstimate(p)
		r.LossWarning = r.OperatingLedger.LossWarning
	}
	if e = s.apply(ctx, tx, actor, op, p, r); e != nil {
		return nil, e
	}
	for _, key := range keysFor(op, p) {
		parts := strings.SplitN(key, ":", 2)
		var v string
		e = tx.QueryRowContext(ctx, `UPDATE operating_ledger_versions SET version=version+1 WHERE target_type=$1 AND target_id=$2 RETURNING version::text`, parts[0], parts[1]).Scan(&v)
		if e != nil {
			return nil, e
		}
		r.Versions[key] = v
	}
	// Audit deliberately excludes code strings, payment authentication and keys.
	detail, _ := json.Marshal(map[string]any{"command": p, "before_versions": p.ExpectedVersions, "after_versions": r.Versions, "result_id": r.ID})
	e = tx.QueryRowContext(ctx, `INSERT INTO operating_ledger_audit(actor,operation,target_id,reason,detail) VALUES($1,$2,$3,$4,$5) RETURNING id::text`, actor, op, r.ID, p.Reason, string(detail)).Scan(&r.AuditID)
	if e != nil {
		return nil, e
	}

	out, _ := json.Marshal(r)
	_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_operations(actor,operation,idempotency_key,payload_hash,result) VALUES($1,$2,$3,$4,$5)`, actor, op, in.IdempotencyKey, hash, string(out))
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return r, nil
}
func addVersion(ctx context.Context, tx *sql.Tx, kind, id string, r *Result) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_versions(target_type,target_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, kind, id)
	r.Versions[kind+":"+id] = "1"
	return e
}
func cash(ctx context.Context, tx *sql.Tx, kind, id, direction, amt, currency, at, ref, reason string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_cash(id,target_type,target_id,direction,amount,currency,effective_at,external_ref,reason) VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9)`, uuid.NewString(), kind, id, direction, amt, currency, at, ref, reason)
	return e
}
func (s *Store) apply(ctx context.Context, tx *sql.Tx, actor, op string, p Payload, r *Result) error {
	switch op {
	case "subscription-settlements", "subscription-refunds", "subscription-refund-reversals", "financial-cutover":
		return s.applySubscriptionFinance(ctx, tx, op, p, r)
	case "runtime":
		return s.applyRuntime(ctx, tx, p, r)
	case "sale-amendments":
		return s.applySaleAmendment(ctx, tx, p, r)
	case "procurements", "income-evidence", "cost-evidence", "request-cost-evidence":
		if op == "request-cost-evidence" {
			return s.applyRequestCost(ctx, tx, p, r)
		}
		return s.applyEvidence(ctx, tx, op, p, r)
	case "redeem-batches":
		_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_batches(id,actor,credit,quantity,expected_total,currency,reason) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7)`, r.ID, actor, p.Credit, p.Count, p.ExpectedTotal, p.Currency, p.Reason)
		if e != nil {
			return e
		}
		prices := make([]any, p.Count)
		if p.ExpectedTotal != nil {
			total, _ := decimal.NewFromString(*p.ExpectedTotal)
			v, er := AllocateBatchCents(total, p.Count)
			if er != nil {
				return er
			}
			for i := range v {
				prices[i] = v[i].StringFixed(2)
			}
		}
		for i := 0; i < p.Count; i++ {
			var id string
			code := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
			e = tx.QueryRowContext(ctx, `INSERT INTO redeem_codes(code,type,value,status,notes,expires_at) VALUES($1,'balance',$2,'unused','operating-ledger',CASE WHEN $3=0 THEN NULL ELSE transaction_timestamp()+make_interval(days=>$3) END) RETURNING id::text`, code, p.Credit, p.ExpiresInDays).Scan(&id)
			if e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_code_items(code_id,batch_id,item_order,credit,expected_price) VALUES($1,$2,$3,$4,$5)`, id, r.ID, i, p.Credit, prices[i])
			if e != nil {
				return e
			}
			if e = addVersion(ctx, tx, "code", id, r); e != nil {
				return e
			}
			r.CodeIDs = append(r.CodeIDs, id)
		}
		if p.ReceivedAmountCNY != nil {
			total, _ := decimal.NewFromString(*p.ReceivedAmountCNY)
			allocations, er := AllocateBatchCents(total, p.Count)
			if er != nil {
				return er
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_sales(id,currency,final_total,status) VALUES($1,'CNY',$2,'settled')`, r.ID, total.StringFixed(2)); e != nil {
				return e
			}
			if e = addVersion(ctx, tx, "sale", r.ID, r); e != nil {
				return e
			}
			for i, id := range r.CodeIDs {
				if _, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_sale_items(sale_id,code_id,final_amount) VALUES($1,$2,$3)`, r.ID, id, allocations[i].StringFixed(2)); e != nil {
					return e
				}
				r.ReceivedAllocationsCNY = append(r.ReceivedAllocationsCNY, allocations[i].StringFixed(2))
			}
			if _, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_receipts(id,sale_id,amount,currency,received_at,external_ref,channel,reason) VALUES($1,$1,$2,'CNY',clock_timestamp(),$4,'redeem-code-batch',$3)`, r.ID, total.StringFixed(2), p.Reason, r.ID); e != nil {
				return e
			}
			if e = cash(ctx, tx, "sale", r.ID, "in", total.StringFixed(2), "CNY", time.Now().UTC().Format(time.RFC3339Nano), r.ID, p.Reason); e != nil {
				return e
			}
		}
	case "sales":
		saleID := p.SaleID
		if saleID == "" {
			saleID = r.ID
			_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_sales(id,currency,final_total,status) VALUES($1,$2,$3,$4)`, saleID, p.Currency, p.FinalTotal, "unrecorded")
			if e != nil {
				return e
			}
			weights := make([]decimal.Decimal, len(p.CodeIDs))
			for i, id := range p.CodeIDs {
				var v string
				e = tx.QueryRowContext(ctx, `SELECT value::text FROM redeem_codes WHERE id=$1 AND type='balance' FOR UPDATE`, id).Scan(&v)
				if errors.Is(e, sql.ErrNoRows) {
					return missing()
				}
				if e != nil {
					return e
				}
				var paymentCode bool
				e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payment_orders o JOIN redeem_codes c ON c.code=o.recharge_code WHERE c.id=$1)`, id).Scan(&paymentCode)
				if e != nil {
					return e
				}
				if paymentCode {
					return business("code_ids", "payment fulfillment code cannot be sold as another offline receipt")
				}
				weights[i], e = decimal.NewFromString(v)
				if e != nil || !weights[i].IsPositive() {
					return invalid("code_ids", "positive balance codes required")
				}
			}
			values := make([]any, len(weights))
			if p.FinalTotal != nil {
				d, _ := decimal.NewFromString(*p.FinalTotal)
				v, er := AllocateCents(d, weights)
				if er != nil {
					return er
				}
				for i := range v {
					values[i] = v[i].StringFixed(2)
				}
			}
			for i, id := range p.CodeIDs {
				var existing bool
				e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM operating_ledger_sale_items WHERE code_id=$1)`, id).Scan(&existing)
				if e != nil {
					return e
				}
				if existing {
					return conflict("LEDGER_CODE_ALREADY_SOLD")
				}
				_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_sale_items(sale_id,code_id,final_amount,basis_credit) VALUES($1,$2,$3,$4)`, saleID, id, values[i], weights[i])
				if e != nil {
					return e
				}
			}
			if e = addVersion(ctx, tx, "sale", saleID, r); e != nil {
				return e
			}
		}
		var currency string
		var final sql.NullString
		var received string
		e := tx.QueryRowContext(ctx, `SELECT currency,final_total::text,(received_total-refunded_total)::text FROM operating_ledger_effective_sales WHERE id=$1`, saleID).Scan(&currency, &final, &received)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if currency != p.Currency {
			return invalid("currency", "sale currency mismatch")
		}
		d, _ := decimal.NewFromString(p.Amount)
		prev, _ := decimal.NewFromString(received)
		status := "partial"
		if final.Valid {
			total, _ := decimal.NewFromString(final.String)
			if prev.Add(d).GreaterThan(total) {
				return business("amount", "receipt exceeds final consideration")
			}
			if prev.Add(d).Equal(total) {
				status = "settled"
			}
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_receipts(id,sale_id,amount,currency,received_at,external_ref,channel,reason) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8)`, uuid.NewString(), saleID, p.Amount, p.Currency, p.ReceivedAt, p.ExternalRef, p.Channel, p.Reason)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, `UPDATE operating_ledger_sales SET status=$2 WHERE id=$1`, saleID, status)
		if e != nil {
			return e
		}
		if e = cash(ctx, tx, "sale", saleID, "in", p.Amount, p.Currency, p.ReceivedAt, p.ExternalRef, p.Reason); e != nil {
			return e
		}
		r.ID = saleID
	case "expenses":
		_, e := tx.ExecContext(ctx, `INSERT INTO operating_ledger_expenses(id,amount,currency,incurred_at,category,reason) VALUES($1,$2,$3,$4,$5,$6)`, r.ID, p.Amount, p.Currency, p.IncurredAt, p.Category, p.Reason)
		if e != nil {
			return e
		}
		if e = addVersion(ctx, tx, "expense", r.ID, r); e != nil {
			return e
		}
		if p.PaidAt != "" {
			return cash(ctx, tx, "expense", r.ID, "out", p.Amount, p.Currency, p.PaidAt, p.ExternalRef, p.Reason)
		}
	case "expense-reversals":
		var amt, currency, category string
		var reversed bool
		e := tx.QueryRowContext(ctx, `SELECT amount::text,currency,category,EXISTS(SELECT 1 FROM operating_ledger_expenses WHERE reversal_of=e.id) FROM operating_ledger_expenses e WHERE id=$1 AND reversal_of IS NULL`, p.TargetID).Scan(&amt, &currency, &category, &reversed)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		if reversed {
			return conflict("LEDGER_ALREADY_REVERSED")
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_expenses(id,amount,currency,incurred_at,category,reason,reversal_of) VALUES($1,$2,$3,$4,$5,$6,$7)`, r.ID, amt, currency, p.EffectiveAt, category, p.Reason, p.TargetID)
		return e
	case "expense-payments":
		var amt, currency, paid string
		var reversed bool
		e := tx.QueryRowContext(ctx, `SELECT amount::text,currency,EXISTS(SELECT 1 FROM operating_ledger_expenses WHERE reversal_of=e.id),(SELECT COALESCE(SUM(amount),0)::text FROM operating_ledger_cash WHERE target_type='expense' AND target_id=e.id AND direction='out') FROM operating_ledger_expenses e WHERE id=$1 AND reversal_of IS NULL`, p.TargetID).Scan(&amt, &currency, &reversed, &paid)
		if errors.Is(e, sql.ErrNoRows) {
			return missing()
		}
		if e != nil {
			return e
		}
		a, _ := decimal.NewFromString(amt)
		v, _ := decimal.NewFromString(paid)
		n, _ := decimal.NewFromString(p.Amount)
		if reversed || currency != p.Currency || v.Add(n).GreaterThan(a) {
			return business("amount", "reversed expense or payment exceeds outstanding expense")
		}
		return cash(ctx, tx, "expense", p.TargetID, "out", p.Amount, p.Currency, p.PaidAt, p.ExternalRef, p.Reason)
	case "adjustments":
		var net string
		direction := "out"
		factor := "in"
		if p.TargetType == "expense" || p.TargetType == "procurement" {
			direction = "in"
			factor = "out"
		}
		e := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN direction=$2 THEN amount ELSE -amount END),0)::text FROM operating_ledger_cash WHERE target_type=$3 AND target_id=$1`, p.TargetID, factor, p.TargetType).Scan(&net)
		if e != nil {
			return e
		}
		v, _ := decimal.NewFromString(net)
		n, _ := decimal.NewFromString(p.Amount)
		if n.GreaterThan(v) {
			return business("amount", "refund exceeds actual unrefunded cash")
		}
		if p.TargetType == "procurement" {
			var assigned decimal.Decimal
			if e = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM operating_ledger_cost_commitments WHERE procurement_id=$1`, p.TargetID).Scan(&assigned); e != nil {
				return e
			}
			if v.Sub(n).LessThan(assigned) {
				return business("amount", "refund would exceed unallocated prepaid cash; append cost correction first")
			}
		}
		data, _ := json.Marshal(p)
		_, e = tx.ExecContext(ctx, `INSERT INTO operating_ledger_adjustments(id,target_type,target_id,kind,amount,effective_at,reason,detail) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.ID, p.TargetType, p.TargetID, p.Kind, p.Amount, p.EffectiveAt, p.Reason, string(data))
		if e != nil {
			return e
		}
		return cash(ctx, tx, p.TargetType, p.TargetID, direction, p.Amount, p.Currency, p.EffectiveAt, p.ExternalRef, p.Reason)
	default:
		return fmt.Errorf("unsupported operation %q", op)
	}
	return nil
}
func (s *Store) Operation(ctx context.Context, actor, op, key string) (json.RawMessage, error) {
	var data []byte
	e := s.db.QueryRowContext(ctx, `SELECT result FROM operating_ledger_operations WHERE actor=$1 AND operation=$2 AND idempotency_key=$3`, actor, op, key).Scan(&data)
	if errors.Is(e, sql.ErrNoRows) {
		return json.RawMessage(`{"status":"not_found"}`), nil
	}
	return data, e
}
func (s *Store) Available() bool { return s != nil && s.db != nil }
