package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/scheduler"
)

// PostgresStore implements runtime.Store backed by PostgreSQL.
// All tables live under the "odyssey" schema for clean project isolation.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore creates a new PostgresStore and verifies the connection.
//
// connString is a PostgreSQL connection URI, e.g.:
//
//	postgres://world_engine:password@127.0.0.1:5432/world_engine?sslmode=disable
func NewPostgresStore(ctx context.Context, connString string) (*PostgresStore, error) {
	if connString == "" {
		return nil, errors.New("postgres connection string is required")
	}

	config, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("parse postgres config: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &PostgresStore{pool: pool}, nil
}

// Close releases the connection pool.
func (s *PostgresStore) Close() {
	s.pool.Close()
}

// ResetTestData truncates all runtime store tables, useful for test isolation.
func (s *PostgresStore) ResetTestData(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `TRUNCATE TABLE
		odyssey.leases, odyssey.dlq, odyssey.checkpoints, odyssey.events,
		odyssey.tasks, odyssey.invocations
		RESTART IDENTITY CASCADE`)
	return err
}

// ---------------------------------------------------------------------------
// TaskStore
// ---------------------------------------------------------------------------

func (s *PostgresStore) CreateTask(ctx context.Context, task runtime.Task) error {
	const q = `INSERT INTO odyssey.tasks
		(id, plugin_id, plugin_version, status, current_state, current_attempt,
		 input, workflow_id, context, current_checkpoint_id,
		 retry_max, retry_delay_ms, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`

	_, err := s.pool.Exec(ctx, q,
		task.ID, task.PluginID, task.PluginVersion,
		string(task.Status), task.CurrentState, task.CurrentAttempt,
		mapToJSONB(task.Input), task.WorkflowID, anyMapToJSONB(task.Context),
		task.CurrentCheckpointID,
		task.RetryPolicy.MaxRetries, task.RetryPolicy.RetryDelay.Milliseconds(),
		task.CreatedAt, task.UpdatedAt,
	)
	if isPGUniqueViolation(err) {
		return fmt.Errorf("task %q already exists", task.ID)
	}
	return err
}

func (s *PostgresStore) GetTask(ctx context.Context, taskID string) (runtime.Task, error) {
	const q = `SELECT
		id, plugin_id, plugin_version, status, current_state, current_attempt,
		input, workflow_id, context, current_checkpoint_id,
		retry_max, retry_delay_ms, created_at, updated_at
		FROM odyssey.tasks WHERE id = $1`

	row := s.pool.QueryRow(ctx, q, taskID)
	return scanTask(row)
}

func (s *PostgresStore) ListTasks(ctx context.Context) ([]runtime.Task, error) {
	const q = `SELECT
		id, plugin_id, plugin_version, status, current_state, current_attempt,
		input, workflow_id, context, current_checkpoint_id,
		retry_max, retry_delay_ms, created_at, updated_at
		FROM odyssey.tasks ORDER BY created_at`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []runtime.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (s *PostgresStore) UpdateTask(ctx context.Context, task runtime.Task) error {
	const q = `UPDATE odyssey.tasks SET
		plugin_id=$2, plugin_version=$3, status=$4, current_state=$5,
		current_attempt=$6, input=$7, workflow_id=$8, context=$9,
		current_checkpoint_id=$10, retry_max=$11, retry_delay_ms=$12,
		updated_at=$13
		WHERE id=$1`

	tag, err := s.pool.Exec(ctx, q,
		task.ID, task.PluginID, task.PluginVersion,
		string(task.Status), task.CurrentState, task.CurrentAttempt,
		mapToJSONB(task.Input), task.WorkflowID, anyMapToJSONB(task.Context),
		task.CurrentCheckpointID,
		task.RetryPolicy.MaxRetries, task.RetryPolicy.RetryDelay.Milliseconds(),
		task.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("task %q not found", task.ID)
	}
	return nil
}

func (s *PostgresStore) UpdateTaskWithLease(ctx context.Context, task runtime.Task, leaseToken string) error {
	// Match FileStore semantics: validate lease token exists and matches.
	// Do NOT check expiry — FileStore only validates token equality.
	const q = `UPDATE odyssey.tasks SET
			plugin_id=$3, plugin_version=$4, status=$5, current_state=$6,
			current_attempt=$7, input=$8, workflow_id=$9, context=$10,
			current_checkpoint_id=$11, retry_max=$12, retry_delay_ms=$13,
			updated_at=$14
		FROM odyssey.leases
		WHERE odyssey.tasks.id = $1
		  AND odyssey.leases.task_id = odyssey.tasks.id
		  AND odyssey.leases.lease_token = $2`

	tag, err := s.pool.Exec(ctx, q,
		task.ID, leaseToken,
		task.PluginID, task.PluginVersion,
		string(task.Status), task.CurrentState, task.CurrentAttempt,
		mapToJSONB(task.Input), task.WorkflowID, anyMapToJSONB(task.Context),
		task.CurrentCheckpointID,
		task.RetryPolicy.MaxRetries, task.RetryPolicy.RetryDelay.Milliseconds(),
		task.UpdatedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM odyssey.tasks WHERE id=$1)", task.ID).Scan(&exists)
		if !exists {
			return fmt.Errorf("task %q not found", task.ID)
		}
		return fmt.Errorf("stale lease token for task %q or lease expired", task.ID)
	}
	return nil
}

