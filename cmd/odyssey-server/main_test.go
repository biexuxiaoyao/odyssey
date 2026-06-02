package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/odyssey-ai/odyssey/internal/auth"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/workflow"
)

// authRequest creates a test HTTP request with the server dev API key.
// body can be a string, io.Reader, or nil.
func authRequest(srv *apiServer, method, path string, body any) *http.Request {
	var reader io.Reader
	switch v := body.(type) {
	case string:
		reader = strings.NewReader(v)
	case io.Reader:
		reader = v
	default:
		reader = nil
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+srv.devKey)
	return req
}

func TestAPIServerServesConsoleAndTaskDetail(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()

	console := httptest.NewRecorder()
	handler.ServeHTTP(console, httptest.NewRequest(http.MethodGet, "/", nil))
	if console.Code != http.StatusOK {
		t.Fatalf("console status = %d", console.Code)
	}
	if !strings.Contains(console.Body.String(), "Odyssey") {
		t.Fatalf("console did not render expected title")
	}

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authRequest(srv, http.MethodPost, "/api/tasks", `{
		"pluginId":"example.novel-writer",
		"input":{"title":"Console Test"},
		"run":false
	}`))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	if !strings.Contains(create.Body.String(), `"nodes"`) {
		t.Fatalf("task detail missing nodes: %s", create.Body.String())
	}
	if !strings.Contains(create.Body.String(), "World Architect") {
		t.Fatalf("task detail missing role personas: %s", create.Body.String())
	}

	tasks := httptest.NewRecorder()
	handler.ServeHTTP(tasks, authRequest(srv, http.MethodGet, "/api/tasks", ""))
	if tasks.Code != http.StatusOK {
		t.Fatalf("tasks status = %d", tasks.Code)
	}
	if !strings.Contains(tasks.Body.String(), "Console Test") {
		t.Fatalf("task list missing created task: %s", tasks.Body.String())
	}
}

func TestAPIServerHealthAndMetrics(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health/detailed", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d body=%s", health.Code, health.Body.String())
	}
	if !strings.Contains(health.Body.String(), `"status"`) {
		t.Fatalf("health response missing status")
	}

	metrics := httptest.NewRecorder()
	handler.ServeHTTP(metrics, authRequest(srv, http.MethodGet, "/metrics", ""))
	if metrics.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", metrics.Code)
	}
	if !strings.Contains(metrics.Body.String(), "odyssey_active_tasks") {
		t.Fatalf("metrics response missing active tasks metric: %s", metrics.Body.String())
	}
}

func TestAPIServerRateLimit(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	srv.limiter = auth.NewTokenBucketRateLimiter(100, 1)
	handler := srv.routes()

	first := httptest.NewRecorder()
	req := authRequest(srv, http.MethodGet, "/api/summary", "")
	req.Header.Set("X-API-Key", "test-key")
	handler.ServeHTTP(first, req)
	if first.Code != http.StatusOK {
		t.Fatalf("first request status = %d body=%s", first.Code, first.Body.String())
	}

	second := httptest.NewRecorder()
	req = authRequest(srv, http.MethodGet, "/api/summary", "")
	req.Header.Set("X-API-Key", "test-key")
	handler.ServeHTTP(second, req)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second request status = %d body=%s", second.Code, second.Body.String())
	}
	if !strings.Contains(second.Body.String(), "rate limit exceeded") {
		t.Fatalf("rate limit response missing error: %s", second.Body.String())
	}

	separateIdentity := httptest.NewRecorder()
	req = authRequest(srv, http.MethodGet, "/api/summary", "")
	req.Header.Set("X-API-Key", "other-key")
	handler.ServeHTTP(separateIdentity, req)
	if separateIdentity.Code != http.StatusOK {
		t.Fatalf("separate identity status = %d body=%s", separateIdentity.Code, separateIdentity.Body.String())
	}
}

func TestAPIServerOperatorActions(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authRequest(srv, http.MethodPost, "/api/tasks", `{
		"pluginId":"example.hello-world",
		"input":{"message":"Operator test"},
		"run":true
	}`))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var detail taskDetail
	if err := json.Unmarshal(create.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Task.ID == "" {
		t.Fatal("expected created task ID")
	}
	detail = waitForTaskStatus(t, srv, detail.Task.ID, "done")
	var restoreCheckpoint string
	for _, cp := range detail.Checkpoints {
		if cp.State == "running" {
			restoreCheckpoint = cp.ID
			break
		}
	}
	if restoreCheckpoint == "" {
		t.Fatalf("expected running checkpoint: %#v", detail.Checkpoints)
	}

	restore := httptest.NewRecorder()
	handler.ServeHTTP(restore, authRequest(srv, http.MethodPost, "/api/tasks/"+detail.Task.ID+"/restore", `{
		"checkpointId":"`+restoreCheckpoint+`",
		"reason":"operator test restore"
	}`))
	if restore.Code != http.StatusOK {
		t.Fatalf("restore status = %d body=%s", restore.Code, restore.Body.String())
	}
	if !strings.Contains(restore.Body.String(), `"Status": "paused"`) {
		t.Fatalf("restore response missing paused status: %s", restore.Body.String())
	}

	resume := httptest.NewRecorder()
	handler.ServeHTTP(resume, authRequest(srv, http.MethodPost, "/api/tasks/"+detail.Task.ID+"/resume", `{
		"reason":"operator test resume"
	}`))
	if resume.Code != http.StatusOK {
		t.Fatalf("resume status = %d body=%s", resume.Code, resume.Body.String())
	}
	if !strings.Contains(resume.Body.String(), `"Status": "pending"`) {
		t.Fatalf("resume response missing pending status: %s", resume.Body.String())
	}
}

