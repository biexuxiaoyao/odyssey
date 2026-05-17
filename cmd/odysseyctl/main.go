package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"

	hello "github.com/odyssey-ai/odyssey/examples/plugins/hello-world"
	"github.com/odyssey-ai/odyssey/internal/artifact"
	"github.com/odyssey-ai/odyssey/internal/review"
	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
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
	default:
		return usage(flags)
	}
}

func registerBuiltinPlugins() {
	hello.NewPlugin()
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
	fmt.Fprintln(flags.Output(), "  restore <task_id> <checkpoint_id>")
	fmt.Fprintln(flags.Output(), "  resume <task_id>")
	fmt.Fprintln(flags.Output(), "  workflow list")
	fmt.Fprintln(flags.Output(), "  workflow show <workflow_id>")
	fmt.Fprintln(flags.Output(), "  workflow graph <workflow_id>")
	fmt.Fprintln(flags.Output(), "  workflow progress <workflow_id>")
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
	engine := workflow.NewEngine(wfStore, &cliTaskReader{store: fileStore})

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
		return writeJSON(wf)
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
		progress, err := engine.ComputeProgress(ctx, args[1])
		if err != nil {
			return err
		}
		return writeJSON(progress)
	default:
		return fmt.Errorf("unknown workflow subcommand: %s", subcmd)
	}
}
