package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"text/tabwriter"
	"time"

	hello "github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	novel "github.com/odyssey-ai/odyssey/examples/plugins/novel"
	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/pack"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
	"github.com/odyssey-ai/odyssey/internal/watcher"
	"github.com/odyssey-ai/odyssey/internal/workflow"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	registerBuiltinPlugins()

	flags := flag.NewFlagSet("odysseyctl", flag.ContinueOnError)
	storeDir := flags.String("store", ".odyssey-data", "path to Odyssey file store directory")
	format := flags.String("format", "table", "output format: table or json")
	if err := flags.Parse(args); err != nil {
		return err
	}
	remaining := flags.Args()
	if len(remaining) == 0 {
		return usage(flags)
	}

	fileStore, err := store.NewFileStore(*storeDir)
	if err != nil {
		return err
	}
	command := remaining[0]
	switch command {
	case "tasks":
		tasks, err := fileStore.ListTasks(ctx)
		if err != nil {
			return err
		}
		if *format == "json" {
			return writeJSON(tasks)
		}
		writer := newTable()
		fmt.Fprintln(writer, "TASK ID\tSTATUS\tSTATE\tPLUGIN\tUPDATED")
		for _, task := range tasks {
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s@%s\t%s\n", task.ID, task.Status, task.CurrentState, task.PluginID, task.PluginVersion, task.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"))
		}
		return writer.Flush()
	case "show":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		task, err := fileStore.GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		return writeJSON(task)
	case "events":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		items, err := fileStore.ListEvents(ctx, taskID)
		if err != nil {
			return err
		}
		return writeJSON(items)
	case "checkpoints":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		items, err := fileStore.ListCheckpoints(ctx, taskID)
		if err != nil {
			return err
		}
		return writeJSON(items)
	case "dlq":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		items, err := fileStore.ListDLQ(ctx, taskID)
		if err != nil {
			return err
		}
		return writeJSON(items)
	case "invocations":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		items, err := fileStore.ListInvocations(ctx, taskID)
		if err != nil {
			return err
		}
		return writeJSON(items)
	case "artifacts":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		return handleArtifactsCommand(ctx, taskID, *storeDir)
	case "reviews":
		return handleReviewsCommand(ctx, *storeDir)
	case "pack":
		return handlePackCommand(remaining[1:], *format)
	case "restore":
		taskID, checkpointID, err := requireTaskIDAndCheckpointID(remaining)
		if err != nil {
			return err
		}
		rt := runtime.New(fileStore)
		task, err := rt.RestoreTask(ctx, runtime.RestoreTaskRequest{
			TaskID:       taskID,
			CheckpointID: checkpointID,
			Reason:       "odysseyctl restore",
		})
		if err != nil {
			return err
		}
		return writeJSON(task)
	case "resume":
		taskID, err := requireTaskID(remaining)
		if err != nil {
			return err
		}
		rt := runtime.New(fileStore)
		task, err := rt.ResumeTask(ctx, runtime.ResumeTaskRequest{
			TaskID: taskID,
			Reason: "odysseyctl resume",
		})
		if err != nil {
			return err
		}
		return writeJSON(task)
	case "workflow":
		return handleWorkflowCommand(ctx, remaining[1:], *storeDir, fileStore)
	case "watcher":
		return handleWatcherCommand(ctx, remaining[1:], *storeDir, fileStore)
	default:
		return usage(flags)
	}
}

func registerBuiltinPlugins() {
	hello.NewPlugin()
	novelPlugin := novel.NewPlugin()
	_ = pack.Register(pack.NewPluginPack(novelPlugin, pack.PackManifest{
		ID:             novelPlugin.Manifest().ID,
		Name:           novelPlugin.Manifest().Name,
		Version:        novelPlugin.Manifest().Version,
		Description:    novelPlugin.Manifest().Description,
		Domain:         "novel",
		EntryPoints:    []string{"outline"},
		MinHostVersion: "0.4.2",
	}))
}