func TestAPIServerDLQRetryAction(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authRequest(srv, http.MethodPost, "/api/tasks", `{
		"pluginId":"example.hello-world",
		"input":{"fail_at":"running"},
		"run":true
	}`))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var detail taskDetail
	if err := json.Unmarshal(create.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	detail = waitForTaskStatus(t, srv, detail.Task.ID, "failed")
	if detail.Task.Status != "failed" {
		t.Fatalf("expected failed task, got %s body=%s", detail.Task.Status, create.Body.String())
	}
	if len(detail.DLQ) != 1 {
		t.Fatalf("expected one DLQ item, got %#v", detail.DLQ)
	}

	itemURL := "/api/tasks/" + detail.Task.ID + "/dlq/" + detail.DLQ[0].ID
	item := httptest.NewRecorder()
	handler.ServeHTTP(item, authRequest(srv, http.MethodGet, itemURL, ""))
	if item.Code != http.StatusOK {
		t.Fatalf("dlq detail status = %d body=%s", item.Code, item.Body.String())
	}
	if !strings.Contains(item.Body.String(), detail.DLQ[0].Error) {
		t.Fatalf("dlq detail missing error: %s", item.Body.String())
	}

	retry := httptest.NewRecorder()
	handler.ServeHTTP(retry, authRequest(srv, http.MethodPost, itemURL, `{
		"reason":"operator test dlq retry"
	}`))
	if retry.Code != http.StatusOK {
		t.Fatalf("dlq retry status = %d body=%s", retry.Code, retry.Body.String())
	}
	if !strings.Contains(retry.Body.String(), `"Status": "pending"`) {
		t.Fatalf("dlq retry response missing pending status: %s", retry.Body.String())
	}
	if !strings.Contains(retry.Body.String(), "task.retried") {
		t.Fatalf("dlq retry response missing retry event: %s", retry.Body.String())
	}
}

func TestAPIServerCancelAction(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authRequest(srv, http.MethodPost, "/api/tasks", `{
		"pluginId":"example.hello-world",
		"input":{"message":"Cancel test"},
		"run":false
	}`))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var detail taskDetail
	if err := json.Unmarshal(create.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}

	cancel := httptest.NewRecorder()
	handler.ServeHTTP(cancel, authRequest(srv, http.MethodPost, "/api/tasks/"+detail.Task.ID+"/cancel", `{
		"reason":"operator test cancel"
	}`))
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel status = %d body=%s", cancel.Code, cancel.Body.String())
	}
	if !strings.Contains(cancel.Body.String(), `"Status": "canceled"`) {
		t.Fatalf("cancel response missing canceled status: %s", cancel.Body.String())
	}
	if !strings.Contains(cancel.Body.String(), "task.canceled") {
		t.Fatalf("cancel response missing cancel event: %s", cancel.Body.String())
	}

	run := httptest.NewRecorder()
	handler.ServeHTTP(run, authRequest(srv, http.MethodPost, "/api/tasks/"+detail.Task.ID+"/run", ""))
	if run.Code != http.StatusConflict {
		t.Fatalf("run request status = %d body=%s", run.Code, run.Body.String())
	}
	if !strings.Contains(run.Body.String(), "canceled") {
		t.Fatalf("run rejection should mention canceled task: %s", run.Body.String())
	}
	canceled := waitForTaskStatus(t, srv, detail.Task.ID, "canceled")
	if canceled.Task.Status != "canceled" {
		t.Fatalf("expected task to remain canceled, got %s", canceled.Task.Status)
	}
}

