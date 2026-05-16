package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// PrometheusHandler exposes a Registry using the Prometheus text format.
func PrometheusHandler(registry Registry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		for _, line := range PrometheusText(registry) {
			fmt.Fprintln(w, line)
		}
	})
}

// PrometheusText renders a snapshot in Prometheus' text exposition format.
func PrometheusText(registry Registry) []string {
	if registry == nil {
		return nil
	}

	points := registry.Collect()
	sort.Slice(points, func(i, j int) bool {
		if points[i].Name == points[j].Name {
			return formatLabels(points[i].Labels) < formatLabels(points[j].Labels)
		}
		return points[i].Name < points[j].Name
	})

	seen := make(map[string]struct{})
	lines := make([]string, 0, len(points)*3)
	for _, point := range points {
		if _, ok := seen[point.Name]; !ok {
			seen[point.Name] = struct{}{}
			lines = append(lines, "# HELP "+point.Name+" "+point.Name)
			lines = append(lines, "# TYPE "+point.Name+" "+guessPrometheusType(point.Name))
		}
		lines = append(lines, fmt.Sprintf("%s%s %g", point.Name, formatLabels(point.Labels), point.Value))
	}
	return lines
}

func guessPrometheusType(name string) string {
	switch {
	case strings.HasSuffix(name, "_total"),
		strings.HasSuffix(name, "_count"):
		return "counter"
	default:
		return "gauge"
	}
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for key := range labels {
		if key != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return ""
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, sanitizeLabelName(key), escapeLabelValue(labels[key])))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func sanitizeLabelName(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('_')
	}
	return b.String()
}

func escapeLabelValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}
