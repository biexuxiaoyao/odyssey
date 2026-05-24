package noveldomain

import (
	"fmt"
	"sort"
)

// IntentRevisionTaskBuilder builds constrained, sortable, testable revision tasks
// from aesthetic findings.
type IntentRevisionTaskBuilder struct {
	contract *TextIntentContract
}

// NewIntentRevisionTaskBuilder creates a new IntentRevisionTaskBuilder.
func NewIntentRevisionTaskBuilder(contract *TextIntentContract) *IntentRevisionTaskBuilder {
	return &IntentRevisionTaskBuilder{contract: contract}
}

// BuildTasks converts findings into revision tasks.
func (b *IntentRevisionTaskBuilder) BuildTasks(findings []IntentFinding) []IntentRevisionTask {
	tasks := make([]IntentRevisionTask, 0, len(findings))

	for i, finding := range findings {
		if !finding.AutoRepairAllowed {
			continue // skip findings that should go to slow lane
		}
		task := b.buildTask(finding, i)
		tasks = append(tasks, task)
	}
	return tasks
}

func (b *IntentRevisionTaskBuilder) buildTask(finding IntentFinding, index int) IntentRevisionTask {
	taskID := IntentRevisionTaskID(fmt.Sprintf("%s/%s/P%d", finding.Type, finding.ChapterID, index+1))

	// Default forbidden changes from contract
	forbiddenChange := make([]string, 0)
	if b.contract != nil {
		forbiddenChange = append(forbiddenChange, b.contract.ForbiddenRepairs...)
	}
	forbiddenChange = append(forbiddenChange, finding.DoNot...)

	// Deduplicate
	forbiddenChange = dedupeStrings(forbiddenChange)

	preserve := make([]string, 0)
	if b.contract != nil {
		preserve = append(preserve, b.contract.PreferredRepairs...)
	}
	preserve = dedupeStrings(preserve)

	task := IntentRevisionTask{
		ID:                taskID,
		Type:              finding.Type,
		Priority:          priorityFromSeverity(finding.Severity),
		Confidence:        finding.Confidence,
		AutoRepairAllowed: finding.AutoRepairAllowed,
		TargetScope:       targetScopeFromType(finding.Type),
		ForbiddenChange:   forbiddenChange,
		Preserve:          preserve,
		ChapterID:         finding.ChapterID,
	}

	// Build specific instruction and risk
	switch finding.Type {
	case FindingSilenceQuality:
		task.AllowedChange = "add_action_evidence"
		task.Instruction = fmt.Sprintf("让沉默通过动作证据成立，而不是通过解释或说教。")
		task.RiskIfUnfixed = "沉默会显得像剧情工具，而不是人物行动边界"
		task.Summary = fmt.Sprintf("补动作证据，不提前解释真实动机")
	case FindingObjectWeight:
		task.AllowedChange = "add_object_echo"
		task.Instruction = fmt.Sprintf("让旧物通过重复出现和意义叠加变重，而不是一次性使用后消失。")
		task.RiskIfUnfixed = "物件的意义停留在表面，不会在未来成为情感触发点"
		task.Summary = fmt.Sprintf("增加物件回声，让旧物变重")
	case FindingMotifProgression:
		task.AllowedChange = "deepen_motif_connection"
		task.Instruction = fmt.Sprintf("让中药味从氛围/身体事实层面，变为影响人物靠近或退缩的关系机制。")
		task.RiskIfUnfixed = "中药味停留在装饰层面，不会成为命运机制"
		task.Summary = fmt.Sprintf("加深母题到关系机制层")
	case FindingCorrectButFlat:
		task.AllowedChange = "add_action_evidence"
		task.Instruction = fmt.Sprintf("在本章的功能性情节外，加入一个能加深母题、物件或关系张力的细节。")
		task.RiskIfUnfixed = "本章虽然完成了情节功能，但读者不会留下审美记忆"
		task.Summary = fmt.Sprintf("在功能性章节中加入审美细节")
	case FindingSilenceEvidence:
		task.AllowedChange = "add_action_evidence"
		task.Instruction = fmt.Sprintf("用动作证据替代对话或解释，保留人物行动边界的克制感。")
		task.RiskIfUnfixed = "情感说服力不足"
		task.Summary = fmt.Sprintf("补动作证据巩固沉默")
	case FindingEchoStructure:
		task.AllowedChange = "add_object_echo"
		task.Instruction = fmt.Sprintf("加强跨章回响结构的意象重现，确保首尾呼应和嬗变清晰。")
		task.RiskIfUnfixed = "回响结构缺失，读者不会感受到时间流逝和情感嬗变"
		task.Summary = fmt.Sprintf("强化回响结构，完成跨章呼应")
	}

	return task
}

func priorityFromSeverity(severity IntentSeverity) string {
	switch severity {
	case SeverityHigh:
		return "P1"
	case SeverityMedium:
		return "P2"
	case SeverityLow:
		return "P3"
	default:
		return "P3"
	}
}

func targetScopeFromType(fType IntentFindingType) string {
	switch fType {
	case FindingSilenceEvidence, FindingSilenceQuality:
		return "local_scene"
	case FindingObjectWeight:
		return "multi_chapter"
	case FindingMotifProgression:
		return "multi_chapter"
	case FindingCorrectButFlat:
		return "local_scene"
	case FindingEchoStructure:
		return "multi_chapter"
	default:
		return "local_scene"
	}
}

// SortTasks sorts revision tasks by priority, then confidence, then scope.
// P1 > P2 > P3; higher confidence first; more local scope first.
func SortTasks(tasks []IntentRevisionTask) {
	sort.Slice(tasks, func(i, j int) bool {
		pi := taskPriorityRank(tasks[i].Priority)
		pj := taskPriorityRank(tasks[j].Priority)
		if pi != pj {
			return pi < pj
		}
		if tasks[i].Confidence != tasks[j].Confidence {
			return tasks[i].Confidence > tasks[j].Confidence
		}
		si := taskScopeRank(tasks[i].TargetScope)
		sj := taskScopeRank(tasks[j].TargetScope)
		return si < sj
	})
}

func taskPriorityRank(p string) int {
	switch p {
	case "P1":
		return 1
	case "P2":
		return 2
	case "P3":
		return 3
	default:
		return 99
	}
}

func taskScopeRank(scope string) int {
	switch scope {
	case "local_scene":
		return 1
	case "chapter":
		return 2
	case "multi_chapter":
		return 3
	case "whole_book":
		return 4
	default:
		return 99
	}
}