func waitForTaskStatus(t *testing.T, srv *apiServer, taskID string, status string) taskDetail {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var detail taskDetail
	for {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/tasks/"+taskID, nil)
		req.Header.Set("Authorization", "Bearer "+srv.devKey)
		srv.routes().ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK {
			t.Fatalf("detail status = %d body=%s", recorder.Code, recorder.Body.String())
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if string(detail.Task.Status) == status {
			return detail
		}
		if time.Now().After(deadline) {
			t.Fatalf("task %s did not reach status %s, last status %s", taskID, status, detail.Task.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}


// ── Round 6 Convergence: Integration Layer Scope Wiring ──

func TestAPIServerTaskStatusAdapterPopulatesScopeFromContext(t *testing.T) {
	srv, err := newAPIServer(t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	handler := srv.routes()
	ctx := context.Background()

	// Create a task with durable context containing artifact_hash.
	create := httptest.NewRecorder()
	handler.ServeHTTP(create, authRequest(srv, http.MethodPost, "/api/tasks", `{
		"pluginId":"example.hello-world",
		"input":{"message":"scope test"},
		"run":false
	}`))
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", create.Code, create.Body.String())
	}
	var detail taskDetail
	if err := json.Unmarshal(create.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}

	// Inject artifact_hash into the task's durable context (simulating plugin execution).
	task := detail.Task
	task.Context = map[string]interface{}{
		"artifact_hash":      "sha256:abc123",
		"knowledge_version_id": "kv-42",
	}
	if err := srv.store.UpdateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	// Verify: taskStatusAdapter.GetTaskInfo returns the scope.
	adapter := &taskStatusAdapter{store: srv.store}
	info, err := adapter.GetTaskInfo(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if info.ArtifactHash != "sha256:abc123" {
		t.Fatalf("expected ArtifactHash=sha256:abc123, got %q", info.ArtifactHash)
	}
	if info.KnowledgeVersionID != "kv-42" {
		t.Fatalf("expected KnowledgeVersionID=kv-42, got %q", info.KnowledgeVersionID)
	}

	// Verify: RequestReview auto-populates scope from task context.
	rev, err := srv.rt.RequestReview(ctx, review.RequestReviewRequest{
		TaskID:      task.ID,
		RequestedBy: "tester",
		Reason:      "scope verification",
	})
	if err != nil {
		t.Fatal(err)
	}
	if rev.Scope.ArtifactHash != "sha256:abc123" {
		t.Fatalf("expected review scope ArtifactHash=sha256:abc123, got %q", rev.Scope.ArtifactHash)
	}
	if rev.Scope.KnowledgeVersionID != "kv-42" {
		t.Fatalf("expected review scope KnowledgeVersionID=kv-42, got %q", rev.Scope.KnowledgeVersionID)
	}

	// Approve the review with explicit scope.
	now := time.Now().UTC()
	rev.Status = review.StatusApproved
	rev.ResolvedAt = &now
	rev.ResolvedBy = "reviewer"
	rev.Scope = review.ReviewScope{
		ArtifactHash:      "sha256:abc123",
		KnowledgeVersionID: "kv-42",
	}
	if err := srv.rt.GetReviewStore().Update(ctx, rev); err != nil {
		t.Fatal(err)
	}

	// Verify: workflow engine reads scope via review reader.
	// Read latest review status directly from the review store.
	// In production this goes through cliReviewReader (cmd/odysseyctl).
	revStore := srv.rt.GetReviewStore()
	revs, err := revStore.ListByTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) == 0 {
		t.Fatal("expected at least one review")
	}
	latestRev := revs[len(revs)-1]
	status := string(latestRev.Status)
	rs := latestRev.ResolvedAt
	artHash := latestRev.Scope.ArtifactHash
	kvID := latestRev.Scope.KnowledgeVersionID
	if err != nil {
		t.Fatal(err)
	}
	if status != "approved" {
		t.Fatalf("expected approved, got %s", status)
	}
	if rs == nil {
		t.Fatal("expected non-nil resolvedAt")
	}
	if artHash != "sha256:abc123" {
		t.Fatalf("expected review artHash=sha256:abc123, got %q", artHash)
	}
	if kvID != "kv-42" {
		t.Fatalf("expected review kvID=kv-42, got %q", kvID)
	}

	// Verify: IsBlockedByReview with matching scope accepts the approval.
	taskUpdatedAt := task.UpdatedAt
	if taskUpdatedAt.IsZero() {
		taskUpdatedAt = time.Now().UTC()
	}
	blocked := workflow.IsBlockedByReview("approved", rs, taskUpdatedAt,
		"sha256:abc123", "kv-42",   // current task scope
		"sha256:abc123", "kv-42")   // review scope (match!)
	if blocked {
		t.Fatal("expected NOT blocked: artifact hash matches, knowledge version matches")
	}

	// Verify: IsBlockedByReview with mismatched scope blocks when task is newer.
	reviewTime := time.Now().UTC().Add(-5 * time.Minute)
	taskTime := time.Now().UTC() // task updated after review
	blocked = workflow.IsBlockedByReview("approved", &reviewTime, taskTime,
		"sha256:def456", "kv-99",   // task scope changed
		"sha256:abc123", "kv-42")   // old review scope
	if !blocked {
		t.Fatal("expected blocked: artifact hash and knowledge version differ")
	}
}
