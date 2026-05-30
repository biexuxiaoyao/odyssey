package runtime

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/watcher"
)

const watcherEventBufferSize = 256

type watcherEvent struct {
	eventType events.Type
	taskID    string
	payload   map[string]string
}

func (r *IntegratedRuntime) initWatchers() {
	if !r.config.EnableWatcher {
		return
	}
	if r.watcherStore == nil {
		r.watcherStore = watcher.NewMemoryStore()
	}
	r.watcherEngine = watcher.NewEngine(r.watcherStore, &watcherActionHandler{rt: r})

	// Start the async event worker
	r.watcherEventCh = make(chan watcherEvent, watcherEventBufferSize)
	r.watcherDoneCh = make(chan struct{})
	go r.watcherWorker()

	// Wrap the store to intercept all AppendEvent calls and feed them to the watcher engine.
	r.Runtime.store = &watcherStoreWrapper{Store: r.Runtime.store, rt: r}
	r.Runtime.events = r.Runtime.store
}

// watcherWorker processes watcher events asynchronously to prevent deep call stacks
// from synchronous event chains (e.g. watcher creates task → task emits events → more watchers).
func (r *IntegratedRuntime) watcherWorker() {
	defer close(r.watcherDoneCh)
	for event := range r.watcherEventCh {
		r.processWatcherEventSync(context.Background(), event.eventType, event.taskID, event.payload)
	}
}

// ShutdownWatcher gracefully stops the watcher worker. Call before process exit.
func (r *IntegratedRuntime) ShutdownWatcher() {
	if r.watcherEventCh != nil {
		close(r.watcherEventCh)
		<-r.watcherDoneCh
	}
}

// watcherStoreWrapper intercepts AppendEvent to feed events to the watcher engine.
type watcherStoreWrapper struct {
	Store
	rt *IntegratedRuntime
}

func (w *watcherStoreWrapper) AppendEvent(ctx context.Context, evt events.Event) error {
	if err := w.Store.AppendEvent(ctx, evt); err != nil {
		return err
	}
	// Never feed watcher.triggered events back into the engine — they are
	// the output of watcher processing, not input to it.
	if evt.Type == events.WatcherTriggered {
		return nil
	}
	// Non-blocking dispatch: if the channel is full, drop the event.
	// This prevents watcher backpressure from blocking normal task operations.
	select {
	case w.rt.watcherEventCh <- watcherEvent{eventType: evt.Type, taskID: evt.TaskID, payload: evt.Payload}:
	default:
		log.Printf("watcher: event channel full, dropping event %q for task %q", evt.Type, evt.TaskID)
	}
	return nil
}

func (r *IntegratedRuntime) GetWatcherStore() watcher.Store {
	return r.watcherStore
}

func (r *IntegratedRuntime) GetWatcherEngine() *watcher.Engine {
	return r.watcherEngine
}

