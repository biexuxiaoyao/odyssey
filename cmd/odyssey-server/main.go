package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	hello "github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/auth"
	"github.com/odyssey-ai/odyssey/internal/checkpoint"
	"github.com/odyssey-ai/odyssey/internal/dlq"
	"github.com/odyssey-ai/odyssey/internal/events"
	"github.com/odyssey-ai/odyssey/internal/fsm"
	"github.com/odyssey-ai/odyssey/internal/health"
	"github.com/odyssey-ai/odyssey/internal/idempotency"
	"github.com/odyssey-ai/odyssey/internal/metrics"
	"github.com/odyssey-ai/odyssey/internal/plugins"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
	"github.com/odyssey-ai/odyssey/internal/watcher"
	"github.com/odyssey-ai/odyssey/internal/workflow"
)

type taskLister interface {
	ListTasks(context.Context) ([]runtime.Task, error)
}

type invocationLister interface {
	ListInvocations(context.Context, string) ([]idempotency.Invocation, error)
}

type sideEffectLister interface {
	ListSideEffectsByTask(context.Context, string) ([]idempotency.SideEffect, error)
}

type apiServer struct {
	store        runtime.Store
	tasks        taskLister
	invokes      invocationLister
	rt           *runtime.IntegratedRuntime
	registry     *metrics.MemoryRegistry
	health       *health.MemoryHealthService
	plugins      map[string]plugins.Plugin
	limiter      auth.RateLimiter
	authenticator auth.Authenticator
	devKey       string // development API key, exposed for testing
	noAuth       bool  // when true, authMiddleware is a no-op
	runs         map[string]*runInfo
	runsMu       sync.RWMutex
	startedAt    time.Time
	console      string
	broadcaster  *SSEBroadcaster
	wfEngine     *workflow.Engine
}

type runInfo struct {
	TaskID    string    `json:"taskId"`
	StartedAt time.Time `json:"startedAt"`
	EndedAt   time.Time `json:"endedAt,omitempty"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
}

type createTaskRequest struct {
	PluginID   string                 `json:"pluginId"`
	Input      map[string]string      `json:"input"`
	Run        bool                   `json:"run"`
	WorkflowID string                 `json:"workflowId,omitempty"`
	Context    map[string]interface{} `json:"context,omitempty"`
}

type taskActionRequest struct {
	CheckpointID string `json:"checkpointId"`
	Reason       string `json:"reason"`
	Run          bool   `json:"run"`
}

type taskSummary struct {
	runtime.Task
	EventCount      int        `json:"eventCount"`
	CheckpointCount int        `json:"checkpointCount"`
	DLQCount        int        `json:"dlqCount"`
	LastEventType   string     `json:"lastEventType,omitempty"`
	LastEventAt     *time.Time `json:"lastEventAt,omitempty"`
	Progress        float64    `json:"progress"`
}

type taskDetail struct {
	Task          runtime.Task             `json:"task"`
	Plugin        pluginView               `json:"plugin"`
	Progress      float64                  `json:"progress"`
	Nodes         []nodeView               `json:"nodes"`
	Edges         []edgeView               `json:"edges"`
	Events        []events.Event           `json:"events"`
	Checkpoints   []checkpoint.Checkpoint  `json:"checkpoints"`
	DLQ           []dlq.Item               `json:"dlq"`
	Invocations   []idempotency.Invocation `json:"invocations"`
	SideEffects   []idempotency.SideEffect `json:"sideEffects"`
	Artifacts     []artifact.Artifact       `json:"artifacts"`
	EventCounts   map[string]int           `json:"eventCounts"`
	StageStats    map[string]stageStats    `json:"stageStats"`
	DesignPackage designDispatchPackage    `json:"designPackage"`
	Run           *runInfo                 `json:"run,omitempty"`
	GeneratedAt   time.Time                `json:"generatedAt"`
}

type pluginView struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	Definition  fsm.Definition `json:"definition"`
}

type nodeView struct {
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	Role        string     `json:"role"`
	Avatar      string     `json:"avatar"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	EventCount  int        `json:"eventCount"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	EndedAt     *time.Time `json:"endedAt,omitempty"`
	DurationMS  int64      `json:"durationMs,omitempty"`
}

type edgeView struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Trigger string `json:"trigger"`
	Active  bool   `json:"active"`
}

type stageStats struct {
	Events      int        `json:"events"`
	Invocations int        `json:"invocations"`
	Checkpoints int        `json:"checkpoints"`
	DLQ         int        `json:"dlq"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	EndedAt     *time.Time `json:"endedAt,omitempty"`
}

type designDispatchPackage struct {
	TaskID      string            `json:"taskId"`
	PluginID    string            `json:"pluginId"`
	CurrentNode string            `json:"currentNode"`
	Brief       string            `json:"brief"`
	Nodes       []designNodeBrief `json:"nodes"`
	Tokens      map[string]string `json:"tokens"`
}