func handlePackCommand(args []string, format string) error {
	if len(args) == 0 {
		return fmt.Errorf("pack subcommand is required: list or validate")
	}
	switch args[0] {
	case "list":
		packs := pack.List()
		sort.Slice(packs, func(i, j int) bool {
			return packs[i].Manifest().ID < packs[j].Manifest().ID
		})
		manifests := make([]pack.PackManifest, 0, len(packs))
		for _, p := range packs {
			manifests = append(manifests, p.Manifest())
		}
		if format == "json" {
			return writeJSON(manifests)
		}
		writer := newTable()
		fmt.Fprintln(writer, "PACK ID\tVERSION\tDOMAIN\tPLUGIN\tENTRY POINTS")
		for _, p := range packs {
			manifest := p.Manifest()
			pluginID := "-"
			if plugin := p.Plugin(); plugin != nil {
				pluginID = plugin.Manifest().ID
			}
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n", manifest.ID, manifest.Version, manifest.Domain, pluginID, joinStrings(manifest.EntryPoints))
		}
		return writer.Flush()
	case "validate":
		if len(args) < 2 {
			return fmt.Errorf("pack validate requires at least one pack.json file or directory")
		}
		results := make([]packValidationResult, 0, len(args)-1)
		hasError := false
		for _, path := range args[1:] {
			manifest, err := pack.ReadManifestPath(path)
			result := packValidationResult{Path: path}
			if err != nil {
				result.Valid = false
				result.Error = err.Error()
				hasError = true
			} else {
				result.Valid = true
				result.Manifest = manifest
			}
			results = append(results, result)
		}
		if format == "json" {
			if err := writeJSON(results); err != nil {
				return err
			}
		} else {
			writer := newTable()
			fmt.Fprintln(writer, "PATH\tVALID\tPACK ID\tVERSION\tERROR")
			for _, result := range results {
				manifestPath := result.Path
				if info, err := os.Stat(result.Path); err == nil && info.IsDir() {
					manifestPath = filepath.Join(result.Path, "pack.json")
				}
				fmt.Fprintf(writer, "%s\t%t\t%s\t%s\t%s\n", manifestPath, result.Valid, result.Manifest.ID, result.Manifest.Version, result.Error)
			}
			if err := writer.Flush(); err != nil {
				return err
			}
		}
		if hasError {
			return fmt.Errorf("one or more pack manifests are invalid")
		}
		return nil
	default:
		return fmt.Errorf("unknown pack subcommand %q", args[0])
	}
}

type packValidationResult struct {
	Path     string            `json:"path"`
	Valid    bool              `json:"valid"`
	Manifest pack.PackManifest `json:"manifest,omitempty"`
	Error    string            `json:"error,omitempty"`
}

func joinStrings(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	result := values[0]
	for _, value := range values[1:] {
		result += "," + value
	}
	return result
}

func requireTaskID(args []string) (string, error) {
	if len(args) < 2 || args[1] == "" {
		return "", fmt.Errorf("task ID is required")
	}
	return args[1], nil
}

func requireTaskIDAndCheckpointID(args []string) (string, string, error) {
	if len(args) < 3 || args[1] == "" || args[2] == "" {
		return "", "", fmt.Errorf("task ID and checkpoint ID are required")
	}
	return args[1], args[2], nil
}

func writeJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func newTable() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
}

func usage(flags *flag.FlagSet) error {
	fmt.Fprintln(flags.Output(), "usage: odysseyctl [--store DIR] [--format table|json] <command> [task_id]")
	fmt.Fprintln(flags.Output(), "")
	fmt.Fprintln(flags.Output(), "commands:")
	fmt.Fprintln(flags.Output(), "  tasks")
	fmt.Fprintln(flags.Output(), "  show <task_id>")
	fmt.Fprintln(flags.Output(), "  events <task_id>")
	fmt.Fprintln(flags.Output(), "  checkpoints <task_id>")
	fmt.Fprintln(flags.Output(), "  dlq <task_id>")
	fmt.Fprintln(flags.Output(), "  invocations <task_id>")
	fmt.Fprintln(flags.Output(), "  artifacts <task_id>")
	fmt.Fprintln(flags.Output(), "  reviews")
	fmt.Fprintln(flags.Output(), "  pack list")
	fmt.Fprintln(flags.Output(), "  pack validate <pack.json|dir> [...]")
	fmt.Fprintln(flags.Output(), "  restore <task_id> <checkpoint_id>")
	fmt.Fprintln(flags.Output(), "  resume <task_id>")
	fmt.Fprintln(flags.Output(), "  workflow list")
	fmt.Fprintln(flags.Output(), "  workflow show <workflow_id>")
	fmt.Fprintln(flags.Output(), "  workflow graph <workflow_id>")
	fmt.Fprintln(flags.Output(), "  workflow progress <workflow_id>")
	fmt.Fprintln(flags.Output(), "  watcher rules list")
	fmt.Fprintln(flags.Output(), "  watcher rules show <rule_id>")
	fmt.Fprintln(flags.Output(), "  watcher rules create <file>")
	fmt.Fprintln(flags.Output(), "  watcher triggers [<rule_id>] [<limit>] [<offset>]")
	fmt.Fprintln(flags.Output(), "  watcher dry-run <rule_id> <event_type>")
	return flag.ErrHelp
}

