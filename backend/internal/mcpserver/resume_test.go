package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// What Claude does when asked to "add a bullet to my Clueso role and
// publish it": read, change the whole resume, save, publish.
func TestResumeTools(t *testing.T) {
	f := setup(t)
	cs := f.connect(t)

	got := mustCall(t, cs, "get_resume", nil)["draft"].(map[string]any)
	if got["revision"] != 1.0 || got["live_version"] != 1.0 || got["unpublished_changes"] != false {
		t.Fatalf("get_resume: %v", got)
	}
	r := got["resume"].(map[string]any)
	role := r["experience"].([]any)[0].(map[string]any)
	if role["org"] != "Clueso" {
		t.Fatalf("first role: %v", role["org"])
	}
	role["bullets"] = append(role["bullets"].([]any), "**Added** over MCP.")

	saved := mustCall(t, cs, "update_resume", map[string]any{"revision": 1, "resume": r})
	if saved["revision"] != 2.0 {
		t.Fatalf("update_resume: %v", saved)
	}
	// A second writer still on revision 1 is told to re-read.
	if _, errText := call(t, cs, "update_resume", map[string]any{"revision": 1, "resume": r}); !strings.Contains(errText, "get_resume") {
		t.Errorf("stale update: %q", errText)
	}
	// An invalid resume is refused with the reason.
	bad := map[string]any{}
	for k, v := range r {
		bad[k] = v
	}
	bad["site"] = "http://not-https.example"
	if _, errText := call(t, cs, "update_resume", map[string]any{"revision": 2, "resume": bad}); !strings.Contains(strings.ToLower(errText), "site") {
		t.Errorf("invalid update: %q", errText)
	}

	before := f.purges.n
	pub := mustCall(t, cs, "publish_resume", map[string]any{"revision": 2})
	if pub["version"].(map[string]any)["version"] != 2.0 || f.purges.n != before+1 {
		t.Fatalf("publish_resume: %v, purges %d", pub, f.purges.n-before)
	}
	if _, errText := call(t, cs, "publish_resume", map[string]any{"revision": 2}); !strings.Contains(errText, "nothing to publish") {
		t.Errorf("publishing twice: %q", errText)
	}

	v2 := mustCall(t, cs, "get_resume", map[string]any{"version": 2})["version"].(map[string]any)
	bullets := v2["resume"].(map[string]any)["experience"].([]any)[0].(map[string]any)["bullets"].([]any)
	if v2["published_via"] != "mcp" || bullets[len(bullets)-1] != "**Added** over MCP." {
		t.Errorf("version 2: %v", v2)
	}

	vs := mustCall(t, cs, "list_resume_versions", nil)["versions"].([]any)
	if len(vs) != 2 || vs[0].(map[string]any)["version"] != 2.0 || vs[0].(map[string]any)["resume"] != nil {
		t.Errorf("list_resume_versions: %v", vs)
	}

	res := mustCall(t, cs, "restore_resume_version", map[string]any{"version": 1, "revision": 2})
	if res["version"].(map[string]any)["version"] != 3.0 || res["revision"] != 3.0 {
		t.Errorf("restore_resume_version: %v", res)
	}
	if _, errText := call(t, cs, "restore_resume_version", map[string]any{"version": 42, "revision": 3}); !strings.Contains(errText, "no version 42") {
		t.Errorf("restoring a missing version: %q", errText)
	}
}

// An education entry's logo goes through update_resume like any other
// field: the tool's input schema, inferred from resume.Resume, has it, and
// the resume's own checks refuse anything but a bundled /logos/ file.
func TestResumeEducationLogo(t *testing.T) {
	f := setup(t)
	cs := f.connect(t)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var input string
	for _, tool := range tools.Tools {
		if tool.Name == "update_resume" {
			b, _ := json.Marshal(tool.InputSchema)
			input = string(b)
		}
	}
	if !strings.Contains(input, `"logo"`) {
		t.Fatalf("update_resume's input schema has no logo: %s", input)
	}

	got := mustCall(t, cs, "get_resume", nil)["draft"].(map[string]any)
	r := got["resume"].(map[string]any)
	edu := r["education"].([]any)
	if len(edu) == 0 {
		t.Fatal("the seed has no education to put a logo on")
	}
	if _, ok := edu[0].(map[string]any)["logo"]; ok {
		t.Fatalf("seed education already has a logo: %v", edu[0])
	}
	// get_resume → update_resume unchanged, with no logo anywhere, still saves.
	saved := mustCall(t, cs, "update_resume", map[string]any{"revision": 1, "resume": r})
	rev := saved["revision"]

	for _, bad := range []string{"https://upload.wikimedia.org/x.svg", "/logos/x.gif", "/logos/../x.svg", ""} {
		edu[0].(map[string]any)["logo"] = bad
		if _, errText := call(t, cs, "update_resume", map[string]any{"revision": rev, "resume": r}); !strings.Contains(errText, "Logo") {
			t.Errorf("logo %q: %q", bad, errText)
		}
	}

	edu[0].(map[string]any)["logo"] = "/logos/iit-roorkee.svg"
	mustCall(t, cs, "update_resume", map[string]any{"revision": rev, "resume": r})
	again := mustCall(t, cs, "get_resume", nil)["draft"].(map[string]any)["resume"].(map[string]any)
	if logo := again["education"].([]any)[0].(map[string]any)["logo"]; logo != "/logos/iit-roorkee.svg" {
		t.Errorf("logo after saving: %v", logo)
	}
	if _, ok := again["education"].([]any)[len(edu)-1].(map[string]any)["logo"]; len(edu) > 1 && ok {
		t.Errorf("an entry without a logo came back with one")
	}
}
