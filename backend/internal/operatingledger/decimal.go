package operatingledger

import (
	"regexp"

	"github.com/shopspring/decimal"
)

var plainAmount = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func amount(s string, places int, positive bool) (decimal.Decimal, error) {
	if !plainAmount.MatchString(s) {
		return decimal.Zero, invalid("amount", "plain nonnegative decimal string required")
	}
	d, e := decimal.NewFromString(s)
	if e != nil || d.Exponent() < -int32(places) || d.GreaterThanOrEqual(decimal.New(1, 12)) || (positive && !d.IsPositive()) {
		return decimal.Zero, invalid("amount", "precision or range exceeded")
	}
	return d, nil
}

// AllocateCents uses stable input order and integer cents; the last cent is
// never lost or created. This is a preview policy, not adopted FIFO accounting.
func AllocateCents(total decimal.Decimal, weights []decimal.Decimal) ([]decimal.Decimal, error) {
	if len(weights) == 0 || total.IsNegative() || !total.Equal(total.Truncate(2)) {
		return nil, invalid("allocation", "invalid total")
	}
	sum := decimal.Zero
	for _, w := range weights {
		if !w.IsPositive() {
			return nil, invalid("allocation", "positive weights required")
		}
		sum = sum.Add(w)
	}
	cents := total.Shift(2)
	result := make([]decimal.Decimal, len(weights))
	rem := make([]decimal.Decimal, len(weights))
	used := decimal.Zero
	for i, w := range weights {
		v := cents.Mul(w)
		q := v.DivRound(sum, 0)
		if q.Mul(sum).GreaterThan(v) {
			q = q.Sub(decimal.NewFromInt(1))
		}
		result[i] = q
		rem[i] = v.Sub(q.Mul(sum))
		used = used.Add(q)
	}
	left := int(cents.Sub(used).IntPart())
	for n := 0; n < left; n++ {
		best := -1
		for i := range rem {
			if best < 0 || rem[i].GreaterThan(rem[best]) {
				best = i
			}
		}
		result[best] = result[best].Add(decimal.NewFromInt(1))
		rem[best] = decimal.NewFromInt(-1)
	}
	for i := range result {
		result[i] = result[i].Shift(-2)
	}
	return result, nil
}
