// Package resume reads, checks and publishes the resume shown on /resume.
//
// Its shape lives in schema/resume.schema.json at the repository root, the
// one definition both sides share: resume_gen.go is generated from it here,
// and frontend/src/lib/resume.gen.ts on the site. After editing the schema,
// run `pnpm gen:types` from the root. TestGeneratedCodeIsCurrent fails until
// you do.
//
// The generated UnmarshalJSON checks what the schema can say (required
// fields, lengths, patterns, enums). Parse adds what it can't.
package resume

//go:generate go tool go-jsonschema -p resume --tags json --capitalization URL --schema-root-type https://anuragpradhan.dev/schema/resume.json=Resume -o resume_gen.go ../../../schema/resume.schema.json

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// SchemaPath is the schema, relative to this package's directory.
const SchemaPath = "../../../schema/resume.schema.json"

// InvalidError is a resume that doesn't fit the schema. Its message is meant
// for the person editing it.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return "Invalid resume: " + e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

func invalid(format string, args ...any) error {
	return &InvalidError{Err: fmt.Errorf(format, args...)}
}

// Parse checks a resume and returns it with every list non-nil, so it
// always encodes as [] rather than null.
//
// A resume stored under an older schema_version is upgraded first (see
// upgrade), so old versions still open and everything Parse returns is in
// the current shape.
func Parse(data []byte) (Resume, error) {
	data, err := upgrade(data)
	if err != nil {
		return Resume{}, &InvalidError{Err: err}
	}
	var r Resume
	if err := json.Unmarshal(data, &r); err != nil {
		return Resume{}, &InvalidError{Err: err}
	}
	normalize(&r)
	if err := checkLayout(r.Layout); err != nil {
		return Resume{}, err
	}
	if err := checkLists(r); err != nil {
		return Resume{}, err
	}
	return r, nil
}

// checkLists enforces the length limits on lists of plain strings, which
// the generated code doesn't: each bullet, and each word in a stack.
func checkLists(r Resume) error {
	check := func(where, kind string, items []string, max int) error {
		for i, item := range items {
			n := utf8.RuneCountInString(item)
			if strings.TrimSpace(item) == "" {
				return invalid("%s: %s %d is empty", where, kind, i+1)
			}
			if n > max {
				return invalid("%s: %s %d is %d characters; the limit is %d", where, kind, i+1, n, max)
			}
		}
		return nil
	}
	for _, role := range r.Experience {
		if err := check(role.Title+", "+role.Org, "bullet", role.Bullets, 800); err != nil {
			return err
		}
	}
	for _, p := range r.Projects {
		if err := check(p.Name, "bullet", p.Bullets, 800); err != nil {
			return err
		}
		if err := check(p.Name, "stack item", p.Stack, 40); err != nil {
			return err
		}
	}
	return nil
}

// upgrade rewrites a resume in an older shape into the current one, before
// the generated UnmarshalJSON checks it. When a schema change breaks stored
// resumes, bump schema_version in the schema and add the step here.
func upgrade(data []byte) ([]byte, error) {
	var head struct {
		Version int `json:"schema_version"`
	}
	// Anything that isn't an object with a version is left for
	// UnmarshalJSON to reject, with its better message.
	if json.Unmarshal(data, &head) != nil || head.Version != 1 {
		return data, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	// 1 → 2: a bullet was {lead?, text}, the lead shown bold. Now it is one
	// string with inline markdown.
	for _, list := range []string{"experience", "projects"} {
		entries, _ := doc[list].([]any)
		for _, e := range entries {
			entry, _ := e.(map[string]any)
			bullets, ok := entry["bullets"].([]any)
			if !ok {
				continue
			}
			for i, b := range bullets {
				if old, ok := b.(map[string]any); ok {
					bullets[i] = bulletV1(old)
				}
			}
		}
	}
	doc["schema_version"] = 2
	return json.Marshal(doc)
}

func bulletV1(b map[string]any) string {
	lead, _ := b["lead"].(string)
	text, _ := b["text"].(string)
	lead, text = strings.TrimSpace(lead), strings.TrimSpace(text)
	switch {
	case lead == "":
		return text
	case text == "":
		return "**" + lead + "**"
	}
	// Trailing punctuation was inside the bold ("**Led it,** from…"); it
	// reads the same outside, and keeps the markdown tidy.
	if trimmed := strings.TrimRight(lead, ",;:"); trimmed != lead && trimmed != "" {
		return "**" + trimmed + "**" + lead[len(trimmed):] + " " + text
	}
	return "**" + lead + "** " + text
}

// checkLayout enforces what the schema can't: each section in at most one
// column, once, and screen listing exactly the sections the columns do.
func checkLayout(l Layout) error {
	placed := map[SectionKey]bool{}
	for _, k := range slices.Concat(l.Main, l.Side) {
		if placed[k] {
			return invalid("layout: %q is placed twice", k)
		}
		placed[k] = true
	}
	seen := map[SectionKey]bool{}
	for _, k := range l.Screen {
		if !placed[k] {
			return invalid("layout.screen: %q isn't in main or side", k)
		}
		if seen[k] {
			return invalid("layout.screen: %q is listed twice", k)
		}
		seen[k] = true
	}
	if len(seen) != len(placed) {
		return invalid("layout.screen must list every section in main and side")
	}
	return nil
}

func normalize(r *Resume) {
	orEmpty(&r.Links)
	orEmpty(&r.Experience)
	orEmpty(&r.Projects)
	orEmpty(&r.Skills)
	orEmpty(&r.Education)
	orEmpty(&r.Layout.Main)
	orEmpty(&r.Layout.Side)
	orEmpty(&r.Layout.Screen)
	for i := range r.Experience {
		orEmpty(&r.Experience[i].Bullets)
	}
	for i := range r.Projects {
		orEmpty(&r.Projects[i].Stack)
		orEmpty(&r.Projects[i].Bullets)
	}
}

func orEmpty[T any](s *[]T) {
	if *s == nil {
		*s = []T{}
	}
}

// Public is the resume as readers see it: draft roles left out.
func Public(r Resume) Resume {
	r.Experience = slices.DeleteFunc(slices.Clone(r.Experience), func(role Role) bool {
		return role.Draft != nil && *role.Draft
	})
	return r
}
