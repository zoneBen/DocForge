package authx

import "sort"

// Fixed roles (docs §4.9).
const (
	RoleAdmin  = "ADMIN"
	RoleClerk  = "CLERK"
	RoleViewer = "VIEWER"
)

// Permission codes enforced by the server.
const (
	PermCustomerView  = "masterdata.customer.view"
	PermCustomerEdit  = "masterdata.customer.edit"
	PermProductView   = "masterdata.product.view"
	PermProductEdit   = "masterdata.product.edit"
	PermEmployeeView  = "masterdata.employee.view"
	PermEmployeeEdit  = "masterdata.employee.edit"
	PermPriceMemoView = "price_memo.view"
	PermPriceMemoEdit = "price_memo.write"

	PermCompanyView   = "company.view"
	PermCompanyManage = "company.manage"

	PermDocView      = "document.view"
	PermDocCreate    = "document.create"
	PermDocEdit      = "document.edit"
	PermDocConfirm   = "document.confirm"
	PermDocVoid      = "document.void"
	PermDocPrint     = "document.print"
	PermDocTypeView  = "doc_type.view"
	PermDocTypeWrite = "doc_type.manage"

	PermClauseView  = "clause.view"
	PermClauseWrite = "clause.write"

	PermTemplateView  = "template.view"
	PermTemplateWrite = "template.write"

	PermPrintLogView   = "print_log.view"
	PermUserManage     = "system.user.manage"
	PermAuditView      = "system.audit.view"
	PermBackupManage   = "system.backup.manage"
	PermSystemSettings = "system.settings.view"
)

var allPermissions = []string{
	PermCustomerView, PermCustomerEdit,
	PermProductView, PermProductEdit,
	PermEmployeeView, PermEmployeeEdit,
	PermPriceMemoView, PermPriceMemoEdit,
	PermCompanyView, PermCompanyManage,
	PermDocView, PermDocCreate, PermDocEdit, PermDocConfirm, PermDocVoid, PermDocPrint,
	PermDocTypeView, PermDocTypeWrite,
	PermClauseView, PermClauseWrite,
	PermTemplateView, PermTemplateWrite,
	PermPrintLogView, PermUserManage, PermAuditView, PermBackupManage, PermSystemSettings,
}

var rolePermissions = map[string][]string{
	RoleAdmin: allPermissions,
	RoleClerk: {
		PermCustomerView, PermCustomerEdit,
		PermProductView, PermProductEdit,
		PermEmployeeView, PermEmployeeEdit,
		PermPriceMemoView, PermPriceMemoEdit,
		PermCompanyView,
		PermDocView, PermDocCreate, PermDocEdit, PermDocConfirm, PermDocVoid, PermDocPrint,
		PermDocTypeView,
		PermClauseView, PermClauseWrite,
		PermTemplateView,
		PermSystemSettings,
	},
	RoleViewer: {
		PermCustomerView,
		PermProductView,
		PermEmployeeView,
		PermPriceMemoView,
		PermCompanyView,
		PermDocView, PermDocPrint,
		PermDocTypeView,
		PermClauseView,
		PermTemplateView,
	},
}

// ValidRole reports whether role is a known fixed role.
func ValidRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}

// Roles returns all valid roles in display order.
func Roles() []string { return []string{RoleAdmin, RoleClerk, RoleViewer} }

// PermissionsForRole returns the granted permission codes for role.
func PermissionsForRole(role string) []string {
	perms := rolePermissions[role]
	out := make([]string, len(perms))
	copy(out, perms)
	sort.Strings(out)
	return out
}

// PermSet is a lookup set of permission codes.
type PermSet map[string]bool

// NewPermSet builds a set from codes.
func NewPermSet(codes []string) PermSet {
	s := make(PermSet, len(codes))
	for _, c := range codes {
		s[c] = true
	}
	return s
}

// Has reports whether the permission is granted.
func (p PermSet) Has(code string) bool { return p[code] }
