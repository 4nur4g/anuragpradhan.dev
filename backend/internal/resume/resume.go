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
// When a schema change breaks stored resumes, bump schema_version in the
// schema and upgrade the older shape here, before the generated
// UnmarshalJSON sees it, so old versions still open.
func Parse(data []byte) (Resume, error) {
	var r Resume
	if err := json.Unmarshal(data, &r); err != nil {
		return Resume{}, &InvalidError{Err: err}
	}
	normalize(&r)
	if err := checkLayout(r.Layout); err != nil {
		return Resume{}, err
	}
	return r, nil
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
