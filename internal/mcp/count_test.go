package mcpserver_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
	"github.com/jinkp/atlassian-go-mcp/internal/mcp/features"
)

var modules = []string{features.ModuleJira, features.ModuleAgile, features.ModuleGoals, features.ModuleMetrics, features.ModuleReleases,
	features.ModuleProjects, features.ModuleTeams, features.ModuleBitbucket, features.ModuleConfluence}

// registered are the names of the tools that the server has with a value of --enable.
func registered(enable string) []string {
	s := mcpserver.NewAtlassianServer(nil, nil, nil, nil, nil, nil, nil, nil, audit.NewNoopLogger(), features.Parse(enable))
	var names []string
	for name := range s.ListTools() {
		names = append(names, name)
	}
	return names
}

// The counts that the server prints are the ones of the tools that it registers.
func TestToolCountsAreTheRegisteredOnes(t *testing.T) {
	for _, m := range append(slices.Clone(modules), "all", features.DefaultProfile) {
		for _, suffix := range []string{"", "-read", "-write"} {
			if strings.Contains(m, ",") && suffix != "" || m == "all" && suffix != "" {
				continue
			}
			if got, want := features.Parse(m+suffix).EnabledToolCount(), len(registered(m+suffix)); got != want {
				t.Errorf("%s: counts %d tools, and the server has %d", m+suffix, got, want)
			}
		}
	}
	if got, want := features.TotalToolCount(), len(registered("all")); got != want {
		t.Errorf("total %d, and the server has %d", got, want)
	}
}

// The README names every tool, in the section of its module, and its counts are right.
func TestReadmeNamesEveryTool(t *testing.T) {
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := strings.ReplaceAll(string(b), "\r\n", "\n")
	total, lean := strconv.Itoa(features.TotalToolCount()), strconv.Itoa(features.Parse(features.DefaultProfile).EnabledToolCount())
	if !strings.Contains(readme, "exposes "+lean+" tools") || !strings.Contains(readme, "## MCP Server — "+total+" Tools") {
		t.Errorf("the README lacks the %s tools of the default profile or the %s of all", lean, total)
	}
	for _, m := range regexp.MustCompile(`(?i)MCP (?:stdio )?server[^\n]*?(\d+) tools`).FindAllStringSubmatch(readme, -1) {
		if m[1] != total && m[1] != lean {
			t.Errorf("the README says %q", m[0])
		}
	}
	examples := regexp.MustCompile(`mcp --enable (\S+) +# (\d+) `).FindAllStringSubmatch(readme, -1)
	if len(examples) < 7 {
		t.Errorf("read %d examples of --enable", len(examples))
	}
	for _, m := range examples {
		if want := strconv.Itoa(len(registered(m[1]))); m[2] != want {
			t.Errorf("the README says that --enable %s has %s tools, and it has %s", m[1], m[2], want)
		}
	}
	tool := regexp.MustCompile("`([a-z]+(?:_[a-z]+)+)`")
	for _, m := range modules {
		for _, access := range []string{"Read", "Write"} {
			tools := registered(m + "-" + strings.ToLower(access))
			if len(tools) == 0 {
				continue
			}
			title := "### " + strings.ToUpper(m[:1]) + m[1:] + " " + access + " (" + strconv.Itoa(len(tools)) + ")"
			_, section, ok := strings.Cut(readme, title)
			if !ok {
				t.Errorf("the README lacks %q", title)
				continue
			}
			section, _, _ = strings.Cut(section, "\n##")
			var named []string
			for _, x := range tool.FindAllStringSubmatch(section, -1) {
				named = append(named, x[1])
			}
			for _, name := range tools {
				if !slices.Contains(named, name) {
					t.Errorf("%s lacks %s", title, name)
				}
			}
		}
	}
}