// CreateWatcherRule creates a new watcher rule.
func (r *IntegratedRuntime) CreateWatcherRule(ctx context.Context, req watcher.CreateRuleRequest) (watcher.Rule, error) {
	if r.watcherStore == nil {
		return watcher.Rule{}, fmt.Errorf("watcher store not initialized")
	}

	if err := watcher.ValidateCreateRuleRequest(req); err != nil {
		return watcher.Rule{}, fmt.Errorf("invalid rule: %w", err)
	}

	now := time.Now().UTC()
	rule := watcher.Rule{
		ID:          r.watcherStore.NewID("rule"),
		Name:        req.Name,
		Description: req.Description,
		EventTypes:  req.EventTypes,
		Conditions:  req.Conditions,
		Actions:     req.Actions,
		Status:      watcher.RuleEnabled,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if rule.EventTypes == nil {
		rule.EventTypes = []string{}
	}
	if rule.Conditions == nil {
		rule.Conditions = []watcher.RuleCondition{}
	}
	if rule.Actions == nil {
		rule.Actions = []watcher.RuleAction{}
	}

	if err := r.watcherStore.CreateRule(ctx, rule); err != nil {
		return watcher.Rule{}, err
	}

	return rule, nil
}

// UpdateWatcherRule updates an existing watcher rule.
func (r *IntegratedRuntime) UpdateWatcherRule(ctx context.Context, ruleID string, req watcher.UpdateRuleRequest) (watcher.Rule, error) {
	if r.watcherStore == nil {
		return watcher.Rule{}, fmt.Errorf("watcher store not initialized")
	}

	rule, err := r.watcherStore.GetRule(ctx, ruleID)
	if err != nil {
		return watcher.Rule{}, err
	}

	if req.Name != nil {
		rule.Name = *req.Name
	}
	if req.Description != nil {
		rule.Description = *req.Description
	}
	if req.EventTypes != nil {
		rule.EventTypes = *req.EventTypes
	}
	if req.Conditions != nil {
		rule.Conditions = *req.Conditions
	}
	if req.Actions != nil {
		rule.Actions = *req.Actions
	}
	if req.Status != nil {
		rule.Status = *req.Status
	}
	rule.UpdatedAt = time.Now().UTC()

	if err := r.watcherStore.UpdateRule(ctx, rule); err != nil {
		return watcher.Rule{}, err
	}

	return rule, nil
}

// DeleteWatcherRule deletes a watcher rule.
func (r *IntegratedRuntime) DeleteWatcherRule(ctx context.Context, ruleID string) error {
	if r.watcherStore == nil {
		return fmt.Errorf("watcher store not initialized")
	}
	return r.watcherStore.DeleteRule(ctx, ruleID)
}

// ListWatcherRules returns all watcher rules.
func (r *IntegratedRuntime) ListWatcherRules(ctx context.Context) ([]watcher.Rule, error) {
	if r.watcherStore == nil {
		return nil, nil
	}
	return r.watcherStore.ListRules(ctx)
}

// DryRunRule evaluates a rule against a simulated event.
func (r *IntegratedRuntime) DryRunRule(ctx context.Context, ruleID string, req watcher.DryRunRequest) (watcher.DryRunResult, error) {
	if r.watcherEngine == nil {
		return watcher.DryRunResult{}, fmt.Errorf("watcher engine not initialized")
	}
	return r.watcherEngine.DryRun(ctx, ruleID, req)
}

// ProcessWatcherEvent enqueues an event for asynchronous watcher processing.
// Events are dispatched to a worker goroutine to avoid deep call stacks from
// cascading watcher actions (e.g. watcher creates a task whose events trigger more watchers).
func (r *IntegratedRuntime) ProcessWatcherEvent(ctx context.Context, eventType events.Type, taskID string, payload map[string]string) {
	if r.watcherEventCh == nil {
		return
	}
	if eventType == events.WatcherTriggered {
		return
	}

	select {
	case r.watcherEventCh <- watcherEvent{eventType: eventType, taskID: taskID, payload: payload}:
	default:
		log.Printf("watcher: event channel full, dropping event %q for task %q", eventType, taskID)
	}
}

// processWatcherEventSync executes watcher rule evaluation synchronously.
// Only called from the watcherWorker goroutine.
func (r *IntegratedRuntime) processWatcherEventSync(ctx context.Context, eventType events.Type, taskID string, payload map[string]string) {
	if r.watcherEngine == nil {
		return
	}

	records, err := r.watcherEngine.ProcessEvent(ctx, string(eventType), taskID, payload)
	if err != nil {
		log.Printf("watcher: event processing error: %v", err)
		return
	}

	for _, rec := range records {
		r.emitWatcherEvent(rec)
	}
}

// ListWatcherTriggers returns trigger records, optionally filtered by rule.
func (r *IntegratedRuntime) ListWatcherTriggers(ctx context.Context, ruleID string) ([]watcher.TriggerRecord, error) {
	if r.watcherStore == nil {
		return nil, nil
	}
	if ruleID != "" {
		return r.watcherStore.ListTriggersByRule(ctx, ruleID)
	}
	return r.watcherStore.ListTriggers(ctx)
}

// ListWatcherTriggersPage returns paginated trigger records.
func (r *IntegratedRuntime) ListWatcherTriggersPage(ctx context.Context, ruleID string, limit, offset int) ([]watcher.TriggerRecord, int, error) {
	if r.watcherStore == nil {
		return nil, 0, nil
	}
	return r.watcherStore.ListTriggersPage(ctx, ruleID, limit, offset)
}

func (r *IntegratedRuntime) emitWatcherEvent(rec watcher.TriggerRecord) {
	payload := map[string]string{
		"ruleId":   rec.RuleID,
		"ruleName": rec.RuleName,
		"taskId":   rec.TaskID,
		"status":   string(rec.Status),
	}
	if rec.EventType != "" {
		payload["eventType"] = rec.EventType
	}
	if rec.Error != "" {
		payload["error"] = rec.Error
	}

	r.GetStore().AppendEvent(context.Background(), r.newEvent(context.Background(), rec.TaskID, events.WatcherTriggered, payload))
}

// watcherActionHandler implements watcher.ActionHandler against the IntegratedRuntime.
type watcherActionHandler struct {
	rt *IntegratedRuntime
}

func (h *watcherActionHandler) CreateTask(ctx context.Context, config map[string]string) (string, error) {
	pluginID := config["pluginId"]
	if pluginID == "" {
		pluginID = "hello-world"
	}

	p := plugins.Lookup(pluginID)
	if p == nil {
		return "", fmt.Errorf("plugin %q not found", pluginID)
	}

	task, err := h.rt.CreateTask(ctx, CreateTaskRequest{
		Plugin: p,
		Input:  config,
	})
	if err != nil {
		return "", err
	}
	return task.ID, nil
}

func (h *watcherActionHandler) RunTask(ctx context.Context, taskID string) error {
	_, err := h.rt.IntegratedRunTask(ctx, taskID)
	return err
}

func (h *watcherActionHandler) RequestReview(ctx context.Context, config map[string]string) (string, error) {
	taskID := config["taskId"]
	if taskID == "" {
		return "", fmt.Errorf("taskId is required for request_review action")
	}
	requestedBy := config["requestedBy"]
	if requestedBy == "" {
		requestedBy = "watcher"
	}
	reason := config["reason"]
	if reason == "" {
		reason = "Automated review request by watcher"
	}

	rev, err := h.rt.RequestReview(ctx, reviewRequestFromConfig(taskID, requestedBy, reason, config))
	if err != nil {
		return "", err
	}
	return rev.ID, nil
}

func (h *watcherActionHandler) EmitNotification(ctx context.Context, config map[string]string) error {
	msg := config["message"]
	if msg == "" {
		msg = "Watcher notification"
	}
	log.Printf("watcher notification: %s (context: %v)", msg, config)
	return nil
}

func reviewRequestFromConfig(taskID, requestedBy, reason string, config map[string]string) review.RequestReviewRequest {
	req := review.RequestReviewRequest{
		TaskID:      taskID,
		RequestedBy: requestedBy,
		Reason:      reason,
		Target:      config["target"],
		Metadata:    make(map[string]string),
	}
	for k, v := range config {
		req.Metadata[k] = v
	}
	return req
}
