package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"time"
)

// Version represents a versioned knowledge snapshot
type Version struct {
	ID            string
	TaskID        string
	PluginID      string
	Version       int64
	ParentVersion string
	Frozen        bool
	SchemaVersion string
	RecordHashes  map[string]string // entity_id -> record_hash
	CreatedAt     time.Time
}

// Record represents a single knowledge entity record
type Record struct {
	ID                 string
	KnowledgeVersionID string
	EntityType         string
	EntityID           string
	RecordHash         string
	Payload            []byte
	CreatedAt          time.Time
}

// Snapshot is a read-only view of knowledge at a specific version
type Snapshot struct {
	Version  Version
	Records  []Record
	ReadOnly bool
}

// Schema defines the structure of knowledge entities
type Schema struct {
	EntityTypes []EntityType
	Version     string
}

// EntityType defines the structure of a single entity type
type EntityType struct {
	Name       string
	Fields     []Field
	References []Reference
}

// Field defines a field in an entity
type Field struct {
	Name     string
	Type     string
	Required bool
}

// Reference defines a cross-entity reference
type Reference struct {
	Name         string
	TargetEntity string
	TargetField  string
}

// WriteRequest represents a request to write knowledge
type WriteRequest struct {
	TaskID         string
	PluginID       string
	CurrentVersion string
	Writes         []Write
}

// Write represents a single write operation
type Write struct {
	EntityType string
	EntityID   string
	Payload    []byte
}

// ValidationResult is the result of validating writes
type ValidationResult struct {
	Valid  bool
	Errors []ValidationError
}

// ValidationError represents a validation failure
type ValidationError struct {
	EntityType string
	EntityID   string
	Field      string
	Message    string
}

// Store defines the persistence interface for knowledge
type Store interface {
	CreateVersion(ctx context.Context, version Version) error
	GetVersion(ctx context.Context, versionID string) (Version, error)
	GetLatestVersion(ctx context.Context, taskID string) (Version, error)
	UpdateVersion(ctx context.Context, version Version) error
	FreezeVersion(ctx context.Context, versionID string) error

	CreateRecord(ctx context.Context, record Record) error
	GetRecordsByVersion(ctx context.Context, versionID string) ([]Record, error)
	GetRecord(ctx context.Context, versionID string, entityType string, entityID string) (Record, error)
}

// Manager handles knowledge operations
type Manager struct {
	store Store
}

// NewManager creates a new knowledge manager
func NewManager(store Store) *Manager {
	return &Manager{store: store}
}

func (m *Manager) GetLatestVersion(ctx context.Context, taskID string) (Version, error) {
	return m.store.GetLatestVersion(ctx, taskID)
}

// CreateSnapshot creates a new knowledge version from writes
func (m *Manager) CreateSnapshot(ctx context.Context, req WriteRequest, schema Schema) (*Version, error) {
	// Validate current version exists and is not frozen
	if req.CurrentVersion != "" {
		current, err := m.store.GetVersion(ctx, req.CurrentVersion)
		if err != nil {
			return nil, fmt.Errorf("current version not found: %w", err)
		}
		if current.Frozen {
			return nil, errors.New("cannot write to frozen knowledge version")
		}
	}

	// Validate writes against schema
	validation := m.validateWrites(req.Writes, schema)
	if !validation.Valid {
		return nil, fmt.Errorf("validation failed: %v", validation.Errors)
	}

	// Validate cross-references
	if err := m.validateReferences(ctx, req.Writes, schema); err != nil {
		return nil, fmt.Errorf("reference validation failed: %w", err)
	}

	// Create new version
	now := time.Now().UTC()
	version := Version{
		ID:            generateVersionID(),
		TaskID:        req.TaskID,
		PluginID:      req.PluginID,
		Version:       now.UnixNano(),
		ParentVersion: req.CurrentVersion,
		Frozen:        false,
		SchemaVersion: schema.Version,
		RecordHashes:  make(map[string]string),
		CreatedAt:     now,
	}

	if err := m.store.CreateVersion(ctx, version); err != nil {
		return nil, fmt.Errorf("failed to create version: %w", err)
	}

	// Create records and compute hashes
	for _, write := range req.Writes {
		hash := computeHash(write.Payload)
		record := Record{
			ID:                 generateRecordID(),
			KnowledgeVersionID: version.ID,
			EntityType:         write.EntityType,
			EntityID:           write.EntityID,
			RecordHash:         hash,
			Payload:            write.Payload,
			CreatedAt:          now,
		}
		if err := m.store.CreateRecord(ctx, record); err != nil {
			return nil, fmt.Errorf("failed to create record: %w", err)
		}
		version.RecordHashes[write.EntityID] = hash
	}

	if err := m.store.UpdateVersion(ctx, version); err != nil {
		return nil, fmt.Errorf("failed to update version hashes: %w", err)
	}

	return &version, nil
}

