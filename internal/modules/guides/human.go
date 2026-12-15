package guides

import (
	"fmt"
	"strings"
	"text/tabwriter"
	"unicode"
)

func human(data any) string {
	switch value := data.(type) {
	case Document:
		return value.Content
	case catalog:
		var out strings.Builder
		fmt.Fprintf(&out, "%d bundled skills · Read %s first\n", len(value.Skills), value.ReadFirst)
		for _, skill := range value.Skills {
			fmt.Fprintf(&out, "\n%s\n  %s\n", skill.Name, skill.Description)
		}
		return out.String()
	case report:
		return humanReport(value)
	default:
		panic("unexpected skills result")
	}
}

// A local directory name or receipt may contain terminal control characters.
func field(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

func humanReport(r report) string {
	var out strings.Builder
	counts := make(map[string]int)
	for _, skill := range r.Skills {
		counts[skill.State]++
	}
	total := len(r.Skills)
	status := r.operation == "status"
	if !status && total > 0 && counts["current"] == total {
		return fmt.Sprintf("All %d skills are up to date.\n", total)
	}
	if !status && counts["missing"] == total {
		return "No managed skills to remove.\n"
	}
	fmt.Fprintf(&out, "SA2 Skills · %s\n%s\n\n", field(r.Version), field(r.Directory))
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "SKILL\tSTATUS")
	for _, skill := range r.Skills {
		state := skill.State
		if !status && (state == "current" || state == "missing") {
			continue
		}
		if state == "modified" {
			state = "locally modified"
		}
		if !status && (skill.State == "modified" || skill.State == "unmanaged") {
			state = "skipped (" + state + ")"
		}
		fmt.Fprintf(table, "%s\t%s\n", field(skill.Name), state)
	}
	table.Flush()
	summary := []string{fmt.Sprintf("%d skills", total)}
	for _, state := range []string{"current", "installed", "updated", "removed", "missing", "outdated", "retired", "modified", "unmanaged"} {
		if n := counts[state]; n > 0 {
			summary = append(summary, fmt.Sprintf("%d %s", n, state))
		}
	}
	fmt.Fprintln(&out, "\n"+strings.Join(summary, " · "))
	if status && counts["missing"]+counts["outdated"]+counts["retired"] > 0 {
		fmt.Fprintln(&out, "Run sa2 skills update to sync with this CLI.")
	}
	if counts["modified"]+counts["unmanaged"] > 0 {
		fmt.Fprintln(&out, "Locally modified and unmanaged directories are left untouched.")
	}
	return out.String()
}
