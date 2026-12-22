package adminaccess

import "testing"

func TestOperatingLedgerReadIsExplicitAndReadOnly(t *testing.T) {
	p := Policy{GlobalPermissions: []string{"ledger:read"}}
	if err := ValidatePolicy(p); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/admin/operating-ledger/capabilities", "/api/v1/admin/operating-ledger/summary"} {
		if !RouteAllowed(p, "GET", path) {
			t.Fatal("explicit ledger read denied", path)
		}
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if RouteAllowed(p, method, path) {
				t.Fatal("write inherited read", method, path)
			}
		}
		for _, permission := range []string{"dashboard.read", "usage.read", "payment.read", "users.balance.read"} {
			if RouteAllowed(Policy{GlobalPermissions: []string{permission}}, "GET", path) {
				t.Fatal("unrelated financial permission leaked", permission)
			}
		}
	}
	if RouteAllowed(p, "GET", "/api/v1/admin/operating-ledger/future-unregistered") {
		t.Fatal("unregistered future route permitted")
	}
}

func TestLedgerNewScopesDoNotInheritOtherWrites(t *testing.T) {
	for scope, path := range map[string]string{"ledger:runtime": "/runtime", "ledger:batches": "/redeem-batches", "ledger:sales": "/sales", "ledger:expense": "/expenses", "ledger:adjust": "/adjustments", "ledger:shadow": "/shadow/process", "ledger:evidence": "/procurements"} {
		p := Policy{GlobalPermissions: []string{scope}}
		if err := ValidatePolicy(p); err != nil {
			t.Fatal(err)
		}
		if !RouteAllowed(p, "POST", "/api/v1/admin/operating-ledger"+path) {
			t.Fatal(scope)
		}
		if RouteAllowed(Policy{GlobalPermissions: []string{"ledger:read"}}, "POST", "/api/v1/admin/operating-ledger"+path) {
			t.Fatal("read escalated", path)
		}
	}
}

func TestLedgerRuntimeDoesNotInheritEvidenceOrShadowWrite(t *testing.T) {
	for _, scope := range []string{"ledger:read", "ledger:shadow", "ledger:evidence", "ledger:adjust", "ledger:sales"} {
		if RouteAllowed(Policy{GlobalPermissions: []string{scope}}, "POST", "/api/v1/admin/operating-ledger/runtime") {
			t.Fatal(scope)
		}
	}
}
