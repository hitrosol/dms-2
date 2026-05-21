package setting

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
)

// Store wraps Repository with an in-memory cache and typed getters.
// MVP uses simple TTL or explicit refresh; horizontal scale → switch to LISTEN/NOTIFY.
type Store struct {
	repo *Repository
	mu   sync.RWMutex
	data map[string]*Setting
}

func NewStore(repo *Repository) *Store {
	return &Store{repo: repo, data: map[string]*Setting{}}
}

func (s *Store) Refresh(ctx context.Context) error {
	all, err := s.repo.List(ctx, "")
	if err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = map[string]*Setting{}
	for _, x := range all {
		s.data[x.Key] = x
	}
	return nil
}

func (s *Store) get(key string) (*Setting, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[key]
	return v, ok
}

func (s *Store) GetString(_ context.Context, key, fallback string) string {
	if v, ok := s.get(key); ok { return v.Value }
	return fallback
}
func (s *Store) GetInt(_ context.Context, key string, fallback int) int {
	if v, ok := s.get(key); ok {
		if i, err := strconv.Atoi(v.Value); err == nil { return i }
	}
	return fallback
}
func (s *Store) GetBool(_ context.Context, key string, fallback bool) bool {
	if v, ok := s.get(key); ok {
		if b, err := strconv.ParseBool(v.Value); err == nil { return b }
	}
	return fallback
}
func (s *Store) GetJSON(_ context.Context, key string, out any) bool {
	v, ok := s.get(key); if !ok { return false }
	return json.Unmarshal([]byte(v.Value), out) == nil
}
