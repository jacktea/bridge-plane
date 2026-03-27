package rbac

var rolePermissions = map[string]map[string]struct{}{
	"admin": {
		"*": {},
	},
	"dev": {
		"connection:create": {},
		"connection:update": {},
		"connection:delete": {},
		"connection:list":   {},
		"connection:start":  {},
		"connection:stop":   {},
		"secret:create":     {},
		"secret:list":       {},
		"secret:delete":     {},
		"agent:list":        {},
		"agent:delete":      {},
		"audit:list":        {},
	},
	"readonly": {
		"connection:list": {},
		"agent:list":      {},
		"audit:list":      {},
	},
}

type Policy struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

func HasPermission(role, permission string) bool {
	permissions, ok := rolePermissions[role]
	if !ok {
		return false
	}
	if _, ok := permissions["*"]; ok {
		return true
	}
	_, ok = permissions[permission]
	return ok
}

func IsValidRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}

func Policies() []Policy {
	policies := make([]Policy, 0, len(rolePermissions))
	for role, permissions := range rolePermissions {
		items := make([]string, 0, len(permissions))
		for permission := range permissions {
			items = append(items, permission)
		}
		policies = append(policies, Policy{Role: role, Permissions: items})
	}
	return policies
}
