package authz

import (
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

var allRoles = []domain.RoleName{
	domain.RoleAnalyst,
	domain.RoleSupervisor,
	domain.RoleAdmin,
}

var allPermissions = []Permission{
	PermissionProfileRead,
	PermissionFinancialRead,
	PermissionFinancialWrite,
	PermissionExceptionInvestigate,
	PermissionExceptionResolve,
	PermissionExceptionApprove,
	PermissionApprovalDecide,
	PermissionPeriodClose,
	PermissionPeriodWrite,
	PermissionOrganizationRead,
	PermissionOrganizationWrite,
	PermissionConfigRead,
	PermissionConfigRuleWrite,
	PermissionConfigProviderWrite,
	PermissionConfigBankWrite,
	PermissionConfigUserWrite,
	PermissionAPIKeyWrite,
	PermissionAuditRead,
	PermissionReportExport,
}

func TestCanMatrix(t *testing.T) {
	expected := map[domain.RoleName][]Permission{
		domain.RoleAnalyst: {
			PermissionProfileRead,
			PermissionFinancialRead,
			PermissionFinancialWrite,
			PermissionExceptionInvestigate,
			PermissionExceptionResolve,
			PermissionOrganizationRead,
			PermissionConfigRead,
			PermissionAuditRead,
			PermissionReportExport,
		},
		domain.RoleSupervisor: {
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
		},
		domain.RoleAdmin: {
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
		},
	}

	for roleName, granted := range expected {
		t.Run(string(roleName), func(t *testing.T) {
			roles := []domain.Role{{Name: roleName}}
			for _, permission := range allPermissions {
				want := containsPermission(granted, permission)
				if got := Can(roles, permission); got != want {
					t.Errorf("Can(%s, %s) = %t, want %t", roleName, permission, got, want)
				}
			}
		})
	}
}

func TestCanUnionOfRoles(t *testing.T) {
	roles := []domain.Role{
		{Name: domain.RoleAnalyst},
		{Name: domain.RoleSupervisor},
	}

	if !Can(roles, PermissionFinancialWrite) {
		t.Error("analyst+supervisor should inherit financial.write from analyst")
	}
	if !Can(roles, PermissionExceptionApprove) {
		t.Error("analyst+supervisor should inherit exception.approve from supervisor")
	}
	if Can(roles, PermissionOrganizationWrite) {
		t.Error("analyst+supervisor should not have organization.write")
	}
}

func TestCanDeniesEmptyRoles(t *testing.T) {
	if Can(nil, PermissionFinancialRead) {
		t.Error("empty roles should not grant any permission")
	}
}

func TestCanDeniesUnknownRole(t *testing.T) {
	roles := []domain.Role{{Name: domain.RoleName("owner")}}
	if Can(roles, PermissionFinancialRead) {
		t.Error("unknown role should not grant any permission")
	}
}

func TestCanDeniesUnknownPermission(t *testing.T) {
	roles := []domain.Role{{Name: domain.RoleAdmin}}
	if Can(roles, Permission("unknown.permission")) {
		t.Error("unknown permission should be denied")
	}
}

func TestAnalystCannotApprove(t *testing.T) {
	roles := []domain.Role{{Name: domain.RoleAnalyst}}
	if Can(roles, PermissionExceptionApprove) {
		t.Error("analyst should not have exception.approve")
	}
}

func TestAdminHasAllPermissions(t *testing.T) {
	roles := []domain.Role{{Name: domain.RoleAdmin}}
	for _, permission := range allPermissions {
		if !Can(roles, permission) {
			t.Errorf("admin should have %s", permission)
		}
	}
}

func TestSupervisorCanWriteRule(t *testing.T) {
	roles := []domain.Role{{Name: domain.RoleSupervisor}}
	if !Can(roles, PermissionConfigRuleWrite) {
		t.Error("supervisor should have config.rule.write")
	}
}

func TestMatrixCoversAllRoles(t *testing.T) {
	for _, roleName := range allRoles {
		if _, ok := rolePermissions[roleName]; !ok {
			t.Errorf("role %s has no permission entry", roleName)
		}
	}
}

func TestMatrixCoversAllPermissions(t *testing.T) {
	for _, permission := range allPermissions {
		granted := false
		for _, permissions := range rolePermissions {
			if _, ok := permissions[permission]; ok {
				granted = true
				break
			}
		}
		if !granted {
			t.Errorf("permission %s is not granted to any role", permission)
		}
	}
}

func TestMatrixUsesKnownPermissions(t *testing.T) {
	known := make(map[Permission]struct{}, len(allPermissions))
	for _, permission := range allPermissions {
		known[permission] = struct{}{}
	}

	for roleName, permissions := range rolePermissions {
		for permission := range permissions {
			if _, ok := known[permission]; !ok {
				t.Errorf("role %s references unknown permission %s", roleName, permission)
			}
		}
	}
}

func TestAllPermissionsAreUnique(t *testing.T) {
	seen := make(map[Permission]struct{}, len(allPermissions))
	for _, permission := range allPermissions {
		if _, ok := seen[permission]; ok {
			t.Errorf("duplicate permission %s", permission)
		}
		seen[permission] = struct{}{}
	}
}

func containsPermission(permissions []Permission, target Permission) bool {
	for _, permission := range permissions {
		if permission == target {
			return true
		}
	}
	return false
}
