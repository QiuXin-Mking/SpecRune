package specrune

import (
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// Both templates must route to the same system-test instructions even when
// the host only reads a state block or an individual step.
func TestSystemTestWorkflow(t *testing.T) {
	for _, tpl := range allTemplates(t) {
		t.Run(tpl.ID, func(t *testing.T) {
			require := func(section, body string, terms ...string) {
				t.Helper()
				for _, term := range terms {
					if !containsFold(body, term) {
						t.Errorf("%s lacks %q", section, term)
					}
				}
			}
			const ref = "references/system-test.md"
			require("planning", stepBodyText(t, tpl.Content, "1.1"),
				ref, "System test: required", "System test: skipped")
			require("start", stepBodyText(t, tpl.Content, "2.1"),
				ref, "independent", "in parallel", "system-test-cases.md", "before writing scripts", "inline")
			wrap := map[string]string{NativeWorkflowID: "3.4", "tdd": "3.3"}[tpl.ID]
			require("wrap-up", stepBodyText(t, tpl.Content, wrap),
				ref, "execute", "review", "system-test-report.md", "human acceptance", "authorized")
			for name, body := range blocksFrom(t, tpl.Content) {
				if strings.HasPrefix(name, "in_progress") {
					require(name, body, "human acceptance before specrune task finish")
				}
				switch {
				case strings.HasPrefix(name, "planning"):
					require(name, body, "system test", ref)
				case name == "in_progress-inline":
					require(name, body, ref, "serial")
				case strings.HasPrefix(name, "in_progress"):
					require(name, body, ref, "parallel")
				case name == "completed":
					require(name, body, ref, "human acceptance")
				}
			}
		})
	}
}

func TestSystemTestSkillContract(t *testing.T) {
	skills := assets.Skills()
	var protocol string
	for _, file := range skills {
		if file.Name == "specrune-before-dev" && file.Rel == "references/system-test.md" {
			protocol = file.Content
		}
	}
	for _, term := range []string{
		"system-test-cases.md", "Playwright", "boundary values", "error paths",
		"permission differences", "historical data", "BLOCKED", "system-test-report.md",
	} {
		if !hasNorm(protocol, term) {
			t.Errorf("embedded system test protocol lacks %q", term)
		}
	}
	cases := strings.Index(protocol, "Cases first")
	scripts := strings.Index(protocol, "Scripts second")
	if cases < 0 || scripts <= cases {
		t.Error("case design must precede scripting")
	}
	finish := skillBody(t, skills, "specrune-finish-work")
	for _, term := range []string{"System test: required", "system-test-report.md", "explicit human acceptance"} {
		if !hasNorm(finish, term) {
			t.Errorf("finish skill lacks %q", term)
		}
	}
}
