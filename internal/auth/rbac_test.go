package auth_test

import (
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/auth"
)

// TestRBAC_AdminRoleHasAllPermissions verifies admin role permissions
func TestRBAC_AdminRoleHasAllPermissions(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Admin should have access to everything
	resources := []string{"tasks", "events", "checkpoints", "dlq", "config", "users"}
	actions := []string{"read", "write", "delete", "*"}

	for _, resource := range resources {
		for _, action := range actions {
			result := enforcer.Enforce("admin", resource, action)
			if !result.Allowed {
				t.Errorf("admin should have %s:%s", resource, action)
			}
		}
	}
}

// TestRBAC_ViewerRoleReadOnly verifies viewer role restrictions
func TestRBAC_ViewerRoleReadOnly(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Viewer should read tasks
	result := enforcer.Enforce("viewer", "tasks", "read")
	if !result.Allowed {
		t.Error("viewer should read tasks")
	}

	// Viewer should not write tasks
	result = enforcer.Enforce("viewer", "tasks", "write")
	if result.Allowed {
		t.Error("viewer should not write tasks")
	}

	// Viewer should not delete
	result = enforcer.Enforce("viewer", "tasks", "delete")
	if result.Allowed {
		t.Error("viewer should not delete tasks")
	}

	// Viewer should not access config
	result = enforcer.Enforce("viewer", "config", "read")
	if result.Allowed {
		t.Error("viewer should not access config")
	}
}

// TestRBAC_OperatorRole verifies operator role permissions
func TestRBAC_OperatorRole(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Operator should read/write tasks
	result := enforcer.Enforce("operator", "tasks", "read")
	if !result.Allowed {
		t.Error("operator should read tasks")
	}
	result = enforcer.Enforce("operator", "tasks", "write")
	if !result.Allowed {
		t.Error("operator should write tasks")
	}

	// Operator should not manage users
	result = enforcer.Enforce("operator", "users", "write")
	if result.Allowed {
		t.Error("operator should not manage users")
	}
}

// TestRBAC_ExplicitDeny overrides verifies explicit deny policy
func TestRBAC_ExplicitDenyOverrides(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Add explicit deny policy for viewer writing tasks
	enforcer.AddPolicy(auth.Policy{
		Effect:    auth.Deny,
		Principal: "viewer",
		Resource:  "tasks",
		Action:    "write",
	})

	// Explicit deny should override role permission
	result := enforcer.Enforce("viewer", "tasks", "write")
	if result.Allowed {
		t.Error("explicit deny should override")
	}
}

// TestRBAC_WildcardPermissions verifies wildcard matching
func TestRBAC_WildcardPermissions(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Admin has admin:* permission
	result := enforcer.Enforce("admin", "admin", "manage")
	if !result.Allowed {
		t.Error("admin should have admin:manage")
	}

	result = enforcer.Enforce("admin", "admin", "anything")
	if !result.Allowed {
		t.Error("admin should have admin:anything")
	}
}

