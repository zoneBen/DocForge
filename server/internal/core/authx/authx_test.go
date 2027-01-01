package authx

import (
	"testing"
	"time"
)

func TestPermissionsMatrix(t *testing.T) {
	admin := NewPermSet(PermissionsForRole(RoleAdmin))
	clerk := NewPermSet(PermissionsForRole(RoleClerk))
	viewer := NewPermSet(PermissionsForRole(RoleViewer))
	for _, p := range allPermissions {
		if !admin.Has(p) {
			t.Errorf("admin missing %s", p)
		}
	}
	if viewer.Has(PermDocCreate) || viewer.Has(PermCustomerEdit) || viewer.Has(PermClauseWrite) {
		t.Error("viewer must not hold write permissions")
	}
	if !viewer.Has(PermDocView) || !viewer.Has(PermDocPrint) {
		t.Error("viewer should be able to view and print documents")
	}
	if !clerk.Has(PermDocCreate) || !clerk.Has(PermClauseWrite) || !clerk.Has(PermPriceMemoEdit) {
		t.Error("clerk should hold document/clause/price-memory write permissions")
	}
	if clerk.Has(PermDocTypeWrite) || clerk.Has(PermTemplateWrite) || clerk.Has(PermCompanyManage) || clerk.Has(PermUserManage) || clerk.Has(PermBackupManage) {
		t.Error("clerk must not hold admin-only permissions")
	}
	if !ValidRole("ADMIN") || ValidRole("admin") || ValidRole("") {
		t.Error("role validation mismatch")
	}
}

func TestJWTAndPassword(t *testing.T) {
	mgr, err := NewJWTManager(JWTConfig{Secret: "0123456789012345678901234567890123456789", Issuer: "docforge", AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	access, exp, err := mgr.IssueAccess(42, RoleClerk)
	if err != nil || !exp.After(time.Now()) {
		t.Fatalf("issue access: %v", err)
	}
	claims, err := mgr.ParseAccess(access)
	if err != nil || claims.UserID != 42 || claims.Role != RoleClerk {
		t.Fatalf("parse access: %v %+v", err, claims)
	}
	refresh, _, _, err := mgr.IssueRefresh(42, RoleClerk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ParseAccess(refresh); err == nil {
		t.Error("refresh token must not parse as access token")
	}
	if _, err := mgr.ParseRefresh(access); err == nil {
		t.Error("access token must not parse as refresh token")
	}
	if len(HashToken(refresh)) != 64 {
		t.Error("HashToken should be sha256 hex")
	}

	hash, err := HashPassword("Secret@123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword("Secret@123", hash); err != nil || !ok {
		t.Fatalf("verify should succeed: %v", err)
	}
	if ok, _ := VerifyPassword("wrong", hash); ok {
		t.Error("wrong password must not verify")
	}
}