// GetSnapshot retrieves a read-only snapshot of knowledge
func (m *Manager) GetSnapshot(ctx context.Context, versionID string) (*Snapshot, error) {
	version, err := m.store.GetVersion(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("version not found: %w", err)
	}

	records, err := m.store.GetRecordsByVersion(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get records: %w", err)
	}

	return &Snapshot{
		Version:  version,
		Records:  records,
		ReadOnly: true,
	}, nil
}

// FreezeVersion marks a version as immutable
func (m *Manager) FreezeVersion(ctx context.Context, versionID string) error {
	version, err := m.store.GetVersion(ctx, versionID)
	if err != nil {
		return fmt.Errorf("version not found: %w", err)
	}
	if version.Frozen {
		return nil // Already frozen
	}
	return m.store.FreezeVersion(ctx, versionID)
}

// Rollback performs a safe rollback from the current version to a target version.
// It validates the rollback is safe, freezes the current version for audit,
// then creates a new version that restores the target version's records.
// This preserves the audit trail: no data is deleted, only superseded.
func (m *Manager) Rollback(ctx context.Context, taskID, pluginID, fromVersionID, toVersionID, reason string) (*Version, error) {
	// Validate rollback is safe.
	if err := m.ValidateRollback(ctx, fromVersionID, toVersionID); err != nil {
		return nil, fmt.Errorf("rollback validation failed: %w", err)
	}

	// Freeze the current version for audit trail.
	if err := m.FreezeVersion(ctx, fromVersionID); err != nil {
		return nil, fmt.Errorf("freeze current version: %w", err)
	}

	// Get the target snapshot.
	snapshot, err := m.GetSnapshot(ctx, toVersionID)
	if err != nil {
		return nil, fmt.Errorf("get target snapshot: %w", err)
	}

	// Re-create the target version's records as a new version.
	now := time.Now().UTC()
	version := Version{
		ID:            generateVersionID(),
		TaskID:        taskID,
		PluginID:      pluginID,
		Version:       now.UnixNano(),
		ParentVersion: fromVersionID,
		Frozen:        false,
		SchemaVersion: snapshot.Version.SchemaVersion,
		RecordHashes:  make(map[string]string),
		CreatedAt:     now,
	}

	if err := m.store.CreateVersion(ctx, version); err != nil {
		return nil, fmt.Errorf("create rollback version: %w", err)
	}

	for _, record := range snapshot.Records {
		newRecord := Record{
			ID:                 generateRecordID(),
			KnowledgeVersionID: version.ID,
			EntityType:         record.EntityType,
			EntityID:           record.EntityID,
			RecordHash:         record.RecordHash,
			Payload:            append([]byte{}, record.Payload...),
			CreatedAt:          now,
		}
		if err := m.store.CreateRecord(ctx, newRecord); err != nil {
			return nil, fmt.Errorf("create rollback record: %w", err)
		}
		version.RecordHashes[record.EntityID] = record.RecordHash
	}

	if err := m.store.UpdateVersion(ctx, version); err != nil {
		return nil, fmt.Errorf("update rollback version: %w", err)
	}

	return &version, nil
}

// ValidateRollback checks if rollback is safe
func (m *Manager) ValidateRollback(ctx context.Context, fromVersionID, toVersionID string) error {
	// Get version chain
	versions, err := m.getVersionChain(ctx, fromVersionID)
	if err != nil {
		return fmt.Errorf("failed to get version chain: %w", err)
	}

	// Check if toVersion is in the chain
	found := false
	for _, v := range versions {
		if v.ID == toVersionID {
			found = true
			break
		}
	}
	if !found {
		return errors.New("target version is not an ancestor of current version")
	}

	// Check for cross-reference impact
	fromSnapshot, err := m.GetSnapshot(ctx, fromVersionID)
	if err != nil {
		return err
	}

	toSnapshot, err := m.GetSnapshot(ctx, toVersionID)
	if err != nil {
		return err
	}

	// Find records that would be lost
	lostRefs := m.findLostReferences(fromSnapshot, toSnapshot)
	if len(lostRefs) > 0 {
		return fmt.Errorf("rollback would lose %d cross-references: %v", len(lostRefs), lostRefs)
	}

	return nil
}

// validateWrites validates writes against schema
func (m *Manager) validateWrites(writes []Write, schema Schema) ValidationResult {
	result := ValidationResult{Valid: true}
	if len(schema.EntityTypes) == 0 {
		return result
	}

	entityTypeMap := make(map[string]EntityType)
	for _, et := range schema.EntityTypes {
		entityTypeMap[et.Name] = et
	}

	for _, write := range writes {
		entityType, ok := entityTypeMap[write.EntityType]
		if !ok {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				EntityType: write.EntityType,
				EntityID:   write.EntityID,
				Message:    "unknown entity type",
			})
			continue
		}

		// Parse payload
		var payload map[string]interface{}
		if err := json.Unmarshal(write.Payload, &payload); err != nil {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				EntityType: write.EntityType,
				EntityID:   write.EntityID,
				Message:    "invalid JSON payload",
			})
			continue
		}

		// Validate required fields
		for _, field := range entityType.Fields {
			if field.Required {
				if _, ok := payload[field.Name]; !ok {
					result.Valid = false
					result.Errors = append(result.Errors, ValidationError{
						EntityType: write.EntityType,
						EntityID:   write.EntityID,
						Field:      field.Name,
						Message:    "required field missing",
					})
				}
			}
		}
	}

	return result
}