// TestRBAC_CustomRole verifies custom role creation
func TestRBAC_CustomRole(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Create custom role
	err := manager.CreateRole(auth.Role{
		Name: "reviewer",
		Permissions: []auth.Permission{
			{Resource: "tasks", Action: "read"},
			{Resource: "tasks", Action: "write"},
			{Resource: "dlq", Action: "read"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Assign role to user
	err = manager.AssignRole("user-reviewer", "reviewer")
	if err != nil {
		t.Fatal(err)
	}

	// User should have reviewer permissions
	result := enforcer.Enforce("user-reviewer", "tasks", "read")
	if !result.Allowed {
		t.Error("reviewer should read tasks")
	}
	result = enforcer.Enforce("user-reviewer", "dlq", "read")
	if !result.Allowed {
		t.Error("reviewer should read dlq")
	}
	result = enforcer.Enforce("user-reviewer", "config", "read")
	if result.Allowed {
		t.Error("reviewer should not access config")
	}
}

// TestRBAC_MultipleRoles verifies multiple role assignment
func TestRBAC_MultipleRoles(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	enforcer := auth.NewMemoryEnforcer(manager)

	// Assign both viewer and operator to same principal
	manager.AssignRole("multi-user", "viewer")
	manager.AssignRole("multi-user", "operator")

	// Should have union of permissions
	result := enforcer.Enforce("multi-user", "tasks", "write")
	if !result.Allowed {
		t.Error("multi-user should write tasks (via operator)")
	}
	result = enforcer.Enforce("multi-user", "events", "read")
	if !result.Allowed {
		t.Error("multi-user should read events (via viewer)")
	}
	result = enforcer.Enforce("multi-user", "config", "read")
	if result.Allowed {
		t.Error("multi-user should not access config")
	}
}

// TestRBAC_GetRoles verifies role retrieval
func TestRBAC_GetRoles(t *testing.T) {
	manager := auth.NewMemoryRoleManager()

	manager.AssignRole("user-1", "viewer")
	manager.AssignRole("user-1", "operator")

	roles := manager.GetRoles("user-1")
	if len(roles) != 2 {
		t.Fatalf("expected 2 roles, got %d", len(roles))
	}

	roleNames := make(map[string]bool)
	for _, r := range roles {
		roleNames[r.Name] = true
	}
	if !roleNames["viewer"] || !roleNames["operator"] {
		t.Error("expected viewer and operator roles")
	}
}

// TestRBAC_PermissionMatches verifies permission matching
func TestRBAC_PermissionMatches(t *testing.T) {
	perm := auth.Permission{Resource: "tasks", Action: "write"}

	if !perm.Matches("tasks", "write") {
		t.Error("should match exact")
	}
	if !perm.Matches("tasks", "*") {
		t.Error("should match wildcard action")
	}
	if perm.Matches("events", "write") {
		t.Error("should not match different resource")
	}
	if perm.Matches("tasks", "read") {
		t.Error("should not match different action")
	}
}

// TestRBAC_ParsePermission verifies permission parsing
func TestRBAC_ParsePermission(t *testing.T) {
	perm, err := auth.ParsePermission("tasks:write")
	if err != nil {
		t.Fatal(err)
	}
	if perm.Resource != "tasks" || perm.Action != "write" {
		t.Errorf("expected tasks:write, got %s:%s", perm.Resource, perm.Action)
	}

	perm, err = auth.ParsePermission("admin:*")
	if err != nil {
		t.Fatal(err)
	}
	if perm.Resource != "admin" || perm.Action != "*" {
		t.Errorf("expected admin:*, got %s:%s", perm.Resource, perm.Action)
	}

	_, err = auth.ParsePermission("invalid")
	if err == nil {
		t.Error("expected error for invalid format")
	}
}

func TestCachingEnforcer_CachesDecisions(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	inner := auth.NewMemoryEnforcer(manager)
	cached := auth.NewCachingEnforcer(inner, 5*time.Minute)

	result := cached.Enforce("admin", "tasks", "read")
	if !result.Allowed {
		t.Error("admin should read tasks")
	}
	if cached.CacheSize() != 1 {
		t.Fatalf("expected cache size 1, got %d", cached.CacheSize())
	}

	result2 := cached.Enforce("admin", "tasks", "read")
	if !result2.Allowed {
		t.Error("admin should read tasks (cached)")
	}
}

func TestCachingEnforcer_InvalidatesOnPolicyChange(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	inner := auth.NewMemoryEnforcer(manager)
	cached := auth.NewCachingEnforcer(inner, 5*time.Minute)

	result := cached.Enforce("viewer", "tasks", "write")
	if result.Allowed {
		t.Error("viewer should not write tasks")
	}

	cached.AddPolicy(auth.Policy{
		Effect:    auth.Allow,
		Principal: "viewer",
		Resource:  "tasks",
		Action:    "write",
	})

	if cached.CacheSize() != 0 {
		t.Fatalf("expected cache cleared after policy change, got %d", cached.CacheSize())
	}

	result = cached.Enforce("viewer", "tasks", "write")
	if !result.Allowed {
		t.Error("viewer should write tasks after policy add")
	}
}

func TestCachingEnforcer_TTLExpiry(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	inner := auth.NewMemoryEnforcer(manager)
	cached := auth.NewCachingEnforcer(inner, 50*time.Millisecond)

	result := cached.Enforce("admin", "tasks", "read")
	if !result.Allowed {
		t.Error("admin should read tasks")
	}
	if cached.CacheSize() != 1 {
		t.Fatalf("expected cache size 1, got %d", cached.CacheSize())
	}

	time.Sleep(100 * time.Millisecond)

	inner.AddPolicy(auth.Policy{
		Effect:    auth.Deny,
		Principal: "admin",
		Resource:  "tasks",
		Action:    "read",
	})

	result = cached.Enforce("admin", "tasks", "read")
	if result.Allowed {
		t.Error("expired cache should not serve stale result")
	}
}

func TestCachingEnforcer_InvalidateSpecific(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	inner := auth.NewMemoryEnforcer(manager)
	cached := auth.NewCachingEnforcer(inner, 5*time.Minute)

	cached.Enforce("admin", "tasks", "read")
	cached.Enforce("admin", "events", "read")
	if cached.CacheSize() != 2 {
		t.Fatalf("expected cache size 2, got %d", cached.CacheSize())
	}

	cached.Invalidate("admin", "tasks", "read")
	if cached.CacheSize() != 1 {
		t.Fatalf("expected cache size 1 after invalidation, got %d", cached.CacheSize())
	}
}

func TestCachingEnforcer_MaxSizeEviction(t *testing.T) {
	manager := auth.NewMemoryRoleManager()
	inner := auth.NewMemoryEnforcer(manager)
	cached := auth.NewCachingEnforcerWithMax(inner, 5*time.Minute, 3)

	cached.Enforce("admin", "tasks", "read")
	cached.Enforce("admin", "events", "read")
	cached.Enforce("admin", "dlq", "read")
	if cached.CacheSize() != 3 {
		t.Fatalf("expected cache size 3, got %d", cached.CacheSize())
	}

	cached.Enforce("admin", "checkpoints", "read")
	if cached.CacheSize() > 3 {
		t.Fatalf("expected cache size <= 3 after eviction, got %d", cached.CacheSize())
	}
}
