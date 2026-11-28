package storetest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/migrations"
)

// Resume keeps resume_draft and resume_versions in memory.
type Resume struct {
	mu       sync.Mutex
	draft    *store.ResumeDraft
	versions []store.ResumeVersion // oldest first
}

// NewResume returns a Resume seeded as migration 0006 seeds the real one:
// data as draft revision 1 and as version 1. With data nil it is empty, as
// before the migration.
func NewResume(data []byte) *Resume {
	m := &Resume{}
	if data != nil {
		now := time.Now()
		m.draft = &store.ResumeDraft{Data: data, Revision: 1, PublishedRevision: 1, UpdatedAt: now, EditedVia: "seed"}
		m.versions = []store.ResumeVersion{{Version: 1, Data: data, PublishedAt: now, PublishedVia: "seed", PDF: store.ResumePDF{Status: "none"}}}
	}
	return m
}

func (m *Resume) GetResumeDraft(context.Context) (store.ResumeDraft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.draft == nil {
		return store.ResumeDraft{}, store.ErrNotFound
	}
	return *m.draft, nil
}

func (m *Resume) SaveResumeDraft(_ context.Context, data []byte, expected int, via string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.draft == nil || m.draft.Revision != expected {
		return 0, store.ErrConflict
	}
	m.draft.Data, m.draft.EditedVia, m.draft.UpdatedAt = data, via, time.Now()
	m.draft.Revision++
	return m.draft.Revision, nil
}

func (m *Resume) PublishResume(_ context.Context, expected int, via string) (store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.publish(expected, via, 0)
}

func (m *Resume) RestoreResume(_ context.Context, version, expected int, via string) (store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if version < 1 {
		return store.ResumeVersion{}, store.ErrNotFound
	}
	return m.publish(expected, via, version)
}

func (m *Resume) publish(expected int, via string, from int) (store.ResumeVersion, error) {
	if m.draft == nil {
		return store.ResumeVersion{}, store.ErrNotFound
	}
	if m.draft.Revision != expected {
		return store.ResumeVersion{}, store.ErrConflict
	}
	if from == 0 && m.draft.PublishedRevision == m.draft.Revision {
		return store.ResumeVersion{}, store.ErrUnchanged
	}
	data := m.draft.Data
	if from > 0 {
		if from > len(m.versions) {
			return store.ResumeVersion{}, store.ErrNotFound
		}
		data = m.versions[from-1].Data
		m.draft.Data, m.draft.EditedVia, m.draft.UpdatedAt = data, via, time.Now()
		m.draft.Revision++
	}
	v := store.ResumeVersion{Version: len(m.versions) + 1, Data: data, PublishedAt: time.Now(), PublishedVia: via, PDF: store.ResumePDF{Status: "none"}}
	m.versions = append(m.versions, v)
	m.draft.PublishedRevision = m.draft.Revision
	return v, nil
}

func (m *Resume) LatestResume(context.Context) (store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.versions) == 0 {
		return store.ResumeVersion{}, store.ErrNotFound
	}
	return m.versions[len(m.versions)-1], nil
}

func (m *Resume) GetResumeVersion(_ context.Context, version int) (store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if version < 1 || version > len(m.versions) {
		return store.ResumeVersion{}, store.ErrNotFound
	}
	return m.versions[version-1], nil
}

func (m *Resume) ListResumeVersions(context.Context) ([]store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.ResumeVersion, len(m.versions))
	for i, v := range m.versions {
		v.Data = nil
		out[i] = v
	}
	slices.Reverse(out)
	return out, nil
}

func (m *Resume) MarkResumePDFPending(_ context.Context, version int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if version < 1 || version > len(m.versions) {
		return store.ErrNotFound
	}
	m.versions[version-1].PDF.Status, m.versions[version-1].PDF.Error = "pending", ""
	return nil
}

func (m *Resume) SetResumePDF(_ context.Context, version int, pdf store.ResumePDF) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if version < 1 || version > len(m.versions) {
		return store.ErrNotFound
	}
	cur := &m.versions[version-1].PDF
	cur.Status, cur.Error = pdf.Status, pdf.Error
	if pdf.Status == "ready" {
		now := time.Now()
		cur.Key, cur.Pages, cur.GeneratedAt = pdf.Key, pdf.Pages, &now
	}
	return nil
}

func (m *Resume) LatestResumePDF(context.Context) (store.ResumeVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.versions) - 1; i >= 0; i-- {
		if m.versions[i].PDF.Key != "" {
			v := m.versions[i]
			v.Data = nil
			return v, nil
		}
	}
	return store.ResumeVersion{}, store.ErrNotFound
}

// ResumeSeed is the resume migration 0006 seeds the database with: a
// known-good resume for tests (and TestSeedParses proves it is one).
func ResumeSeed() []byte {
	sql, err := migrations.FS.ReadFile("0006_resume.up.sql")
	if err != nil {
		panic(err)
	}
	parts := strings.Split(string(sql), "$resume$")
	if len(parts) != 3 {
		panic("0006_resume.up.sql: want exactly one $resume$…$resume$ literal")
	}
	return []byte(strings.TrimSpace(parts[1]))
}
