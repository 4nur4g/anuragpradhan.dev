// Package storetest has in-memory stand-ins for the store, for tests that
// don't need Postgres. They follow *store.Store's rules for the same calls.
package storetest

import (
	"context"
	"sync"
	"time"

	"anuragpradhan.dev/backend/internal/store"
)

// Secrets keeps oauth_secrets and oauth_clients in memory.
type Secrets struct {
	mu      sync.Mutex
	secrets map[string]store.Secret
	clients map[string]store.Client
}

// NewSecrets returns an empty Secrets.
func NewSecrets() *Secrets {
	return &Secrets{secrets: map[string]store.Secret{}, clients: map[string]store.Client{}}
}

// Len counts stored secrets of a kind.
func (m *Secrets) Len(kind string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, s := range m.secrets {
		if s.Kind == kind {
			n++
		}
	}
	return n
}

// Expire makes every secret of a kind run out.
func (m *Secrets) Expire(kind string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h, s := range m.secrets {
		if s.Kind == kind {
			s.ExpiresAt = time.Now().Add(-time.Second)
			m.secrets[h] = s
		}
	}
}

func (m *Secrets) PutSecret(_ context.Context, hash []byte, sec store.Secret) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[string(hash)] = sec
	return nil
}

func (m *Secrets) get(hash []byte, kind string) (store.Secret, bool) {
	s, ok := m.secrets[string(hash)]
	if !ok || s.Kind != kind || !s.ExpiresAt.After(time.Now()) {
		return store.Secret{}, false
	}
	return s, true
}

func (m *Secrets) GetSecret(_ context.Context, hash []byte, kind string) (store.Secret, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.get(hash, kind)
	if !ok {
		return store.Secret{}, store.ErrNotFound
	}
	return s, nil
}

func (m *Secrets) UseSecret(_ context.Context, hash []byte, kind string) (store.Secret, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.get(hash, kind)
	if !ok {
		return store.Secret{}, store.ErrNotFound
	}
	if s.UsedAt != nil {
		return s, store.ErrSecretUsed
	}
	now := time.Now()
	s.UsedAt = &now
	m.secrets[string(hash)] = s
	return s, nil
}

func (m *Secrets) FinishUpload(_ context.Context, hash []byte, result string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.get(hash, store.SecretUpload)
	if !ok || s.UsedAt != nil {
		return store.ErrSecretUsed
	}
	now := time.Now()
	s.UsedAt, s.Result, s.ExpiresAt = &now, result, now.Add(24*time.Hour)
	m.secrets[string(hash)] = s
	return nil
}

func (m *Secrets) RevokeFamily(_ context.Context, family string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h, s := range m.secrets {
		if family != "" && s.Family == family {
			delete(m.secrets, h)
		}
	}
	return nil
}

func (m *Secrets) PruneSecrets(context.Context) error { return nil }

func (m *Secrets) PutClient(_ context.Context, c store.Client) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clients[c.ID] = c
	return nil
}

func (m *Secrets) GetClient(_ context.Context, id string) (store.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.clients[id]
	if !ok {
		return store.Client{}, store.ErrNotFound
	}
	return c, nil
}
