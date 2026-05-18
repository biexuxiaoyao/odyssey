package watcher

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// ParseRuleFile reads a YAML-like rule file and returns a CreateRuleRequest.
//
// The format is a relaxed subset of YAML:
//   - Comments start with #
//   - Keys and values are separated by ":"
//   - List items start with "  - " (two spaces, dash, space)
//   - Nested maps start with "    key: value" (four spaces under a list item)
//   - Multi-line values are supported with "|" (literal block scalar)
//   - Empty lines are ignored
//
// Example:
//
//	name: auto-review-task
//	description: Create review when content task completes
//	eventTypes:
//	  - task.completed
//	conditions:
//	  - field: pluginId
//	    operator: equals
//	    value: novel
//	actions:
//	  - type: request_review
//	    config:
//	      requestedBy: watcher
//	      reason: Automated quality review
func ParseRuleFile(path string) (CreateRuleRequest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CreateRuleRequest{}, fmt.Errorf("read rule file: %w", err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	var req CreateRuleRequest

	root := parseYAMLDoc(scanner)

	req.Name = stringField(root, "name", "")
	req.Description = stringField(root, "description", "")

	if types, ok := root["eventTypes"]; ok {
		req.EventTypes = parseStringList(types)
	}

	if conditions, ok := root["conditions"]; ok {
		req.Conditions = parseConditions(conditions)
	}

	if actions, ok := root["actions"]; ok {
		req.Actions = parseActions(actions)
	}

	if req.Name == "" {
		return CreateRuleRequest{}, fmt.Errorf("rule file must contain a name")
	}

	return req, nil
}

type yamlValue struct {
	scalar  string
	list    []yamlValue
	mapping map[string]yamlValue
	isList  bool
	isMap   bool
}

func parseYAMLDoc(scanner *bufio.Scanner) map[string]yamlValue {
	root := make(map[string]yamlValue)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	parseLines(lines, 0, root)
	return root
}

// parseLines parses lines starting at the given indent level into the target map.
// level is the nesting depth: 0 = root, 1 = first indent, etc.
// Required indent for level N is 2*N spaces.
func parseLines(lines []string, level int, target map[string]yamlValue) int {
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}

		indent := countIndent(line)
		if indent < level*2 {
			return i
		}
		if indent > level*2 {
			i++
			continue
		}

		// Key: value pair
		colonIdx := strings.Index(trimmed, ":")
		if colonIdx < 0 {
			i++
			continue
		}
		key := strings.TrimSpace(trimmed[:colonIdx])
		rest := strings.TrimSpace(trimmed[colonIdx+1:])

		if rest == "" || rest == "|" {
			if rest == "|" {
				target[key] = parseLiteralBlock(lines, &i, indent)
			} else if i+1 < len(lines) {
				nextTrimmed := strings.TrimSpace(lines[i+1])
				if strings.HasPrefix(nextTrimmed, "- ") {
					target[key] = parseListValue(lines, &i, indent)
				} else {
					target[key] = parseMapValue(lines, &i, indent/2+1)
				}
			} else {
				i++
			}
		} else {
			target[key] = yamlValue{scalar: rest}
			i++
		}
	}
	return i
}

func parseLiteralBlock(lines []string, i *int, indent int) yamlValue {
	*i++ // skip the "|" line
	var blockLines []string
	for *i < len(lines) {
		line := lines[*i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			*i++
			continue
		}
		if countIndent(line) <= indent {
			break
		}
		blockLines = append(blockLines, trimmed)
		*i++
	}
	return yamlValue{scalar: strings.Join(blockLines, "\n")}
}

func parseMapValue(lines []string, i *int, level int) yamlValue {
	subMap := make(map[string]yamlValue)
	consumed := parseLines(lines[*i+1:], level, subMap)
	*i += consumed + 1
	return yamlValue{mapping: subMap, isMap: true}
}