// ---------------------------------------------------------------------------
// EventStore
// ---------------------------------------------------------------------------

func (s *PostgresStore) AppendEvent(ctx context.Context, event events.Event) error {
	// Auto-generate event ID using sequence (matching FileStore "evt_N" format).
	if event.ID == "" {
		var seq int64
		err := s.pool.QueryRow(ctx, "SELECT nextval('odyssey.event_id_seq')").Scan(&seq)
		if err != nil {
			return fmt.Errorf("generate event id: %w", err)
		}
		event.ID = fmt.Sprintf("evt_%d", seq)
	}

	const q = `INSERT INTO odyssey.events
		(id, task_id, type, payload, causation_id, correlation_id,
		 event_version, trace_id, actor_type, actor_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`

	_, err := s.pool.Exec(ctx, q,
		event.ID, event.TaskID, string(event.Type),
		mapToJSONB(event.Payload), event.CausationID, event.CorrelationID,
		event.EventVersion, event.TraceID, event.ActorType, event.ActorID,
		event.CreatedAt,
	)
	return err
}

func (s *PostgresStore) ListEvents(ctx context.Context, taskID string) ([]events.Event, error) {
	const q = `SELECT
		id, task_id, type, payload, causation_id, correlation_id,
		event_version, trace_id, actor_type, actor_id, created_at
		FROM odyssey.events WHERE task_id = $1 ORDER BY created_at, id`

	rows, err := s.pool.Query(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []events.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

// ---------------------------------------------------------------------------
// CheckpointStore
// ---------------------------------------------------------------------------

func (s *PostgresStore) CreateCheckpoint(ctx context.Context, cp checkpoint.Checkpoint) error {
	const q = `INSERT INTO odyssey.checkpoints
		(id, task_id, type, state, last_event_id, last_sequence_no,
		 fsm_version, plugin_id, plugin_version, knowledge_version,
		 context_snapshot, plugin_context, invocation_refs,
		 checksum, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`

	_, err := s.pool.Exec(ctx, q,
		cp.ID, cp.TaskID, string(cp.Type), cp.State,
		cp.LastEventID, cp.LastSequenceNo,
		cp.FSMVersion, cp.PluginID, cp.PluginVersion, cp.KnowledgeVersion,
		anyMapToJSONB(cp.ContextSnapshot), anyMapToJSONB(cp.PluginContext),
		cp.InvocationRefs,
		cp.Checksum, cp.CreatedBy, cp.CreatedAt,
	)
	return err
}

func (s *PostgresStore) GetCheckpoint(ctx context.Context, taskID string, checkpointID string) (checkpoint.Checkpoint, error) {
	const q = `SELECT
		id, task_id, type, state, last_event_id, last_sequence_no,
		fsm_version, plugin_id, plugin_version, knowledge_version,
		context_snapshot, plugin_context, invocation_refs,
		checksum, created_by, created_at
		FROM odyssey.checkpoints
		WHERE task_id = $1 AND id = $2`

	row := s.pool.QueryRow(ctx, q, taskID, checkpointID)
	return scanCheckpoint(row)
}

func (s *PostgresStore) ListCheckpoints(ctx context.Context, taskID string) ([]checkpoint.Checkpoint, error) {
	const q = `SELECT
		id, task_id, type, state, last_event_id, last_sequence_no,
		fsm_version, plugin_id, plugin_version, knowledge_version,
		context_snapshot, plugin_context, invocation_refs,
		checksum, created_by, created_at
		FROM odyssey.checkpoints
		WHERE task_id = $1 ORDER BY created_at`

	rows, err := s.pool.Query(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []checkpoint.Checkpoint
	for rows.Next() {
		cp, err := scanCheckpoint(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, cp)
	}
	return result, rows.Err()
}

func (s *PostgresStore) EnqueueDLQ(ctx context.Context, item dlq.Item) error {
	const q = `INSERT INTO odyssey.dlq
		(id, task_id, state, error, retry_count, owner,
		 checkpoint_id, suggested_actions, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`

	actionsJSON, _ := json.Marshal(item.SuggestedActions)
	_, err := s.pool.Exec(ctx, q,
		item.ID, item.TaskID, item.State, item.Error,
		item.RetryCount, item.Owner, item.CheckpointID,
		actionsJSON,
		item.CreatedAt,
	)
	return err
}

func (s *PostgresStore) ListDLQ(ctx context.Context, taskID string) ([]dlq.Item, error) {
	const q = `SELECT
		id, task_id, state, error, retry_count, owner,
		checkpoint_id, suggested_actions, created_at
		FROM odyssey.dlq WHERE task_id = $1 ORDER BY created_at`

	rows, err := s.pool.Query(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []dlq.Item
	for rows.Next() {
		item, err := scanDLQItem(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// ---------------------------------------------------------------------------
// InvocationStore
// ---------------------------------------------------------------------------

func (s *PostgresStore) GetInvocation(ctx context.Context, key string) (idempotency.Invocation, bool, error) {
	const q = `SELECT
		key_hash, task_id, state, operation, input_hash, output_hash,
		status, error, created_at, completed_at
		FROM odyssey.invocations WHERE key_hash = $1`

	row := s.pool.QueryRow(ctx, q, key)
	inv, err := scanInvocation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return idempotency.Invocation{}, false, nil
	}
	if err != nil {
		return idempotency.Invocation{}, false, err
	}
	return inv, true, nil
}

func (s *PostgresStore) SaveInvocation(ctx context.Context, invocation idempotency.Invocation) error {
	const q = `INSERT INTO odyssey.invocations
		(key_hash, task_id, state, operation, input_hash, output_hash,
		 status, error, created_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (key_hash) DO UPDATE SET
			status = EXCLUDED.status,
			error  = EXCLUDED.error,
			output_hash = EXCLUDED.output_hash,
			completed_at = EXCLUDED.completed_at`

	var completedAt *time.Time
	if !invocation.CompletedAt.IsZero() {
		completedAt = &invocation.CompletedAt
	}
	_, err := s.pool.Exec(ctx, q,
		invocation.Key, invocation.TaskID, invocation.State,
		invocation.Operation, invocation.InputHash, invocation.OutputHash,
		string(invocation.Status), invocation.Error,
		invocation.CreatedAt, completedAt,
	)
	return err
}

func (s *PostgresStore) ListInvocations(ctx context.Context, taskID string) ([]idempotency.Invocation, error) {
	const q = `SELECT
		key_hash, task_id, state, operation, input_hash, output_hash,
		status, error, created_at, completed_at
		FROM odyssey.invocations WHERE task_id = $1 ORDER BY created_at`

	rows, err := s.pool.Query(ctx, q, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []idempotency.Invocation
	for rows.Next() {
		inv, err := scanInvocation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, inv)
	}
	return result, rows.Err()
}

// ---------------------------------------------------------------------------
// LeaseStore
// ---------------------------------------------------------------------------

func (s *PostgresStore) AcquireLease(ctx context.Context, lease scheduler.Lease, now time.Time) error {
	// Atomically insert or take over expired lease.
	const acquireQ = `INSERT INTO odyssey.leases
		(task_id, lease_token, worker_id, acquired_at, heartbeat_at, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6)`

	_, err := s.pool.Exec(ctx, acquireQ,
		lease.TaskID, lease.LeaseToken, lease.WorkerID,
		lease.AcquiredAt, lease.HeartbeatAt, lease.ExpiresAt,
	)
	if err == nil {
		return nil // fresh insert succeeded
	}

	// If unique violation, try takeover if existing lease is expired.
	if isPGUniqueViolation(err) {
		const takeoverQ = `UPDATE odyssey.leases SET
				lease_token  = $2,
				worker_id    = $3,
				acquired_at  = $4,
				heartbeat_at = $5,
				expires_at   = $6
			WHERE task_id = $1 AND expires_at <= $7`

		tag, tErr := s.pool.Exec(ctx, takeoverQ,
			lease.TaskID, lease.LeaseToken, lease.WorkerID,
			lease.AcquiredAt, lease.HeartbeatAt, lease.ExpiresAt,
			now,
		)
		if tErr != nil {
			return tErr
		}
		if tag.RowsAffected() == 0 {
			var workerID string
			err2 := s.pool.QueryRow(ctx,
				"SELECT worker_id FROM odyssey.leases WHERE task_id=$1", lease.TaskID,
			).Scan(&workerID)
			if err2 != nil {
				return fmt.Errorf("task %q already leased (could not fetch owner)", lease.TaskID)
			}
			return fmt.Errorf("task %q already leased by %s", lease.TaskID, workerID)
		}
		return nil
	}
	return err
}

func (s *PostgresStore) RenewLease(ctx context.Context, taskID string, leaseToken string, now time.Time, ttl time.Duration) (scheduler.Lease, error) {
	expiresAt := now.Add(ttl)

	const q = `UPDATE odyssey.leases SET
			heartbeat_at = $3, expires_at = $4
		WHERE task_id = $1 AND lease_token = $2 AND expires_at > $5
		RETURNING task_id, lease_token, worker_id, acquired_at, heartbeat_at, expires_at`

	row := s.pool.QueryRow(ctx, q, taskID, leaseToken, now, expiresAt, now)
	lease, err := scanLease(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduler.Lease{}, fmt.Errorf("lease for task %q expired or token mismatch", taskID)
	}
	return lease, err
}

func (s *PostgresStore) ReleaseLease(ctx context.Context, taskID string, leaseToken string) error {
	const q = `DELETE FROM odyssey.leases WHERE task_id = $1 AND lease_token = $2`

	tag, err := s.pool.Exec(ctx, q, taskID, leaseToken)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		s.pool.QueryRow(ctx,
			"SELECT EXISTS(SELECT 1 FROM odyssey.leases WHERE task_id=$1)", taskID,
		).Scan(&exists)
		if exists {
			return fmt.Errorf("stale lease token for task %q", taskID)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Scan helpers
// ---------------------------------------------------------------------------

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(row rowScanner) (runtime.Task, error) {
	var (
		id, pluginID, pluginVer, status, state string
		attempt                                int
		inputJSON, ctxJSON                     []byte
		workflowID, cpID                       string
		retryMax                               int
		retryDelayMs                           int64
		createdAt, updatedAt                   time.Time
	)
	err := row.Scan(
		&id, &pluginID, &pluginVer, &status, &state, &attempt,
		&inputJSON, &workflowID, &ctxJSON, &cpID,
		&retryMax, &retryDelayMs, &createdAt, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return runtime.Task{}, fmt.Errorf("task %q not found", id)
	}
	if err != nil {
		return runtime.Task{}, err
	}
	return runtime.Task{
		ID:                  id,
		PluginID:            pluginID,
		PluginVersion:       pluginVer,
		Status:              runtime.TaskStatus(status),
		CurrentState:        state,
		CurrentAttempt:      attempt,
		Input:               jsonBToMapString(inputJSON),
		WorkflowID:          workflowID,
		Context:             jsonBToAnyMap(ctxJSON),
		CurrentCheckpointID: cpID,
		RetryPolicy: runtime.RetryPolicy{
			MaxRetries: retryMax,
			RetryDelay: time.Duration(retryDelayMs) * time.Millisecond,
		},
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}, nil
}

func scanEvent(row rowScanner) (events.Event, error) {
	var (
		id, taskID, evtType        string
		payloadJSON                []byte
		causationID, correlationID string
		eventVersion               int
		traceID, actorType, actorID string
		createdAt                  time.Time
	)
	err := row.Scan(
		&id, &taskID, &evtType, &payloadJSON,
		&causationID, &correlationID, &eventVersion,
		&traceID, &actorType, &actorID, &createdAt,
	)
	if err != nil {
		return events.Event{}, err
	}
	return events.Event{
		ID:            id,
		TaskID:        taskID,
		Type:          events.Type(evtType),
		Payload:       jsonBToMapString(payloadJSON),
		CausationID:   causationID,
		CorrelationID: correlationID,
		EventVersion:  eventVersion,
		TraceID:       traceID,
		ActorType:     actorType,
		ActorID:       actorID,
		CreatedAt:     createdAt,
	}, nil
}

func scanCheckpoint(row rowScanner) (checkpoint.Checkpoint, error) {
	var (
		id, taskID, cpType, state string
		lastEventID               string
		lastSeqNo                 int
		fsmVer, plID, plVer, kvVer string
		ctxSnapJSON, plCtxJSON    []byte
		invRefs                   []string
		checksum, createdBy       string
		createdAt                 time.Time
	)
	err := row.Scan(
		&id, &taskID, &cpType, &state,
		&lastEventID, &lastSeqNo,
		&fsmVer, &plID, &plVer, &kvVer,
		&ctxSnapJSON, &plCtxJSON, &invRefs,
		&checksum, &createdBy, &createdAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return checkpoint.Checkpoint{}, fmt.Errorf("checkpoint %q not found for task %q", id, taskID)
	}
	if err != nil {
		return checkpoint.Checkpoint{}, err
	}
	return checkpoint.Checkpoint{
		ID:               id,
		TaskID:           taskID,
		Type:             checkpoint.Type(cpType),
		State:            state,
		LastEventID:      lastEventID,
		LastSequenceNo:   lastSeqNo,
		FSMVersion:       fsmVer,
		PluginID:         plID,
		PluginVersion:    plVer,
		KnowledgeVersion: kvVer,
		ContextSnapshot:  jsonBToAnyMap(ctxSnapJSON),
		PluginContext:    jsonBToAnyMap(plCtxJSON),
		InvocationRefs:   invRefs,
		Checksum:         checksum,
		CreatedBy:        createdBy,
		CreatedAt:        createdAt,
	}, nil
}

func scanDLQItem(row rowScanner) (dlq.Item, error) {
	var (
		id, taskID, state, errStr string
		retryCount                int
		owner, cpID               string
		actionsJSON               []byte
		createdAt                 time.Time
	)
	err := row.Scan(
		&id, &taskID, &state, &errStr,
		&retryCount, &owner, &cpID,
		&actionsJSON, &createdAt,
	)
	if err != nil {
		return dlq.Item{}, err
	}
	return dlq.Item{
		ID:               id,
		TaskID:           taskID,
		State:            state,
		Error:            errStr,
		RetryCount:       retryCount,
		Owner:            owner,
		CheckpointID:     cpID,
		SuggestedActions: jsonBToSuggestedActions(actionsJSON),
		CreatedAt:        createdAt,
	}, nil
}

func scanInvocation(row rowScanner) (idempotency.Invocation, error) {
	var (
		key, taskID, state, op string
		inputHash, outputHash  string
		status                 string
		errStr                 string
		createdAt              time.Time
		completedAt            *time.Time
	)
	err := row.Scan(
		&key, &taskID, &state, &op,
		&inputHash, &outputHash,
		&status, &errStr,
		&createdAt, &completedAt,
	)
	if err != nil {
		return idempotency.Invocation{}, err
	}
	inv := idempotency.Invocation{
		Key:        key,
		TaskID:     taskID,
		State:      state,
		Operation:  op,
		InputHash:  inputHash,
		OutputHash: outputHash,
		Status:     idempotency.InvocationStatus(status),
		Error:      errStr,
		CreatedAt:  createdAt,
	}
	if completedAt != nil {
		inv.CompletedAt = *completedAt
	}
	return inv, nil
}

func scanLease(row rowScanner) (scheduler.Lease, error) {
	var (
		taskID, leaseToken, workerID  string
		acquiredAt, heartbeatAt, expiresAt time.Time
	)
	err := row.Scan(&taskID, &leaseToken, &workerID, &acquiredAt, &heartbeatAt, &expiresAt)
	if err != nil {
		return scheduler.Lease{}, err
	}
	return scheduler.Lease{
		TaskID:      taskID,
		LeaseToken:  leaseToken,
		WorkerID:    workerID,
		AcquiredAt:  acquiredAt,
		HeartbeatAt: heartbeatAt,
		ExpiresAt:   expiresAt,
	}, nil
}

// ---------------------------------------------------------------------------
// JSONB helpers
// ---------------------------------------------------------------------------

func mapToJSONB(m map[string]string) []byte {
	if m == nil {
		return []byte("{}")
	}
	b, _ := json.Marshal(m)
	return b
}

func anyMapToJSONB(m map[string]interface{}) []byte {
	if m == nil {
		return nil
	}
	b, _ := json.Marshal(m)
	return b
}

func jsonBToMapString(data []byte) map[string]string {
	if data == nil || string(data) == "{}" || string(data) == "" {
		return map[string]string{}
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return map[string]string{}
	}
	return m
}

func jsonBToAnyMap(data []byte) map[string]interface{} {
	if data == nil || string(data) == "" {
		return nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil
	}
	return m
}

func jsonBToSuggestedActions(data []byte) []dlq.SuggestedAction {
	if data == nil || string(data) == "[]" || string(data) == "" {
		return nil
	}
	var actions []dlq.SuggestedAction
	if err := json.Unmarshal(data, &actions); err != nil {
		return nil
	}
	return actions
}

// ---------------------------------------------------------------------------
// Error helpers
// ---------------------------------------------------------------------------

func isPGUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Compile-time interface check.
var _ runtime.Store = (*PostgresStore)(nil)