type designNodeBrief struct {
	ID     string `json:"id"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

var (
	Version   = "0.3.3-dev"
	BuildTime = "unknown"
	GitCommit = "unknown"
)

func main() {
	var addr string
	var storeDir string
	var pgConn string
	var noAuth bool
	flag.StringVar(&addr, "addr", ":8080", "HTTP listen address")
	flag.StringVar(&storeDir, "store", ".odyssey-data", "path to Odyssey file store directory (used when -pg is empty)")
	flag.StringVar(&pgConn, "pg", "", "PostgreSQL connection URI (e.g. postgres://user:pass@host/db?sslmode=disable)")
	flag.BoolVar(&noAuth, "no-auth", false, "disable API key authentication (use for local-only development)")
	flag.Parse()

	srv, err := newAPIServer(storeDir, pgConn, noAuth)
	if err != nil {
		log.Fatal(err)
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("odyssey-server listening on http://localhost%s", displayAddr(addr))
	log.Fatal(httpServer.ListenAndServe())
}

func newAPIServer(storeDir string, pgConn string, noAuth bool) (*apiServer, error) {
	var fileStore runtime.Store
	var pgStore *store.PostgresStore

	if pgConn != "" {
		var err error
		pgStore, err = store.NewPostgresStore(context.Background(), pgConn)
		if err != nil {
			return nil, fmt.Errorf("postgres store: %w", err)
		}
		fileStore = pgStore
		log.Printf("store: using PostgreSQL")
	} else {
		if storeDir == "" {
			return nil, errors.New("store dir is required when -pg is not set")
		}
		var err error
		fs, err := store.NewFileStore(storeDir)
		if err != nil {
			return nil, err
		}
		fileStore = fs
		log.Printf("store: using file store at %s", storeDir)
	}
	helloPlugin := hello.NewPlugin()
	novelPlugin := novel.NewPlugin()
	rt, err := runtime.NewIntegratedRuntime(fileStore, runtime.DefaultConfig())
	if err != nil {
		return nil, err
	}
	console, err := loadConsoleHTML()
	if err != nil {
		return nil, err
	}

	var devKey string

	if noAuth {
		log.Printf("auth: disabled (-no-auth), all API access is public")
	} else {
		// Initialize authenticator with a development API key.
		keyStore := auth.NewMemoryAPIKeyStore()
		devKey, err = auth.GenerateAPIKey()
		if err != nil {
			return nil, fmt.Errorf("generate dev api key: %w", err)
		}
		devKeyHash := auth.HashAPIKey(devKey)
		if err := keyStore.CreateAPIKey(context.Background(), auth.APIKey{
			ID:          "dev-key",
			Name:        "Development Key",
			KeyHash:     devKeyHash,
			Permissions: []string{"admin"},
			CreatedAt:   time.Now().UTC(),
		}); err != nil {
			return nil, fmt.Errorf("create dev api key: %w", err)
		}
		log.Printf("auth: development API key: %s", devKey)
	}

	return &apiServer{
		devKey: devKey,
		noAuth: noAuth,
		store:       fileStore,
		tasks:       fileStore,
		invokes:     fileStore,
		rt:          rt,
		registry:    rt.GetRegistry(),
		health:      rt.GetHealthService(),
		plugins:     map[string]plugins.Plugin{hello.PluginID: helloPlugin, novel.PluginID: novelPlugin},
		limiter:     auth.NewTokenBucketRateLimiter(100, 100),
		authenticator: auth.NewMemoryAuthenticator(auth.NewMemoryAPIKeyStore()),
		runs:        map[string]*runInfo{},
		startedAt:   time.Now().UTC(),
		console:     console,
		broadcaster: NewSSEBroadcaster(),
		wfEngine:    workflow.NewEngine(workflow.NewMemoryStore(), &taskStatusAdapter{store: fileStore}),
	}, nil
}

func (s *apiServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleConsole)
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("cmd/odyssey-server/static/assets"))))
	mux.Handle("/metrics", metrics.PrometheusHandler(s.registry))
	mux.HandleFunc("/health/live", s.handleLive)
	mux.HandleFunc("/health/startup", s.handleStartup)
	mux.HandleFunc("/health/ready", s.handleReady)
	mux.HandleFunc("/health/detailed", s.handleDetailedHealth)
	mux.HandleFunc("/api/summary", s.handleSummary)
	mux.HandleFunc("/api/plugins", s.handlePlugins)
	mux.HandleFunc("/api/tasks", s.handleTasks)
	mux.HandleFunc("/api/tasks/", s.handleTaskPath)
	mux.HandleFunc("/api/events/stream", s.handleSSE)
	mux.HandleFunc("/api/version", s.handleVersion)
	mux.HandleFunc("/api/workflows", s.handleWorkflows)
	mux.HandleFunc("/api/workflows/", s.handleWorkflowPath)
	mux.HandleFunc("/api/reviews", s.handleReviews)
	mux.HandleFunc("/api/reviews/", s.handleReviewPath)
	mux.HandleFunc("/api/watchers/rules", s.handleWatcherRules)
	mux.HandleFunc("/api/watchers/", s.handleWatcherPath)
	return requestLogger(cors(rateLimit(s.limiter, s.authMiddleware(mux))))
}

func (s *apiServer) handleConsole(w http.ResponseWriter, r *http.Request) {
	// SPA fallback: serve index.html for all non-API, non-asset paths
	console := s.console
	if fresh, err := loadConsoleHTML(); err == nil {
		console = fresh
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, console)
}

func (s *apiServer) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":      Version,
		"buildTime":    BuildTime,
		"gitCommit":    GitCommit,
		"startedAt":    s.startedAt,
		"uptimeSec":    int(time.Since(s.startedAt).Seconds()),
		"plugins":      len(s.plugins),
		"activeRuns":   s.activeRunCount(),
		"authRequired": !s.noAuth,
	})
}

func (s *apiServer) handleLive(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "healthy", "service": "odyssey-server"})
}

func (s *apiServer) handleStartup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "healthy",
		"startedAt": s.startedAt,
		"uptimeSec": int(time.Since(s.startedAt).Seconds()),
	})
}

func (s *apiServer) handleReady(w http.ResponseWriter, r *http.Request) {
	if _, err := s.tasks.ListTasks(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

func (s *apiServer) handleDetailedHealth(w http.ResponseWriter, r *http.Request) {
	report := s.health.Check(r.Context())
	tasks, err := s.tasks.ListTasks(r.Context())
	if err != nil {
		report.Status = health.Unhealthy
		report.Checks = append(report.Checks, health.CheckResult{
			Name:      "task_list",
			Status:    health.Unhealthy,
			Message:   err.Error(),
			Timestamp: time.Now().UTC(),
		})
	}
	writeJSON(w, statusFromHealth(report.Status), map[string]any{
		"status":        report.Status,
		"checks":        report.Checks,
		"tasks":         len(tasks),
		"registered":    len(s.plugins),
		"activeRuns":    s.activeRunCount(),
		"generatedAt":   time.Now().UTC(),
		"serverStarted": s.startedAt,
	})
}

func (s *apiServer) handleSummary(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.tasks.ListTasks(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	summaries := s.summarizeTasks(r.Context(), tasks)
	counts := map[string]int{}
	for _, task := range summaries {
		counts[string(task.Status)]++
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"taskCount":   len(tasks),
		"statusCount": counts,
		"activeRuns":  s.activeRunCount(),
		"plugins":     len(s.plugins),
		"updatedAt":   time.Now().UTC(),
	})
}

func (s *apiServer) handlePlugins(w http.ResponseWriter, r *http.Request) {
	items := make([]pluginView, 0, len(s.plugins))
	for _, plugin := range s.plugins {
		items = append(items, viewPlugin(plugin))
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].ID < items[j].ID
	})
	writeJSON(w, http.StatusOK, map[string]any{"plugins": items})
}

func (s *apiServer) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tasks, err := s.tasks.ListTasks(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tasks": s.summarizeTasks(r.Context(), tasks)})
	case http.MethodPost:
		var req createTaskRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if req.PluginID == "" {
			req.PluginID = hello.PluginID
		}
		plugin := s.plugins[req.PluginID]
		if plugin == nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("plugin %q is not registered", req.PluginID))
			return
		}
		task, err := s.rt.CreateTask(r.Context(), runtime.CreateTaskRequest{
			Plugin:      plugin,
			Input:       defaultInput(req.PluginID, req.Input),
			WorkflowID:  req.WorkflowID,
			Context:     req.Context,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if req.Run {
			s.startTaskRun(task.ID)
		}
		s.broadcaster.Broadcast(SSEEvent{Event: "task.created", Data: map[string]string{"taskId": task.ID, "pluginId": req.PluginID}})
		detail, err := s.loadTaskDetail(r.Context(), task.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, detail)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *apiServer) handleTaskPath(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/tasks/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, errors.New("task id is required"))
		return
	}
	taskID := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		detail, err := s.loadTaskDetail(r.Context(), taskID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
		return
	}
	if len(parts) == 2 && parts[1] == "run" && r.Method == http.MethodPost {
		task, err := s.store.GetTask(r.Context(), taskID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		if err := validateRunnableTask(task); err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		info := s.startTaskRun(taskID)
		writeJSON(w, http.StatusAccepted, info)
		return
	}
	if len(parts) == 2 && parts[1] == "resume" && r.Method == http.MethodPost {
		s.handleResumeTask(w, r, taskID)
		return
	}
	if len(parts) == 2 && parts[1] == "restore" && r.Method == http.MethodPost {
		s.handleRestoreTask(w, r, taskID)
		return
	}
	if len(parts) == 2 && parts[1] == "retry" && r.Method == http.MethodPost {
		s.handleRetryTask(w, r, taskID)
		return
	}
	if len(parts) == 2 && parts[1] == "cancel" && r.Method == http.MethodPost {
		s.handleCancelTask(w, r, taskID)
		return
	}
	if len(parts) == 2 && parts[1] == "recover" && r.Method == http.MethodPost {
		s.handleRecoverTask(w, r, taskID)
		return
	}
	if len(parts) == 3 && parts[1] == "dlq" {
		s.handleDLQItem(w, r, taskID, parts[2])
		return
	}
	if len(parts) == 2 && parts[1] == "invocations" && r.Method == http.MethodGet {
		invocations, err := s.invokes.ListInvocations(r.Context(), taskID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"invocations": nonNilInvocations(invocations)})
		return
	}
	if len(parts) == 2 && parts[1] == "sideeffects" && r.Method == http.MethodGet {
		sideEffects, err := s.rt.ListSideEffectsForTask(r.Context(), taskID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if sideEffects == nil {
			sideEffects = []idempotency.SideEffect{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"sideEffects": sideEffects})
		return
	}
	if len(parts) == 2 && parts[1] == "artifacts" && r.Method == http.MethodGet {
		artifacts, err := s.rt.ListArtifactsForTask(r.Context(), taskID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if artifacts == nil {
			artifacts = []artifact.Artifact{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"artifacts": artifacts})
		return
	}
	if len(parts) == 2 && parts[1] == "artifacts" && r.Method == http.MethodPost {
		var req artifact.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		req.TaskID = taskID
		a, err := s.rt.CreateArtifact(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, a)
		return
	}
	writeError(w, http.StatusNotFound, errors.New("endpoint not found"))
}

func (s *apiServer) handleReviews(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("runtime not initialized"))
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		reviews, err := s.rt.ListPendingReviews(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if reviews == nil {
			reviews = []review.Review{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews})
	default:
		w.Header().Set("Allow", "GET")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *apiServer) handleReviewPath(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("runtime not initialized"))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/reviews/")
	parts := strings.SplitN(path, "/", 2)
	reviewID := parts[0]
	ctx := r.Context()

	if reviewID == "" {
		writeError(w, http.StatusBadRequest, errors.New("review ID required"))
		return
	}

	if len(parts) == 2 && parts[1] == "approve" && r.Method == http.MethodPost {
		var req review.ResolveReviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		rev, err := s.rt.ApproveReview(ctx, reviewID, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, rev)
		return
	}

	if len(parts) == 2 && parts[1] == "reject" && r.Method == http.MethodPost {
		var req review.ResolveReviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		rev, err := s.rt.RejectReview(ctx, reviewID, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, rev)
		return
	}

	if r.Method == http.MethodGet {
		store := s.rt.GetReviewStore()
		if store == nil {
			writeError(w, http.StatusServiceUnavailable, errors.New("review store not initialized"))
			return
		}
		rev, err := store.GetByID(ctx, reviewID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, rev)
		return
	}

	writeError(w, http.StatusNotFound, errors.New("endpoint not found"))
}

func (s *apiServer) handleWatcherRules(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("runtime not initialized"))
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		rules, err := s.rt.ListWatcherRules(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if rules == nil {
			rules = []watcher.Rule{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
	case http.MethodPost:
		var req watcher.CreateRuleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		rule, err := s.rt.CreateWatcherRule(ctx, req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, rule)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *apiServer) handleWatcherPath(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("runtime not initialized"))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/watchers/")
	parts := strings.SplitN(path, "/", 2)
	ctx := r.Context()

	// /api/watchers/rules/{id}
	if len(parts) >= 2 && parts[0] == "rules" {
		ruleID := parts[1]

		if ruleID == "" {
			writeError(w, http.StatusBadRequest, errors.New("rule ID required"))
			return
		}

		if len(parts) == 3 && parts[2] == "dry-run" && r.Method == http.MethodPost {
			var req watcher.DryRunRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			result, err := s.rt.DryRunRule(ctx, ruleID, req)
			if err != nil {
				writeError(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, result)
			return
		}

		if r.Method == http.MethodGet {
			store := s.rt.GetWatcherStore()
			if store == nil {
				writeError(w, http.StatusServiceUnavailable, errors.New("watcher store not initialized"))
				return
			}
			rule, err := store.GetRule(ctx, ruleID)
			if err != nil {
				writeError(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, rule)
			return
		}

		if r.Method == http.MethodPut {
			var req watcher.UpdateRuleRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			rule, err := s.rt.UpdateWatcherRule(ctx, ruleID, req)
			if err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, rule)
			return
		}

		if r.Method == http.MethodDelete {
			if err := s.rt.DeleteWatcherRule(ctx, ruleID); err != nil {
				writeError(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
			return
		}
	}

	// /api/watchers/triggers?rule=<ruleID>
	if parts[0] == "triggers" && r.Method == http.MethodGet {
		ruleID := r.URL.Query().Get("rule")
		limit, offset := parsePagination(r)
		records, total, err := s.rt.ListWatcherTriggersPage(ctx, ruleID, limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if records == nil {
			records = []watcher.TriggerRecord{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"triggers": records,
			"total":    total,
			"limit":    limit,
			"offset":   offset,
		})
		return
	}

	writeError(w, http.StatusNotFound, errors.New("endpoint not found"))
}

func validateRunnableTask(task runtime.Task) error {
	switch task.Status {
	case runtime.TaskStatusPending, runtime.TaskStatusFailed:
		return nil
	case runtime.TaskStatusPaused:
		return fmt.Errorf("task %q is paused and requires resume before execution", task.ID)
	case runtime.TaskStatusCanceled:
		return fmt.Errorf("task %q is canceled", task.ID)
	case runtime.TaskStatusDone:
		return fmt.Errorf("task %q is already done", task.ID)
	case runtime.TaskStatusRunning:
		return fmt.Errorf("task %q is already running", task.ID)
	default:
		return fmt.Errorf("task %q has unsupported status %s", task.ID, task.Status)
	}
}

func (s *apiServer) handleResumeTask(w http.ResponseWriter, r *http.Request, taskID string) {
	var req taskActionRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.rt.ResumeTask(r.Context(), runtime.ResumeTaskRequest{
		TaskID: taskID,
		Reason: defaultReason(req.Reason, "console resume"),
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if req.Run {
		s.startTaskRun(taskID)
	}
	s.broadcaster.Broadcast(SSEEvent{Event: "task.resumed", Data: map[string]string{"taskId": taskID}})
	s.writeTaskDetail(w, r, taskID, http.StatusOK)
}

func (s *apiServer) handleRestoreTask(w http.ResponseWriter, r *http.Request, taskID string) {
	var req taskActionRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.CheckpointID == "" {
		writeError(w, http.StatusBadRequest, errors.New("checkpointId is required"))
		return
	}
	if _, err := s.rt.RestoreTask(r.Context(), runtime.RestoreTaskRequest{
		TaskID:       taskID,
		CheckpointID: req.CheckpointID,
		Reason:       defaultReason(req.Reason, "console restore"),
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.broadcaster.Broadcast(SSEEvent{Event: "task.restored", Data: map[string]string{"taskId": taskID, "checkpointId": req.CheckpointID}})
	s.writeTaskDetail(w, r, taskID, http.StatusOK)
}

func (s *apiServer) handleRetryTask(w http.ResponseWriter, r *http.Request, taskID string) {
	var req taskActionRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.rt.RetryTask(r.Context(), runtime.RetryTaskRequest{
		TaskID: taskID,
		Reason: defaultReason(req.Reason, "console retry"),
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if req.Run {
		s.startTaskRun(taskID)
	}
	s.broadcaster.Broadcast(SSEEvent{Event: "task.retried", Data: map[string]string{"taskId": taskID}})
	s.writeTaskDetail(w, r, taskID, http.StatusOK)
}

func (s *apiServer) handleRecoverTask(w http.ResponseWriter, r *http.Request, taskID string) {
	if s.rt == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("runtime not initialized"))
		return
	}
	recovered, err := s.rt.RecoverTaskFromCheckpoint(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if recovered.Status == runtime.TaskStatusPaused {
		if _, resumeErr := s.rt.ResumeTask(r.Context(), runtime.ResumeTaskRequest{
			TaskID: taskID,
			Reason: "auto-recovery: restore + auto-resume",
		}); resumeErr != nil {
			// Restore succeeded but resume failed — return restored task.
			writeJSON(w, http.StatusOK, recovered)
			return
		}
		s.broadcaster.Broadcast(SSEEvent{Event: "task.recovered", Data: map[string]string{"taskId": taskID}})
		s.writeTaskDetail(w, r, taskID, http.StatusOK)
		return
	}
	writeJSON(w, http.StatusOK, recovered)
}

func (s *apiServer) handleCancelTask(w http.ResponseWriter, r *http.Request, taskID string) {
	var req taskActionRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.rt.CancelTask(r.Context(), runtime.CancelTaskRequest{
		TaskID: taskID,
		Reason: defaultReason(req.Reason, "console cancel"),
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.broadcaster.Broadcast(SSEEvent{Event: "task.canceled", Data: map[string]string{"taskId": taskID}})
	s.writeTaskDetail(w, r, taskID, http.StatusOK)
}

func (s *apiServer) handleDLQItem(w http.ResponseWriter, r *http.Request, taskID string, itemID string) {
	item, err := s.findDLQItem(r.Context(), taskID, itemID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	case http.MethodPost:
		var req taskActionRequest
		if err := decodeOptionalJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if _, err := s.rt.RetryTask(r.Context(), runtime.RetryTaskRequest{
			TaskID: taskID,
			Reason: defaultReason(req.Reason, "console dlq retry "+item.ID),
		}); err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		if req.Run {
			s.startTaskRun(taskID)
		}
		s.writeTaskDetail(w, r, taskID, http.StatusOK)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *apiServer) writeTaskDetail(w http.ResponseWriter, r *http.Request, taskID string, status int) {
	detail, err := s.loadTaskDetail(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, status, detail)
}

func (s *apiServer) findDLQItem(ctx context.Context, taskID string, itemID string) (dlq.Item, error) {
	if itemID == "" {
		return dlq.Item{}, errors.New("DLQ item ID is required")
	}
	items, err := s.store.ListDLQ(ctx, taskID)
	if err != nil {
		return dlq.Item{}, err
	}
	for _, item := range items {
		if item.ID == itemID {
			return item, nil
		}
	}
	return dlq.Item{}, fmt.Errorf("DLQ item %q not found for task %q", itemID, taskID)
}

func (s *apiServer) summarizeTasks(ctx context.Context, tasks []runtime.Task) []taskSummary {
	items := make([]taskSummary, 0, len(tasks))
	for _, task := range tasks {
		eventsList, _ := s.store.ListEvents(ctx, task.ID)
		checkpoints, _ := s.store.ListCheckpoints(ctx, task.ID)
		dlqItems, _ := s.store.ListDLQ(ctx, task.ID)
		item := taskSummary{
			Task:            task,
			EventCount:      len(eventsList),
			CheckpointCount: len(checkpoints),
			DLQCount:        len(dlqItems),
			Progress:        s.taskProgress(task),
		}
		if len(eventsList) > 0 {
			last := eventsList[len(eventsList)-1]
			item.LastEventType = string(last.Type)
			item.LastEventAt = &last.CreatedAt
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	return items
}

func (s *apiServer) loadTaskDetail(ctx context.Context, taskID string) (taskDetail, error) {
	task, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return taskDetail{}, err
	}
	plugin := s.plugins[task.PluginID]
	if plugin == nil {
		return taskDetail{}, fmt.Errorf("plugin %q is not registered", task.PluginID)
	}
	eventsList, err := s.store.ListEvents(ctx, taskID)
	if err != nil {
		return taskDetail{}, err
	}
	checkpoints, err := s.store.ListCheckpoints(ctx, taskID)
	if err != nil {
		return taskDetail{}, err
	}
	dlqItems, err := s.store.ListDLQ(ctx, taskID)
	if err != nil {
		return taskDetail{}, err
	}
	invocations, err := s.invokes.ListInvocations(ctx, taskID)
	if err != nil {
		return taskDetail{}, err
	}
	eventsList = nonNilEvents(eventsList)
	checkpoints = nonNilCheckpoints(checkpoints)
	dlqItems = nonNilDLQ(dlqItems)
	invocations = nonNilInvocations(invocations)
	sideEffects, _ := s.rt.ListSideEffectsForTask(ctx, taskID)
	if sideEffects == nil {
		sideEffects = []idempotency.SideEffect{}
	}
	nodes, edges, stats := s.buildFlow(task, plugin.Definition(), eventsList, checkpoints, dlqItems, invocations)
	run := s.runSnapshot(taskID)
	return taskDetail{
		Task:          task,
		Plugin:        viewPlugin(plugin),
		Progress:      s.taskProgress(task),
		Nodes:         nodes,
		Edges:         edges,
		Events:        eventsList,
		Checkpoints:   checkpoints,
		DLQ:           dlqItems,
		Invocations:   invocations,
		SideEffects:   sideEffects,
		Artifacts:     s.loadArtifacts(ctx, task.ID),
		EventCounts:   countEvents(eventsList),
		StageStats:    stats,
		DesignPackage: buildDesignPackage(task, nodes),
		Run:           run,
		GeneratedAt:   time.Now().UTC(),
	}, nil
}

func nonNilEvents(items []events.Event) []events.Event {
	if items == nil {
		return []events.Event{}
	}
	return items
}

func nonNilCheckpoints(items []checkpoint.Checkpoint) []checkpoint.Checkpoint {
	if items == nil {
		return []checkpoint.Checkpoint{}
	}
	return items
}

func nonNilDLQ(items []dlq.Item) []dlq.Item {
	if items == nil {
		return []dlq.Item{}
	}
	return items
}

func (s *apiServer) loadArtifacts(ctx context.Context, taskID string) []artifact.Artifact {
	if s.rt == nil {
		return nil
	}
	arts, err := s.rt.ListArtifactsForTask(ctx, taskID)
	if err != nil {
		return nil
	}
	if arts == nil {
		return []artifact.Artifact{}
	}
	return arts
}

func nonNilInvocations(items []idempotency.Invocation) []idempotency.Invocation {
	if items == nil {
		return []idempotency.Invocation{}
	}
	return items
}

func (s *apiServer) buildFlow(task runtime.Task, def fsm.Definition, eventsList []events.Event, checkpoints []checkpoint.Checkpoint, dlqItems []dlq.Item, invocations []idempotency.Invocation) ([]nodeView, []edgeView, map[string]stageStats) {
	stats := map[string]stageStats{}
	visited := map[string]bool{def.InitialState: true}
	for _, event := range eventsList {
		state := event.Payload["state"]
		switch event.Type {
		case events.TaskCreated, events.TaskStarted, events.InvocationStarted, events.InvocationDeduped, events.InvocationDone, events.InvocationFailed, events.TaskFailed, events.TaskCompleted:
			if state != "" {
				addStageEvent(stats, state, event.CreatedAt)
				visited[state] = true
			}
		case events.StateTransitioned:
			from, to := event.Payload["from"], event.Payload["to"]
			if from != "" {
				addStageEvent(stats, from, event.CreatedAt)
				visited[from] = true
			}
			if to != "" {
				addStageEvent(stats, to, event.CreatedAt)
				visited[to] = true
			}
		}
	}
	for _, cp := range checkpoints {
		stat := stats[cp.State]
		stat.Checkpoints++
		stats[cp.State] = stat
		visited[cp.State] = true
	}
	for _, item := range dlqItems {
		stat := stats[item.State]
		stat.DLQ++
		stats[item.State] = stat
		visited[item.State] = true
	}
	for _, invocation := range invocations {
		stat := stats[invocation.State]
		stat.Invocations++
		stats[invocation.State] = stat
		visited[invocation.State] = true
	}

	currentIndex := stateIndex(def.States, task.CurrentState)
	nodes := make([]nodeView, 0, len(def.States))
	for i, state := range def.States {
		role, avatar, description := roleForState(state, i, len(def.States), task.PluginID)
		status := "waiting"
		switch {
		case task.CurrentState == state && task.Status == runtime.TaskStatusFailed:
			status = "failed"
		case task.CurrentState == state && task.Status == runtime.TaskStatusCanceled:
			status = "canceled"
		case task.CurrentState == state && task.Status == runtime.TaskStatusDone:
			status = "done"
		case task.CurrentState == state:
			status = "active"
		case visited[state] || currentIndex >= 0 && i < currentIndex:
			status = "done"
		}
		stat := stats[state]
		node := nodeView{
			ID:          state,
			Label:       titleizeState(state),
			Role:        role,
			Avatar:      avatar,
			Description: description,
			Status:      status,
			EventCount:  stat.Events,
			StartedAt:   stat.StartedAt,
			EndedAt:     stat.EndedAt,
		}
		if stat.StartedAt != nil && stat.EndedAt != nil {
			node.DurationMS = stat.EndedAt.Sub(*stat.StartedAt).Milliseconds()
		}
		nodes = append(nodes, node)
	}

	edges := make([]edgeView, 0, len(def.Transitions))
	for _, transition := range def.Transitions {
		edges = append(edges, edgeView{
			From:    transition.From,
			To:      transition.To,
			Trigger: transition.Trigger,
			Active:  transition.From == task.CurrentState,
		})
	}
	return nodes, edges, stats
}

func (s *apiServer) taskProgress(task runtime.Task) float64 {
	plugin := s.plugins[task.PluginID]
	if plugin == nil {
		return 0
	}
	def := plugin.Definition()
	if len(def.States) <= 1 {
		return 1
	}
	idx := stateIndex(def.States, task.CurrentState)
	if idx < 0 {
		return 0
	}
	if task.Status == runtime.TaskStatusDone {
		return 1
	}
	return float64(idx) / float64(len(def.States)-1)
}

func (s *apiServer) startTaskRun(taskID string) *runInfo {
	s.runsMu.Lock()
	if existing := s.runs[taskID]; existing != nil && existing.Status == "running" {
		s.runsMu.Unlock()
		return existing
	}
	info := &runInfo{TaskID: taskID, StartedAt: time.Now().UTC(), Status: "running"}
	s.runs[taskID] = info
	s.runsMu.Unlock()

	go func() {
		_, err := s.rt.IntegratedRunTask(context.Background(), taskID)
		s.runsMu.Lock()
		defer s.runsMu.Unlock()
		info.EndedAt = time.Now().UTC()
		if err != nil {
			info.Status = "failed"
			info.Error = err.Error()
			s.broadcaster.Broadcast(SSEEvent{Event: "task.failed", Data: map[string]string{"taskId": taskID, "error": err.Error()}})
			return
		}
		info.Status = "completed"
		s.broadcaster.Broadcast(SSEEvent{Event: "task.completed", Data: map[string]string{"taskId": taskID}})
	}()
	return info
}

func (s *apiServer) activeRunCount() int {
	s.runsMu.RLock()
	defer s.runsMu.RUnlock()
	count := 0
	for _, run := range s.runs {
		if run.Status == "running" {
			count++
		}
	}
	return count
}

func (s *apiServer) runSnapshot(taskID string) *runInfo {
	s.runsMu.RLock()
	defer s.runsMu.RUnlock()
	run := s.runs[taskID]
	if run == nil {
		return nil
	}
	next := *run
	return &next
}

func viewPlugin(plugin plugins.Plugin) pluginView {
	manifest := plugin.Manifest()
	return pluginView{
		ID:          manifest.ID,
		Name:        manifest.Name,
		Version:     manifest.Version,
		Description: manifest.Description,
		Definition:  plugin.Definition(),
	}
}

func loadConsoleHTML() (string, error) {
	candidates := []string{
		"cmd/odyssey-server/static/index.html",
		"static/index.html",
	}
	for _, candidate := range candidates {
		bytes, err := os.ReadFile(candidate)
		if err == nil {
			return string(bytes), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", errors.New("console HTML not found")
}

func defaultInput(pluginID string, input map[string]string) map[string]string {
	next := map[string]string{}
	for key, value := range input {
		next[key] = value
	}
	if pluginID == novel.PluginID {
		if next["title"] == "" {
			next["title"] = "Automated Novel Workflow"
		}
		if next["author"] == "" {
			next["author"] = "Odyssey Platform Console"
		}
		if next["words"] == "" {
			next["words"] = fmt.Sprintf("%d", novel.TotalWords)
		}
	}
	if pluginID == hello.PluginID && next["message"] == "" {
		next["message"] = "hello odyssey"
	}
	return next
}

func addStageEvent(stats map[string]stageStats, state string, at time.Time) {
	stat := stats[state]
	stat.Events++
	if stat.StartedAt == nil || at.Before(*stat.StartedAt) {
		t := at
		stat.StartedAt = &t
	}
	if stat.EndedAt == nil || at.After(*stat.EndedAt) {
		t := at
		stat.EndedAt = &t
	}
	stats[state] = stat
}

func countEvents(items []events.Event) map[string]int {
	counts := map[string]int{}
	for _, item := range items {
		counts[string(item.Type)]++
	}
	return counts
}

func buildDesignPackage(task runtime.Task, nodes []nodeView) designDispatchPackage {
	briefNodes := make([]designNodeBrief, 0, len(nodes))
	for _, node := range nodes {
		briefNodes = append(briefNodes, designNodeBrief{ID: node.ID, Role: node.Role, Status: node.Status})
	}
	return designDispatchPackage{
		TaskID:      task.ID,
		PluginID:    task.PluginID,
		CurrentNode: task.CurrentState,
		Brief:       "Design an operator-facing view for this Odyssey long-running task. Preserve plugin identity, node roles, current state, recovery signals, and execution rhythm.",
		Nodes:       briefNodes,
		Tokens: map[string]string{
			"mood":      "technical control room with craft warmth",
			"accent":    "signal green and amber on ink surfaces",
			"density":   "scan-friendly, no marketing hero",
			"motion":    "short stepped transitions for state changes",
			"roles":     "each orchestration node gets a human craft persona",
			"transport": "ready to hand to local openDesign or any design agent",
		},
	}
}

func roleForState(state string, index int, total int, pluginID string) (string, string, string) {
	if pluginID == novel.PluginID {
		if state == "outline" {
			return "World Architect", "architect", "规划故事结构、章节大纲和约束条件。State: 设定全局故事框架。"
		}
		if state == "completed" {
			return "Release Editor", "editor", "检查最终文稿，确认输出可交付并关闭任务。State: 任务终态。"
		}
		if strings.HasPrefix(state, "batch_") {
			roles := []struct {
				role   string
				avatar string
				desc   string
			}{
				{"Scene Coder", "coder", "将大纲意图编写为具体的章节内容。State: 内容生成中。"},
				{"Continuity Debugger", "debugger", "检查前文一致性，确保情节、角色、设定不前后矛盾。State: 一致性校验。"},
				{"Style Compiler", "compiler", "保持文风、语调和输出格式的连贯统一。State: 风格编译。"},
				{"Plot Ops", "operator", "推动批次经过检查点，确保执行节奏和交接顺畅。State: 流程推进。"},
			}
			item := roles[index%len(roles)]
			return item.role, item.avatar, item.desc
		}
	}
	if index == 0 {
		return "Intake Engineer", "operator", "接收任务输入并校验初始状态是否合法。State: 任务入口。"
	}
	if index == total-1 {
		return "Completion Editor", "editor", "确认任务已到达终态，输出物已就绪。State: 任务完成。"
	}
	return "Runtime Coder", "coder", "执行编排步骤中的一次状态转换，包含租约和事件追踪。State: 通用执行步骤。"
}

func titleizeState(state string) string {
	if strings.HasPrefix(state, "batch_") {
		return "Batch " + strings.TrimPrefix(state, "batch_")
	}
	parts := strings.FieldsFunc(state, func(r rune) bool { return r == '_' || r == '-' })
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func stateIndex(states []string, state string) int {
	for i, candidate := range states {
		if candidate == state {
			return i
		}
	}
	return -1
}

func statusFromHealth(status health.HealthStatus) int {
	if status == health.Unhealthy {
		return http.StatusServiceUnavailable
	}
	return http.StatusOK
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

// authMiddleware authenticates requests using Bearer tokens.
// Paths starting with /health/ and / are exempt.
func (s *apiServer) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// When -no-auth is set, skip authentication entirely.
		if s.noAuth {
			next.ServeHTTP(w, r)
			return
		}
		// Public paths: health checks, console, version.
		if r.URL.Path == "/" || r.URL.Path == "/api/version" || r.URL.Path == "/health/live" || r.URL.Path == "/health/ready" || r.URL.Path == "/health/startup" || r.URL.Path == "/health/detailed" || strings.HasPrefix(r.URL.Path, "/api/events/stream") {
			next.ServeHTTP(w, r)
			return
		}
		key := strings.TrimSpace(r.Header.Get("Authorization"))
		if key == "" {
			key = strings.TrimSpace(r.Header.Get("X-API-Key"))
		}
		if key == "" {
			writeError(w, http.StatusUnauthorized, errors.New("missing authorization"))
			return
		}
		// Strip "Bearer " prefix.
		key = strings.TrimPrefix(key, "Bearer ")
		key = strings.TrimSpace(key)

		result := s.authenticator.Authenticate(r.Context(), key)
		if !result.Authenticated {
			if result.RateLimited {
				w.Header().Set("Retry-After", "60")
				writeError(w, http.StatusTooManyRequests, errors.New("rate limit exceeded"))
				return
			}
			writeError(w, http.StatusUnauthorized, errors.New("invalid api key"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func rateLimit(limiter auth.RateLimiter, next http.Handler) http.Handler {
	if limiter == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if !limiter.Allow(rateLimitIdentity(r)) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, errors.New("rate limit exceeded"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func rateLimitIdentity(r *http.Request) string {
	if key := strings.TrimSpace(r.Header.Get("X-API-Key")); key != "" {
		return "api-key:" + auth.HashAPIKey(key)
	}
	if token := strings.TrimSpace(r.Header.Get("Authorization")); token != "" {
		return "auth:" + auth.HashAPIKey(token)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return "ip:" + host
	}
	if r.RemoteAddr != "" {
		return "ip:" + r.RemoteAddr
	}
	return "anonymous"
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		log.Printf("write json: %v", err)
	}
}

func decodeOptionalJSON(r *http.Request, target any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func defaultReason(reason string, fallback string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fallback
	}
	return reason
}

func parsePagination(r *http.Request) (int, int) {
	limit := 50
	offset := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{
		"error":      err.Error(),
		"statusCode": status,
		"timestamp":  time.Now().UTC(),
	})
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	if strings.HasPrefix(addr, "0.0.0.0:") {
		return strings.TrimPrefix(addr, "0.0.0.0")
	}
	if strings.HasPrefix(addr, "127.0.0.1:") {
		return strings.TrimPrefix(addr, "127.0.0.1")
	}
	if envPort := os.Getenv("PORT"); envPort != "" && addr == ":"+envPort {
		return addr
	}
	return " (" + addr + ")"
}

type SSEBroadcaster struct {
	mu      sync.RWMutex
	clients map[chan SSEEvent]struct{}
}

type SSEEvent struct {
	Event string
	Data  any
}

func NewSSEBroadcaster() *SSEBroadcaster {
	return &SSEBroadcaster{
		clients: make(map[chan SSEEvent]struct{}),
	}
}

func (b *SSEBroadcaster) Subscribe() chan SSEEvent {
	ch := make(chan SSEEvent, 32)
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *SSEBroadcaster) Unsubscribe(ch chan SSEEvent) {
	b.mu.Lock()
	delete(b.clients, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *SSEBroadcaster) Broadcast(event SSEEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.clients {
		select {
		case ch <- event:
		default:
		}
	}
}

func (b *SSEBroadcaster) ClientCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.clients)
}

func (s *apiServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming not supported"))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := s.broadcaster.Subscribe()
	defer s.broadcaster.Unsubscribe(ch)

	fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"ok\"}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case event, ok := <-ch:
			if !ok {
				return
			}
			data, err := json.Marshal(event.Data)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Event, data)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, "event: heartbeat\ndata: {\"ts\":%d}\n\n", time.Now().Unix())
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

type taskStatusAdapter struct {
	store runtime.Store
}

func (a *taskStatusAdapter) GetTaskStatus(ctx context.Context, taskID string) (runtime.TaskStatus, error) {
	task, err := a.store.GetTask(ctx, taskID)
	if err != nil {
		return "", err
	}
	return task.Status, nil
}

func (a *taskStatusAdapter) GetTaskInfo(ctx context.Context, taskID string) (workflow.TaskInfo, error) {
	task, err := a.store.GetTask(ctx, taskID)
	if err != nil {
		return workflow.TaskInfo{}, err
	}
	info := workflow.TaskInfo{
		Status:    task.Status,
		UpdatedAt: task.UpdatedAt,
	}
	if task.Context != nil {
		if v, ok := task.Context["artifact_hash"]; ok {
			if s, ok := v.(string); ok {
				info.ArtifactHash = s
			}
		}
		if v, ok := task.Context["knowledge_version_id"]; ok {
			if s, ok := v.(string); ok {
				info.KnowledgeVersionID = s
			}
		}
	}
	return info, nil
}

func (s *apiServer) handleWorkflows(w http.ResponseWriter, r *http.Request) {
	if s.wfEngine == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("workflow engine not initialized"))
		return
	}
	ctx := r.Context()
	switch r.Method {
	case http.MethodGet:
		workflows, err := s.wfEngine.ListWorkflows(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if workflows == nil {
			workflows = []workflow.Workflow{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"workflows": workflows})
	case http.MethodPost:
		var req workflow.CreateWorkflowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		wf, err := s.wfEngine.CreateWorkflow(ctx, req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, wf)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (s *apiServer) handleWorkflowPath(w http.ResponseWriter, r *http.Request) {
	if s.wfEngine == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("workflow engine not initialized"))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/workflows/")
	parts := strings.SplitN(path, "/", 2)
	workflowID := parts[0]
	ctx := r.Context()

	if workflowID == "" {
		writeError(w, http.StatusBadRequest, errors.New("workflow ID required"))
		return
	}

	if len(parts) == 2 && parts[1] == "graph" && r.Method == http.MethodGet {
		graph, err := s.wfEngine.GetGraph(ctx, workflowID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, graph)
		return
	}

	if len(parts) == 2 && parts[1] == "progress" && r.Method == http.MethodGet {
		progress, err := s.wfEngine.ComputeProgress(ctx, workflowID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, progress)
		return
	}

	if len(parts) == 2 && parts[1] == "edges" && r.Method == http.MethodPost {
		var req workflow.AddEdgeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		edge, err := s.wfEngine.AddEdge(ctx, workflowID, req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, edge)
		return
	}

	if len(parts) == 2 && parts[1] == "artifacts" && r.Method == http.MethodGet {
		artifacts, err := s.rt.ListArtifactsForWorkflow(ctx, workflowID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if artifacts == nil {
			artifacts = []artifact.Artifact{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"artifacts": artifacts})
		return
	}

	if r.Method == http.MethodGet {
		wf, err := s.wfEngine.GetWorkflow(ctx, workflowID)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, wf)
		return
	}

	if r.Method == http.MethodDelete {
		if err := s.wfEngine.DeleteWorkflow(ctx, workflowID); err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
		return
	}

	writeError(w, http.StatusNotFound, errors.New("endpoint not found"))
}
