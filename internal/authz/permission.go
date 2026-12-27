// Package authz berisi policy otorisasi berbasis role. Package ini tidak
// bergantung pada transport atau penyimpanan sehingga bisa dipakai middleware
// HTTP maupun service layer.
package authz

import "github.com/hiljaker/forsetti/internal/domain"

// Permission adalah aksi yang bisa dilakukan oleh principal.
type Permission string

const (
	PermissionProfileRead          Permission = "profile.read"
	PermissionFinancialRead        Permission = "financial.read"
	PermissionFinancialWrite       Permission = "financial.write"
	PermissionExceptionInvestigate Permission = "exception.investigate"
	PermissionExceptionResolve     Permission = "exception.resolve"
	PermissionExceptionApprove     Permission = "exception.approve"
	PermissionApprovalDecide       Permission = "approval.decide"
	PermissionPeriodClose          Permission = "period.close"
	PermissionPeriodWrite          Permission = "period.write"
	PermissionOrganizationRead     Permission = "organization.read"
	PermissionOrganizationWrite    Permission = "organization.write"
	PermissionConfigRead           Permission = "config.read"
	PermissionConfigRuleWrite      Permission = "config.rule.write"
	PermissionConfigProviderWrite  Permission = "config.provider.write"
	PermissionConfigBankWrite      Permission = "config.bank.write"
	PermissionConfigUserWrite      Permission = "config.user.write"
	PermissionAPIKeyWrite          Permission = "api_key.write" // #nosec G101 -- permission name, not a credential
	PermissionAuditRead            Permission = "audit.read"
	PermissionReportExport         Permission = "report.export"
)

// rolePermissions mengikuti docs/09-prd.md §7. Permission yang tidak ada di
// sini ditolak secara default.
var rolePermissions = map[domain.RoleName]map[Permission]struct{}{
	domain.RoleAnalyst: permissionSet(
		PermissionProfileRead,
		PermissionFinancialRead,
		PermissionFinancialWrite,
		PermissionExceptionInvestigate,
		PermissionExceptionResolve,
		PermissionOrganizationRead,
		PermissionConfigRead,
		PermissionAuditRead,
		PermissionReportExport,
	),
	domain.RoleSupervisor: permissionSet(
		PermissionProfileRead,
		PermissionFinancialRead,
		PermissionFinancialWrite,
		PermissionExceptionInvestigate,
		PermissionExceptionResolve,
		PermissionExceptionApprove,
		PermissionApprovalDecide,
		PermissionPeriodClose,
		PermissionOrganizationRead,
		PermissionConfigRead,
		PermissionConfigRuleWrite,
		PermissionAuditRead,
		PermissionReportExport,
	),
	domain.RoleAdmin: permissionSet(
		PermissionProfileRead,
		PermissionFinancialRead,
		PermissionFinancialWrite,
		PermissionExceptionInvestigate,
		PermissionExceptionResolve,
		PermissionExceptionApprove,
		PermissionApprovalDecide,
		PermissionPeriodClose,
		PermissionOrganizationRead,
		PermissionOrganizationWrite,
		PermissionConfigRead,
		PermissionConfigRuleWrite,
		PermissionConfigProviderWrite,
		PermissionConfigBankWrite,
		PermissionConfigUserWrite,
		PermissionPeriodWrite,
		PermissionAPIKeyWrite,
		PermissionAuditRead,
		PermissionReportExport,
	),
}

func permissionSet(permissions ...Permission) map[Permission]struct{} {
	set := make(map[Permission]struct{}, len(permissions))
	for _, permission := range permissions {
		set[permission] = struct{}{}
	}
	return set
}

// Can melaporkan apakah salah satu role memiliki permission yang diminta.
// Role yang tidak dikenal tidak memberikan permission apa pun.
func Can(roles []domain.Role, permission Permission) bool {
	for _, role := range roles {
		if _, ok := rolePermissions[role.Name][permission]; ok {
			return true
		}
	}
	return false
}
