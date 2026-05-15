package plugins

import (
	"context"
	"fmt"
	"sync"
)

// SemVer represents a semantic version (major.minor.patch)
type SemVer struct {
	Major int
	Minor int
	Patch int
}

// ParseSemVer parses a version string like "1.2.3"
func ParseSemVer(s string) (SemVer, error) {
	var major, minor, patch int
	n, err := fmt.Sscanf(s, "%d.%d.%d", &major, &minor, &patch)
	if err != nil || n != 3 {
		return SemVer{}, fmt.Errorf("invalid semver %q: %w", s, err)
	}
	return SemVer{Major: major, Minor: minor, Patch: patch}, nil
}

// String returns the string representation
func (v SemVer) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compatible checks if this version is compatible with another
// - Major must match exactly
	// - Minor must be <= (backward compatible)
// - Patch is always compatible
func (v SemVer) Compatible(with SemVer) bool {
	if v.Major != with.Major {
		return false
	}
	if v.Minor > with.Minor {
		return false
	}
	return true
}

// GreaterThan checks if this version is greater than another
func (v SemVer) GreaterThan(other SemVer) bool {
	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}
	return v.Patch > other.Patch
}

// MigrationStep represents a single migration step
type MigrationStep struct {
	FromVersion SemVer
	ToVersion   SemVer
	Migrate     func(ctx context.Context, data []byte) ([]byte, error)
}

// CompatibilityInfo describes compatibility metadata for a plugin
type CompatibilityInfo struct {
	PluginID       string
	MinHostVersion SemVer // Minimum Odyssey runtime version required
	MaxHostVersion SemVer // Maximum Odyssey runtime version supported
	Migrations     []MigrationStep
}

// CompatibilityResult is the result of a compatibility check
type CompatibilityResult struct {
	Compatible  bool
	PluginID    string
	PluginVer   SemVer
	HostVer     SemVer
	Reason      string
	Migration   *MigrationStep // Suggested migration if incompatible
}

// CompatibilityChecker checks plugin compatibility with the runtime
type CompatibilityChecker struct {
	mu          sync.RWMutex
	hostVersion SemVer
	compatMap   map[string]CompatibilityInfo // plugin_id -> info
}

// NewCompatibilityChecker creates a new compatibility checker
func NewCompatibilityChecker(hostVersion SemVer) *CompatibilityChecker {
	return &CompatibilityChecker{
		hostVersion: hostVersion,
		compatMap:   make(map[string]CompatibilityInfo),
	}
}

// RegisterCompatibility registers compatibility info for a plugin
func (cc *CompatibilityChecker) RegisterCompatibility(info CompatibilityInfo) error {
	cc.mu.Lock()
	defer cc.mu.Unlock()

	if info.PluginID == "" {
		return fmt.Errorf("plugin ID is required")
	}

	cc.compatMap[info.PluginID] = info
	return nil
}

// Check checks if a plugin is compatible with the current host version
func (cc *CompatibilityChecker) Check(pluginID string, pluginVersion SemVer) CompatibilityResult {
	cc.mu.RLock()
	defer cc.mu.RUnlock()

	result := CompatibilityResult{
		PluginID:  pluginID,
		PluginVer: pluginVersion,
		HostVer:   cc.hostVersion,
	}

	info, ok := cc.compatMap[pluginID]
	if !ok {
		result.Compatible = true // No constraints registered, assume compatible
		return result
	}

	// Check host version range
	if cc.hostVersion.GreaterThan(info.MaxHostVersion) {
		result.Compatible = false
		result.Reason = fmt.Sprintf("host version %s exceeds max supported %s", cc.hostVersion, info.MaxHostVersion)
		return result
	}

	if info.MinHostVersion.GreaterThan(cc.hostVersion) {
		result.Compatible = false
		result.Reason = fmt.Sprintf("host version %s below minimum required %s", cc.hostVersion, info.MinHostVersion)
		return result
	}

	// Check for needed migrations
	for i := len(info.Migrations) - 1; i >= 0; i-- {
		migration := info.Migrations[i]
		if pluginVersion.Compatible(migration.ToVersion) {
			break
		}
		if pluginVersion.Compatible(migration.FromVersion) && !pluginVersion.Compatible(migration.ToVersion) {
			result.Compatible = false
			result.Reason = fmt.Sprintf("plugin version %s needs migration to %s", pluginVersion, migration.ToVersion)
			result.Migration = &info.Migrations[i]
			return result
		}
	}

	result.Compatible = true
	return result
}

// MigratePlugin runs a migration for a plugin
func (cc *CompatibilityChecker) MigratePlugin(ctx context.Context, pluginID string, currentData []byte) ([]byte, error) {
	cc.mu.RLock()
	info, ok := cc.compatMap[pluginID]
	cc.mu.RUnlock()

	if !ok {
		return currentData, nil // No migrations needed
	}

	data := currentData
	for _, migration := range info.Migrations {
		migrated, err := migration.Migrate(ctx, data)
		if err != nil {
			return nil, fmt.Errorf("migration %s -> %s failed: %w", migration.FromVersion, migration.ToVersion, err)
		}
		data = migrated
	}

	return data, nil
}

// SetHostVersion updates the host version (useful for testing)
func (cc *CompatibilityChecker) SetHostVersion(v SemVer) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	cc.hostVersion = v
}

// GetHostVersion returns the current host version
func (cc *CompatibilityChecker) GetHostVersion() SemVer {
	cc.mu.RLock()
	defer cc.mu.RUnlock()
	return cc.hostVersion
}

// ListPlugins returns all registered plugin compatibility info
func (cc *CompatibilityChecker) ListPlugins() []CompatibilityInfo {
	cc.mu.RLock()
	defer cc.mu.RUnlock()

	result := make([]CompatibilityInfo, 0, len(cc.compatMap))
	for _, info := range cc.compatMap {
		result = append(result, info)
	}
	return result
}

// ValidateAll checks all registered plugins for compatibility
func (cc *CompatibilityChecker) ValidateAll(pluginVersions map[string]SemVer) []CompatibilityResult {
	cc.mu.RLock()
	defer cc.mu.RUnlock()

	results := make([]CompatibilityResult, 0, len(pluginVersions))
	for pluginID, version := range pluginVersions {
		result := cc.Check(pluginID, version)
		results = append(results, result)
	}
	return results
}
