package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Permission represents a resource-action pair (e.g. "tasks:read").
type Permission struct {
	Resource string
	Action   string
}

// String returns the canonical "resource:action" form.
func (p Permission) String() string {
	return p.Resource + ":" + p.Action
}

// ParsePermission parses "resource:action" into a Permission.
func ParsePermission(s string) (Permission, error) {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Permission{}, fmt.Errorf("invalid permission %q", s)
	}
	return Permission{Resource: parts[0], Action: parts[1]}, nil
}

// Matches returns true if this permission covers the given resource and action.
func (p Permission) Matches(resource, action string) bool {
	if p.Resource != "*" && p.Resource != resource {
		return false
	}
	if p.Action != "*" && action != "*" && p.Action != action {
		return false
	}
	return true
}

// Role is a named collection of permissions.
type Role struct {
	Name        string
	Permissions []Permission
}

// Policy defines an access control rule.
type Policy struct {
	ID        string
	Effect    string // "allow" or "deny"
	Principal string
	Resource  string
	Action    string
}

const (
	Allow = "allow"
	Deny  = "deny"
)

// AccessResult is the outcome of an enforcement check.
type AccessResult struct {
	Allowed       bool
	MatchedPolicy *Policy
}

// Enforcer evaluates access policies.
type Enforcer interface {
	Enforce(principal, resource, action string) AccessResult
	AddPolicy(policy Policy)
	RemovePolicy(id string)
	ListPolicies() []Policy
}

// RoleManager manages roles and principal-role assignments.
type RoleManager interface {
	CreateRole(role Role) error
	GetRole(name string) (Role, bool)
	AssignRole(principal, roleName string) error
	GetRoles(principal string) []Role
}

// --- Predefined roles ---

var (
	// AdminRole has all permissions.
	AdminRole = Role{
		Name: "admin",
		Permissions: []Permission{
			{Resource: "*", Action: "*"},
		},
	}

	// OperatorRole has read/write access to tasks, events, checkpoints, and DLQ.
	OperatorRole = Role{
		Name: "operator",
		Permissions: []Permission{
			{Resource: "tasks", Action: "read"},
			{Resource: "tasks", Action: "write"},
			{Resource: "events", Action: "read"},
			{Resource: "checkpoints", Action: "read"},
			{Resource: "checkpoints", Action: "write"},
			{Resource: "dlq", Action: "read"},
			{Resource: "dlq", Action: "write"},
		},
	}

	// ViewerRole has read-only access to tasks, events, checkpoints, and DLQ.
	ViewerRole = Role{
		Name: "viewer",
		Permissions: []Permission{
			{Resource: "tasks", Action: "read"},
			{Resource: "events", Action: "read"},
			{Resource: "checkpoints", Action: "read"},
			{Resource: "dlq", Action: "read"},
		},
	}
)

// --- MemoryRoleManager ---

// MemoryRoleManager is an in-memory implementation of RoleManager.
type MemoryRoleManager struct {
	mu        sync.RWMutex
	roles     map[string]Role     // name -> Role
	principal map[string][]string // principal -> role names
}

// NewMemoryRoleManager creates a new MemoryRoleManager with predefined roles.
func NewMemoryRoleManager() *MemoryRoleManager {
	m := &MemoryRoleManager{
		roles:     make(map[string]Role),
		principal: make(map[string][]string),
	}
	m.roles[AdminRole.Name] = AdminRole
	m.roles[OperatorRole.Name] = OperatorRole
	m.roles[ViewerRole.Name] = ViewerRole
	m.principal["admin"] = []string{AdminRole.Name}
	m.principal["operator"] = []string{OperatorRole.Name}
	m.principal["viewer"] = []string{ViewerRole.Name}
	return m
}

func (m *MemoryRoleManager) CreateRole(role Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if role.Name == "" {
		return fmt.Errorf("role name is required")
	}
	m.roles[role.Name] = role
	return nil
}

func (m *MemoryRoleManager) GetRole(name string) (Role, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	role, ok := m.roles[name]
	return role, ok
}

func (m *MemoryRoleManager) AssignRole(principal, roleName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if principal == "" {
		return fmt.Errorf("principal is required")
	}
	if _, ok := m.roles[roleName]; !ok {
		return fmt.Errorf("role %q not found", roleName)
	}
	for _, existing := range m.principal[principal] {
		if existing == roleName {
			return nil
		}
	}
	m.principal[principal] = append(m.principal[principal], roleName)
	return nil
}

func (m *MemoryRoleManager) GetRoles(principal string) []Role {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := m.principal[principal]
	roles := make([]Role, 0, len(names))
	for _, name := range names {
		if role, ok := m.roles[name]; ok {
			roles = append(roles, role)
		}
	}
	return roles
}

// --- MemoryEnforcer ---

