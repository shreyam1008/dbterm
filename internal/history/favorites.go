package history

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/shreyam1008/dbterm/internal/persist"
)

// Keep explicit saves separate from the rotating history. Older clients
// rewriting history.json cannot accidentally discard saved SQL.
func (m *Manager) favoritesPath() string {
	return filepath.Join(filepath.Dir(m.path), "favorites.json")
}

// Favorites returns the most recent saves first, even across terminal sessions.
func (m *Manager) Favorites(key string) ([]Entry, error) {
	var saved fileState
	if err := persist.LoadJSON(m.favoritesPath(), &saved); err != nil {
		return nil, err
	}
	return saved.Connections[key], nil
}

func (m *Manager) ToggleFavorite(key, query string) (bool, error) {
	if key == "" || strings.TrimSpace(query) == "" {
		return false, errors.New("a connection and SQL draft are required")
	}
	path := m.favoritesPath()
	unlock, err := persist.LockConfigFile(path)
	if err != nil {
		return false, err
	}
	defer unlock()
	var saved fileState
	if err := persist.LoadJSON(path, &saved); err != nil {
		return false, err
	}
	if saved.Connections == nil {
		saved.Connections = make(map[string][]Entry)
	}
	entries := saved.Connections[key]
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.SQL == query })
	if i >= 0 {
		entries = slices.Delete(entries, i, i+1)
	} else {
		const limit = 50
		if len(entries) >= limit {
			return false, fmt.Errorf("this connection has %d favorites; remove one first", limit)
		}
		if len(query) > 64<<10 {
			return false, errors.New("favorites are limited to 64 KiB per draft")
		}
		entries = append([]Entry{{SQL: query, Timestamp: time.Now().UTC()}}, entries...)
	}
	saved.Connections[key] = entries
	if err := persist.SaveJSON(path, saved); err != nil {
		return false, err
	}
	return i < 0, nil
}