func parseListValue(lines []string, i *int, indent int) yamlValue {
	*i++ // skip the current key line
	var list []yamlValue
	nestedLevel := indent/2 + 2 // logical nesting level for content under a list item

	for *i < len(lines) {
		line := lines[*i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			*i++
			continue
		}
		if countIndent(line) < indent+2 {
			break
		}
		if !strings.HasPrefix(trimmed, "- ") {
			break
		}

		item := strings.TrimSpace(trimmed[2:])
		*i++

		// Check for nested content on subsequent lines (indented > indent+2)
		hasNested := false
		for *i < len(lines) {
			nl := lines[*i]
			nt := strings.TrimSpace(nl)
			if nt == "" || strings.HasPrefix(nt, "#") {
				*i++
				continue
			}
			ni := countIndent(nl)
			if ni < indent+2 {
				break
			}
			if ni <= indent+2 && strings.HasPrefix(nt, "- ") {
				// Next list item at same level — no nested content for current
				break
			}
			// Has nested content at deeper indent
			if ni > indent+2 {
				hasNested = true
				break
			}
			// ni == indent+2 but not a list item → could be a continuation of current item
			hasNested = true
			break
		}

		if !hasNested {
			list = append(list, yamlValue{scalar: item})
		} else {
			// Build a sub-map: include item's own colon-separated content + nested lines
			subMap := make(map[string]yamlValue)
			// Parse item's own key:value if present
			if ci := strings.Index(item, ":"); ci >= 0 {
				ik := strings.TrimSpace(item[:ci])
				iv := strings.TrimSpace(item[ci+1:])
				if iv != "" {
					subMap[ik] = yamlValue{scalar: iv}
				} else {
					// Empty value — nested content fills it in
					nested := make(map[string]yamlValue)
					consumed := parseLines(lines[*i:], nestedLevel, nested)
					*i += consumed
					subMap[ik] = yamlValue{mapping: nested, isMap: true}
				}
			}
			// Parse remaining nested lines
			nested := make(map[string]yamlValue)
			consumed := parseLines(lines[*i:], nestedLevel, nested)
			*i += consumed
			for k, v := range nested {
				subMap[k] = v
			}
			list = append(list, yamlValue{mapping: subMap, isMap: true})
		}
	}

	return yamlValue{list: list, isList: true}
}

func countIndent(line string) int {
	count := 0
	for _, ch := range line {
		if ch == ' ' {
			count++
		} else if ch == '\t' {
			count += 2
		} else {
			break
		}
	}
	return count
}

func stringField(m map[string]yamlValue, key string, defaultVal string) string {
	if v, ok := m[key]; ok {
		return v.scalar
	}
	return defaultVal
}

func parseStringList(v yamlValue) []string {
	if !v.isList {
		return nil
	}
	var result []string
	for _, item := range v.list {
		result = append(result, item.scalar)
	}
	return result
}

func parseConditions(v yamlValue) []RuleCondition {
	if !v.isList {
		return nil
	}
	var conditions []RuleCondition
	for _, item := range v.list {
		var cond RuleCondition
		if item.isMap {
			cond.Field = stringField(item.mapping, "field", "")
			cond.Operator = ConditionOperator(stringField(item.mapping, "operator", "equals"))
			cond.Value = stringField(item.mapping, "value", "")
		} else {
			cond.Field = item.scalar
			cond.Operator = OpEquals
			cond.Value = "true"
		}
		if cond.Field != "" {
			conditions = append(conditions, cond)
		}
	}
	return conditions
}

func parseActions(v yamlValue) []RuleAction {
	if !v.isList {
		return nil
	}
	var actions []RuleAction
	for _, item := range v.list {
		var action RuleAction
		if item.isMap {
			action.Type = ActionType(stringField(item.mapping, "type", ""))
			if configMap, ok := item.mapping["config"]; ok && configMap.isMap {
				action.Config = make(map[string]string)
				for k, cv := range configMap.mapping {
					action.Config[k] = cv.scalar
				}
			}
		} else {
			action.Type = ActionType(item.scalar)
		}
		if action.Type != "" {
			actions = append(actions, action)
		}
	}
	return actions
}