// MemoryEnforcer is an in-memory implementation of Enforcer.
type MemoryEnforcer struct {
	mu       sync.RWMutex
	policies map[string]Policy // id -> Policy
	roles    RoleManager
}

// NewMemoryEnforcer creates a new MemoryEnforcer with the given RoleManager.
func NewMemoryEnforcer(roles RoleManager) *MemoryEnforcer {
	return &MemoryEnforcer{
		policies: make(map[string]Policy),
		roles:    roles,
	}
}

func (e *MemoryEnforcer) AddPolicy(policy Policy) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if policy.ID == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		policy.ID = "pol_" + hex.EncodeToString(b)
	}
	e.policies[policy.ID] = policy
}

func (e *MemoryEnforcer) RemovePolicy(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.policies, id)
}

func (e *MemoryEnforcer) ListPolicies() []Policy {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := make([]Policy, 0, len(e.policies))
	for _, p := range e.policies {
		result = append(result, p)
	}
	return result
}

func (e *MemoryEnforcer) Enforce(principal, resource, action string) AccessResult {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Collect all applicable policies for this principal.
	var denyPolicy *Policy
	var allowPolicy *Policy

	for _, p := range e.policies {
		if p.Principal != principal && p.Principal != "*" {
			continue
		}
		if !matchResourceAction(p.Resource, p.Action, resource, action) {
			continue
		}
		switch p.Effect {
		case "deny":
			denyPolicy = &p
		case "allow":
			allowPolicy = &p
		}
	}

	// Explicit deny takes precedence.
	if denyPolicy != nil {
		return AccessResult{Allowed: false, MatchedPolicy: denyPolicy}
	}
	if allowPolicy != nil {
		return AccessResult{Allowed: true, MatchedPolicy: allowPolicy}
	}

	// Fall back to role-based permissions.
	roles := e.roles.GetRoles(principal)
	for _, role := range roles {
		for _, perm := range role.Permissions {
			if perm.Matches(resource, action) {
				return AccessResult{Allowed: true, MatchedPolicy: nil}
			}
		}
	}

	return AccessResult{Allowed: false, MatchedPolicy: nil}
}

// matchResourceAction checks whether a policy's resource and action patterns
// match the requested resource and action.
func matchResourceAction(policyResource, policyAction, resource, action string) bool {
	if policyResource != "*" && policyResource != resource {
		return false
	}
	if policyAction != "*" && policyAction != action {
		return false
	}
	return true
}

type cacheEntry struct {
	result    AccessResult
	expiresAt time.Time
}

type CachingEnforcer struct {
	inner     Enforcer
	mu        sync.RWMutex
	cache     map[string]cacheEntry
	ttl       time.Duration
	maxSize   int
}

func NewCachingEnforcer(inner Enforcer, ttl time.Duration) *CachingEnforcer {
	return NewCachingEnforcerWithMax(inner, ttl, 10000)
}

func NewCachingEnforcerWithMax(inner Enforcer, ttl time.Duration, maxSize int) *CachingEnforcer {
	return &CachingEnforcer{
		inner:   inner,
		cache:   make(map[string]cacheEntry),
		ttl:     ttl,
		maxSize: maxSize,
	}
}

func cacheKey(principal, resource, action string) string {
	return principal + "\x00" + resource + "\x00" + action
}

func (c *CachingEnforcer) Enforce(principal, resource, action string) AccessResult {
	key := cacheKey(principal, resource, action)

	c.mu.RLock()
	entry, ok := c.cache[key]
	c.mu.RUnlock()

	if ok && time.Now().Before(entry.expiresAt) {
		return entry.result
	}

	result := c.inner.Enforce(principal, resource, action)

	c.mu.Lock()
	if len(c.cache) >= c.maxSize {
		now := time.Now()
		for k, v := range c.cache {
			if now.After(v.expiresAt) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= c.maxSize {
			c.cache = make(map[string]cacheEntry)
		}
	}
	c.cache[key] = cacheEntry{
		result:    result,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()

	return result
}

func (c *CachingEnforcer) AddPolicy(policy Policy) {
	c.inner.AddPolicy(policy)
	c.InvalidateAll()
}

func (c *CachingEnforcer) RemovePolicy(id string) {
	c.inner.RemovePolicy(id)
	c.InvalidateAll()
}

func (c *CachingEnforcer) ListPolicies() []Policy {
	return c.inner.ListPolicies()
}

func (c *CachingEnforcer) Invalidate(principal, resource, action string) {
	key := cacheKey(principal, resource, action)
	c.mu.Lock()
	delete(c.cache, key)
	c.mu.Unlock()
}

func (c *CachingEnforcer) InvalidateAll() {
	c.mu.Lock()
	c.cache = make(map[string]cacheEntry)
	c.mu.Unlock()
}

func (c *CachingEnforcer) CacheSize() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache)
}