// validateReferences validates cross-entity references
func (m *Manager) validateReferences(ctx context.Context, writes []Write, schema Schema) error {
	if len(schema.EntityTypes) == 0 {
		return nil
	}

	// Build entity map from writes
	entityMap := make(map[string]bool)
	for _, write := range writes {
		key := fmt.Sprintf("%s:%s", write.EntityType, write.EntityID)
		entityMap[key] = true
	}

	// Validate references
	for _, write := range writes {
		var payload map[string]interface{}
		if err := json.Unmarshal(write.Payload, &payload); err != nil {
			continue
		}

		for _, et := range schema.EntityTypes {
			if et.Name == write.EntityType {
				for _, ref := range et.References {
					if refValue, ok := payload[ref.Name]; ok {
						targetID, ok := refValue.(string)
						if !ok {
							return fmt.Errorf("reference %s.%s must be a string", write.EntityType, ref.Name)
						}
						targetKey := fmt.Sprintf("%s:%s", ref.TargetEntity, targetID)
						if !entityMap[targetKey] {
							return fmt.Errorf("broken reference: %s.%s -> %s", write.EntityType, ref.Name, targetKey)
						}
					}
				}
			}
		}
	}

	return nil
}

// getVersionChain retrieves the version ancestry chain
func (m *Manager) getVersionChain(ctx context.Context, versionID string) ([]Version, error) {
	var chain []Version
	currentID := versionID

	for currentID != "" {
		version, err := m.store.GetVersion(ctx, currentID)
		if err != nil {
			return nil, err
		}
		chain = append([]Version{version}, chain...)
		currentID = version.ParentVersion
	}

	return chain, nil
}

// findLostReferences finds references that would be lost in rollback
func (m *Manager) findLostReferences(from, to *Snapshot) []string {
	fromRefs := m.snapshotReferences(from)
	if len(fromRefs) == 0 {
		return nil
	}

	toEntities := make(map[string]bool)
	for _, r := range to.Records {
		key := fmt.Sprintf("%s:%s", r.EntityType, r.EntityID)
		toEntities[key] = true
	}

	var lost []string
	for key := range fromRefs {
		if !toEntities[key] {
			lost = append(lost, key)
		}
	}

	sort.Strings(lost)
	return lost
}

func (m *Manager) snapshotReferences(snapshot *Snapshot) map[string]bool {
	refs := make(map[string]bool)
	for _, record := range snapshot.Records {
		var payload map[string]interface{}
		if err := json.Unmarshal(record.Payload, &payload); err != nil {
			continue
		}
		for key, value := range payload {
			if key == "id" || !isReferenceFieldName(key) {
				continue
			}
			refID, ok := value.(string)
			if !ok || refID == "" {
				continue
			}
			refs[record.EntityType+":"+refID] = true
		}
	}
	return refs
}

func isReferenceFieldName(name string) bool {
	if len(name) >= 3 && name[len(name)-3:] == "_id" {
		return true
	}
	if len(name) >= 4 && name[len(name)-4:] == "_ref" {
		return true
	}
	return false
}

// computeHash computes a hash of data
func computeHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// generateVersionID generates a unique version ID
func generateVersionID() string {
	return fmt.Sprintf("kv_%d_%d", time.Now().UnixNano(), rand.Int63())
}

// generateRecordID generates a unique record ID
func generateRecordID() string {
	return fmt.Sprintf("kr_%d_%d", time.Now().UnixNano(), rand.Int63())
}

// KnowledgeContext provides knowledge access to plugins
type KnowledgeContext struct {
	manager   *Manager
	versionID string
	readOnly  bool
}

// NewKnowledgeContext creates a knowledge context for plugin execution
func (m *Manager) NewKnowledgeContext(versionID string, readOnly bool) *KnowledgeContext {
	return &KnowledgeContext{
		manager:   m,
		versionID: versionID,
		readOnly:  readOnly,
	}
}

// Get retrieves a knowledge record
func (kc *KnowledgeContext) Get(ctx context.Context, entityType, entityID string) ([]byte, error) {
	record, err := kc.manager.store.GetRecord(ctx, kc.versionID, entityType, entityID)
	if err != nil {
		return nil, err
	}
	return record.Payload, nil
}

// GetAll retrieves all records of a specific entity type
func (kc *KnowledgeContext) GetAll(ctx context.Context, entityType string) (map[string][]byte, error) {
	records, err := kc.manager.store.GetRecordsByVersion(ctx, kc.versionID)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]byte)
	for _, r := range records {
		if r.EntityType == entityType {
			result[r.EntityID] = r.Payload
		}
	}
	return result, nil
}

// IsReadOnly returns whether this context is read-only
func (kc *KnowledgeContext) IsReadOnly() bool {
	return kc.readOnly
}

// GetVersionID returns the knowledge version ID
func (kc *KnowledgeContext) GetVersionID() string {
	return kc.versionID
}
