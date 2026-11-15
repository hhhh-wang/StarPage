package identity

var adminRolePermissions = map[string][]string{
	"super_admin": {"*"},
	"admin_manager": {
		"dashboard.view", "admins.read", "admins.write", "audit.read",
	},
	"reviewer": {
		"dashboard.view", "users.read", "works.read", "works.preview", "reviews.read", "reviews.write",
		"reports.read", "reports.write", "jobs.read", "cms.read", "cms.review", "activities.read", "activities.review", "audit.read",
	},
	"finance": {
		"dashboard.view", "users.read", "billing.read", "billing.write", "plans.read", "plans.write",
		"orders.read", "orders.refund", "invoices.read", "invoices.write", "audit.read", "data.export",
	},
	"operator": {
		"dashboard.view", "users.read", "users.write", "works.read", "works.preview", "reviews.read",
		"works.write", "reports.read", "reports.write", "cms.read", "cms.write", "activities.read", "activities.write",
		"activities.review", "ai.read", "ai.write", "jobs.read", "jobs.write", "notifications.write", "audit.read",
		"courses.read", "courses.write", "courses.export", "system.write",
	},
	"auditor": {
		"dashboard.view", "users.read", "works.read", "reviews.read", "reports.read",
		"billing.read", "orders.read", "ai.read", "jobs.read", "audit.read", "data.export",
	},
}

func AdminPermissions(role string) []string {
	permissions := adminRolePermissions[role]
	if permissions == nil {
		return []string{}
	}
	return append([]string(nil), permissions...)
}

func HasAdminPermission(role, permission string) bool {
	for _, allowed := range AdminPermissions(role) {
		if allowed == "*" || allowed == permission {
			return true
		}
	}
	return false
}

func OrgRoleCanManage(role string) bool {
	return role == "owner" || role == "org_admin" || role == "admin"
}

func OrgPermissions(role string) []string {
	if !OrgRoleCanManage(role) && role != RoleTeacher {
		return []string{}
	}
	permissions := []string{"dashboard.read", "members.read", "classes.read", "courses.read", "works.read", "quota.read", "quota.write", "assignments.write", "submissions.review"}
	if OrgRoleCanManage(role) {
		permissions = append(permissions, "members.write", "classes.write", "courses.write", "works.write", "settings.write", "audit.read", "learning.export")
	}
	return permissions
}

func HasOrgPermission(role, permission string) bool {
	for _, allowed := range OrgPermissions(role) {
		if permission == allowed {
			return true
		}
	}
	return permission == "" && len(OrgPermissions(role)) > 0
}
