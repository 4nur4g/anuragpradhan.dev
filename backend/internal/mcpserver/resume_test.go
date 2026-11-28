package mcpserver

import (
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
	role["bullets"] = append(role["bullets"].([]any), map[string]any{"text": "Added over MCP."})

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
	if v2["published_via"] != "mcp" || bullets[len(bullets)-1].(map[string]any)["text"] != "Added over MCP." {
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