type cliTaskReader struct {
	store runtime.Store
}

func (r *cliTaskReader) GetTaskStatus(ctx context.Context, taskID string) (runtime.TaskStatus, error) {
	task, err := r.store.GetTask(ctx, taskID)
	if err != nil {
		return "", err
	}
	return task.Status, nil
}

func (r *cliTaskReader) GetTaskInfo(ctx context.Context, taskID string) (workflow.TaskInfo, error) {
	task, err := r.store.GetTask(ctx, taskID)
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

// cliReviewReader adapts the review file store to workflow.ReviewStatusReader.
type cliReviewReader struct {
	store review.Store
}

func (r *cliReviewReader) LatestReviewStatus(ctx context.Context, taskID string) (string, *time.Time, string, string, error) {
	revs, err := r.store.ListByTask(ctx, taskID)
	if err != nil {
		return "", nil, "", "", err
	}
	if len(revs) == 0 {
		return "", nil, "", "", nil
	}
	latest := revs[len(revs)-1]
	return string(latest.Status), latest.ResolvedAt, latest.Scope.ArtifactHash, latest.Scope.KnowledgeVersionID, nil
}

func handleReviewsCommand(ctx context.Context, storeDir string) error {
	revStore, err := review.NewFileStore(storeDir + "/reviews")
	if err != nil {
		return err
	}
	revs, err := revStore.ListPending(ctx)
	if err != nil {
		return err
	}
	if len(revs) == 0 {
		fmt.Println("No pending reviews.")
		return nil
	}
	writer := newTable()
	fmt.Fprintln(writer, "ID\tTASK\tREQUESTED BY\tREASON\tCREATED")
	for _, r := range revs {
		reason := r.Reason
		if len(reason) > 40 {
			reason = reason[:40] + "..."
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.TaskID, r.RequestedBy, reason, r.RequestedAt.Format("2006-01-02T15:04:05"))
	}
	return writer.Flush()
}

func handleArtifactsCommand(ctx context.Context, taskID string, storeDir string) error {
	artStore, err := artifact.NewFileStore(storeDir + "/artifacts")
	if err != nil {
		return err
	}
	arts, err := artStore.ListByTask(ctx, taskID)
	if err != nil {
		return err
	}
	if len(arts) == 0 {
		fmt.Println("No artifacts found.")
		return nil
	}
	writer := newTable()
	fmt.Fprintln(writer, "ID\tTYPE\tNAME\tCHECKSUM\tSIZE")
	for _, a := range arts {
		checksum := a.Checksum
		if len(checksum) > 20 {
			checksum = checksum[:20] + "..."
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%d\n", a.ID, a.Type, a.Name, checksum, a.SizeBytes)
	}
	return writer.Flush()
}

func handleWorkflowCommand(ctx context.Context, args []string, storeDir string, fileStore *store.FileStore) error {
	if len(args) == 0 {
		return fmt.Errorf("workflow subcommand required: list, show, graph, progress")
	}

	wfStore, err := workflow.NewFileStore(storeDir + "/workflows")
	if err != nil {
		return err
	}
	revStore, err := review.NewFileStore(storeDir + "/reviews")
	if err != nil {
		return err
	}
	rr := &cliReviewReader{store: revStore}
	engine := workflow.NewEngine(wfStore, &cliTaskReader{store: fileStore}, rr)

	subcmd := args[0]
	switch subcmd {
	case "list":
		workflows, err := engine.ListWorkflows(ctx)
		if err != nil {
			return err
		}
		if len(workflows) == 0 {
			fmt.Println("No workflows found.")
			return nil
		}
		writer := newTable()
		fmt.Fprintln(writer, "ID\tTEMPLATE\tSTATUS\tCREATED")
		for _, wf := range workflows {
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", wf.ID, wf.TemplateID, wf.Status, wf.CreatedAt.Format("2006-01-02T15:04:05"))
		}
		return writer.Flush()
	case "show":
		if len(args) < 2 {
			return fmt.Errorf("workflow ID required")
		}
		wf, err := engine.GetWorkflow(ctx, args[1])
		if err != nil {
			return err
		}
		type workflowShowExt struct {
			Workflow     workflow.Workflow          `json:"workflow"`
			ReviewBlocks []workflow.ReviewBlockInfo `json:"reviewBlocks,omitempty"`
		}
		blocks, _ := engine.GetReviewBlockInfo(ctx, args[1])
		return writeJSON(workflowShowExt{Workflow: wf, ReviewBlocks: blocks})
	case "graph":
		if len(args) < 2 {
			return fmt.Errorf("workflow ID required")
		}
		graph, err := engine.GetGraph(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(graph)
	case "progress":
		if len(args) < 2 {
			return fmt.Errorf("workflow ID required")
		}
		progress, summary, err := engine.ComputeProgressReviewBlocks(ctx, args[1])
		if err != nil {
			return err
		}
		type progressShowExt struct {
			workflow.Progress
			ReviewBlocks *workflow.ProgressReviewBlockSummary `json:"reviewBlocks,omitempty"`
		}
		return writeJSON(progressShowExt{Progress: progress, ReviewBlocks: summary})
	default:
		return fmt.Errorf("unknown workflow subcommand: %s", subcmd)
	}
}

func handleWatcherCommand(ctx context.Context, args []string, storeDir string, fileStore *store.FileStore) error {
	if len(args) == 0 {
		return fmt.Errorf("watcher subcommand required: rules, triggers, dry-run")
	}

	watcherStore, err := watcher.NewFileStore(storeDir + "/watchers")
	if err != nil {
		return err
	}

	subcmd := args[0]
	switch subcmd {
	case "rules":
		return handleWatcherRulesCommand(ctx, args[1:], watcherStore)
	case "triggers":
		ruleFilter := ""
		limit := 50
		offset := 0
		if len(args) > 1 {
			ruleFilter = args[1]
		}
		if len(args) > 2 {
			if n, err := fmt.Sscanf(args[2], "%d", &limit); err != nil || n != 1 || limit <= 0 {
				limit = 50
			}
		}
		if len(args) > 3 {
			if n, err := fmt.Sscanf(args[3], "%d", &offset); err != nil || n != 1 || offset < 0 {
				offset = 0
			}
		}
		records, total, err := watcherStore.ListTriggersPage(ctx, ruleFilter, limit, offset)
		if err != nil {
			return err
		}
		if len(records) == 0 {
			fmt.Println("No trigger records found.")
			return nil
		}
		writer := newTable()
		fmt.Fprintln(writer, "ID\tRULE\tEVENT\tTASK\tSTATUS\tTRIGGERED")
		for _, rec := range records {
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
				rec.ID, rec.RuleName, rec.EventType, rec.TaskID, rec.Status, rec.TriggeredAt.Format("2006-01-02T15:04:05"))
		}
		writer.Flush()
		fmt.Printf("\nShowing %d of %d records (limit=%d, offset=%d)\n", len(records), total, limit, offset)
		return nil
	case "dry-run":
		if len(args) < 3 {
			return fmt.Errorf("usage: watcher dry-run <rule_id> <event_type>")
		}
		ruleID := args[1]
		eventType := args[2]
		// Create a simple engine without handler for dry-run
		engine := watcher.NewEngine(watcherStore, nil)
		result, err := engine.DryRun(ctx, ruleID, watcher.DryRunRequest{
			EventType: eventType,
			Payload:   map[string]string{},
		})
		if err != nil {
			return err
		}
		return writeJSON(result)
	default:
		return fmt.Errorf("unknown watcher subcommand: %s", subcmd)
	}
}

func handleWatcherRulesCommand(ctx context.Context, args []string, store watcher.Store) error {
	if len(args) == 0 {
		return fmt.Errorf("rules subcommand required: list, show, create")
	}

	switch args[0] {
	case "list":
		rules, err := store.ListRules(ctx)
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			fmt.Println("No watcher rules found.")
			return nil
		}
		writer := newTable()
		fmt.Fprintln(writer, "ID\tNAME\tEVENT TYPES\tSTATUS\tCREATED")
		for _, r := range rules {
			eventTypes := ""
			if len(r.EventTypes) > 0 {
				eventTypes = r.EventTypes[0]
				if len(r.EventTypes) > 2 {
					eventTypes += fmt.Sprintf(" (+%d more)", len(r.EventTypes)-1)
				}
			}
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n",
				r.ID, r.Name, eventTypes, r.Status, r.CreatedAt.Format("2006-01-02T15:04:05"))
		}
		return writer.Flush()
	case "show":
		if len(args) < 2 {
			return fmt.Errorf("rule ID required")
		}
		rule, err := store.GetRule(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(rule)
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("rule file path required")
		}
		req, err := watcher.ParseRuleFile(args[1])
		if err != nil {
			return fmt.Errorf("parse rule file: %w", err)
		}
		fmt.Printf("Parsed rule: %s\n  Event types: %v\n  Conditions: %d\n  Actions: %d\n",
			req.Name, req.EventTypes, len(req.Conditions), len(req.Actions))
		return nil
	default:
		return fmt.Errorf("unknown rules subcommand: %s", args[0])
	}
}
