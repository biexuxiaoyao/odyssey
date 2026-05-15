package fsm

import (
	"context"
	"fmt"
	"sync"
)

// StateSchemaVersion tracks the version of a state machine definition
// for compatibility checking and migration support
type StateSchemaVersion struct {
	Version     string // e.g. "1.0.0", "2.1.0"
	MinVersion  string // Minimum compatible version
	MigrationFn func(ctx context.Context, def Definition) (Definition, error)
}

// VersionCompatResult is the result of a version compatibility check
type VersionCompatResult struct {
	Compatible  bool
	Current     string
	Required    string
	Reason      string
	Migration   *StateSchemaVersion
}

// VersionRegistry manages state schema versions and migrations
type VersionRegistry struct {
	mu       sync.RWMutex
	versions map[string]StateSchemaVersion // version -> schema version info
	order    []string                      // ordered version list
}

// NewVersionRegistry creates a new version registry
func NewVersionRegistry() *VersionRegistry {
	return &VersionRegistry{
		versions: make(map[string]StateSchemaVersion),
		order:    []string{},
	}
}

// Register registers a state schema version
func (r *VersionRegistry) Register(sv StateSchemaVersion) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if sv.Version == "" {
		return fmt.Errorf("version string is required")
	}

	if _, exists := r.versions[sv.Version]; exists {
		return fmt.Errorf("version %q already registered", sv.Version)
	}

	r.versions[sv.Version] = sv
	r.order = append(r.order, sv.Version)
	return nil
}

// CheckCompatibility checks if a definition version is compatible with a required version
func (r *VersionRegistry) CheckCompatibility(currentVersion, requiredVersion string) VersionCompatResult {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := VersionCompatResult{
		Current:  currentVersion,
		Required: requiredVersion,
	}

	if currentVersion == requiredVersion {
		result.Compatible = true
		return result
	}

	current, ok := r.versions[currentVersion]
	if !ok {
		result.Reason = fmt.Sprintf("unknown version %q", currentVersion)
		return result
	}

	required, ok := r.versions[requiredVersion]
	if !ok {
		result.Reason = fmt.Sprintf("unknown required version %q", requiredVersion)
		return result
	}

	// Same major version is compatible
	currentSem, _ := parseSimpleVersion(currentVersion)
	requiredSem, _ := parseSimpleVersion(requiredVersion)

	if currentSem.Major == requiredSem.Major && currentSem.Minor >= requiredSem.Minor {
		result.Compatible = true
		return result
	}

	// Find migration path
	for _, ver := range r.order {
		sv := r.versions[ver]
		if sv.Version == currentVersion && sv.MigrationFn != nil {
			result.Migration = &sv
			result.Reason = fmt.Sprintf("version %q needs migration to %q", currentVersion, requiredVersion)
			return result
		}
	}

	result.Reason = fmt.Sprintf("version %q is not compatible with required %q", currentVersion, requiredVersion)
	return result
}

// Migrate migrates a definition from one version to another
func (r *VersionRegistry) Migrate(ctx context.Context, def Definition, targetVersion string) (Definition, error) {
	r.mu.RLock()
	_, targetExists := r.versions[targetVersion]
	r.mu.RUnlock()

	if !targetExists {
		return Definition{}, fmt.Errorf("target version %q not registered", targetVersion)
	}

	currentVersion := def.Version
	if currentVersion == targetVersion {
		return def, nil
	}

	// Find migration path through registered versions
	r.mu.RLock()
	defer r.mu.RUnlock()

	current := def
	for _, ver := range r.order {
		sv := r.versions[ver]
		if sv.Version == currentVersion && sv.MigrationFn != nil {
			migrated, err := sv.MigrationFn(ctx, current)
			if err != nil {
				return Definition{}, fmt.Errorf("migration from %q failed: %w", sv.Version, err)
			}
			current = migrated
			if current.Version == targetVersion {
				return current, nil
			}
		}
	}

	return Definition{}, fmt.Errorf("no migration path from %q to %q", currentVersion, targetVersion)
}

// GetVersion retrieves a registered version
func (r *VersionRegistry) GetVersion(version string) (StateSchemaVersion, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	sv, ok := r.versions[version]
	return sv, ok
}

// LatestVersion returns the latest registered version
func (r *VersionRegistry) LatestVersion() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.order) == 0 {
		return ""
	}
	return r.order[len(r.order)-1]
}

// ListVersions returns all registered versions
func (r *VersionRegistry) ListVersions() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]string, len(r.order))
	copy(result, r.order)
	return result
}

// ValidateDefinitionVersion checks that a definition has a valid version
func ValidateDefinitionVersion(def Definition) error {
	if def.Version == "" {
		return fmt.Errorf("definition version is required")
	}
	return nil
}

// simpleVersion is a minimal version parser for major.minor.patch
type simpleVersion struct {
	Major int
	Minor int
	Patch int
}

func parseSimpleVersion(s string) (simpleVersion, error) {
	var major, minor, patch int
	n, _ := fmt.Sscanf(s, "%d.%d.%d", &major, &minor, &patch)
	if n < 2 {
		return simpleVersion{}, fmt.Errorf("invalid version %q", s)
	}
	return simpleVersion{Major: major, Minor: minor, Patch: patch}, nil
}
