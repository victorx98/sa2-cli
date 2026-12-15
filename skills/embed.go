// Package skills contains the maintained business guides and their installation names.
package skills

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed sa2-shared sa2-student-records sa2-sessions sa2-comm-sessions sa2-classes sa2-monthly-reports sa2-mock-interviews sa2-files sa2-settings sa2-mentor-management sa2-talent-pool sa2-contracts sa2-gap-analysis sa2-placement sa2-resumes sa2-recomm-letters sa2-student-files sa2-email sa2-finance sa2-appeals sa2-written-tests sa2-interview-knowledge
var Guides embed.FS

//go:embed sa2-* agent-cli-usage
var Installable embed.FS

type Alias struct {
	Name, Source, Description string
}

// The first installation name for each guide is the default for cross-skill references.
var Aliases = []Alias{
	{"sa2-manage-talents", "sa2-talent-pool", ""},
	{"sa2-manage-mentors", "sa2-mentor-management", ""},
	{"agent-cli-usage", "sa2-shared", ""},
	{"sa2-manage-student-mentors", "sa2-student-records", ""},
	{"sa2-book-session", "sa2-sessions", "使用 SuperAcademy sa2 CLI 准备或创建一对一导师课次，核对合同权益、时段和会议结果。"},
	{"sa2-manage-session", "sa2-sessions", "使用 SuperAcademy sa2 CLI 查询已有一对一课次、跟进会议、改期或课前取消。"},
	{"sa2-manage-comm-session", "sa2-comm-sessions", ""},
	{"sa2-manage-monthly-report", "sa2-monthly-reports", ""},
	{"sa2-manage-files", "sa2-files", ""},
	{"sa2-manage-interviews", "sa2-mock-interviews", ""},
	{"sa2-manage-reference-data", "sa2-settings", ""},
}

// BusinessDirectories checks the release directory against the embedded catalog.
// Legacy directories may still need to be generated during -sync-legacy.
func BusinessDirectories(release fs.FS) ([]string, error) {
	embedded, err := Guides.ReadDir(".")
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool)
	var names []string
	for _, entry := range embedded {
		name := entry.Name()
		doc, err := fs.Stat(release, name+"/SKILL.md")
		if err != nil {
			return nil, err
		}
		if !doc.Mode().IsRegular() {
			return nil, fmt.Errorf("%s/SKILL.md must be a regular file", name)
		}
		known[name] = true
		names = append(names, name)
	}
	for _, alias := range Aliases {
		known[alias.Name] = true
	}
	shipped, err := fs.ReadDir(release, ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range shipped {
		if entry.IsDir() && !known[entry.Name()] {
			return nil, fmt.Errorf("unregistered skill directory %q in the release tree", entry.Name())
		}
	}
	return names, nil
}
