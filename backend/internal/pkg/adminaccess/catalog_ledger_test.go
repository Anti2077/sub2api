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
	if RouteAllowed(p, "GET", "/api/v1/admin/operating-ledger/audit") {
		t.Fatal("unregistered future route permitted")
	}
}
