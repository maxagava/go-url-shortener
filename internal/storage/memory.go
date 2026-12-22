package storage

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"sync"
)

type Link struct {
	ID          string
	OriginalURL string
}

type Memory struct {
	mu        sync.RWMutex
	links     map[string]string
	userLinks map[string][]Link
}

func NewMemory() *Memory {
	return &Memory{
		links:     make(map[string]string),
		userLinks: make(map[string][]Link),
	}
}

func (m *Memory) Save(userID, originalURL string) (string, error) {
	for {
		var randomID [6]byte
		if _, err := rand.Read(randomID[:]); err != nil {
			return "", fmt.Errorf("generate short ID: %w", err)
		}
		id := base64.RawURLEncoding.EncodeToString(randomID[:])

		m.mu.Lock()
		if _, exists := m.links[id]; exists {
			m.mu.Unlock()
			continue
		}
		m.links[id] = originalURL
		m.userLinks[userID] = append(m.userLinks[userID], Link{ID: id, OriginalURL: originalURL})
		m.mu.Unlock()
		return id, nil
	}
}

func (m *Memory) Lookup(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	originalURL, found := m.links[id]
	return originalURL, found
}

func (m *Memory) UserLinks(userID string) []Link {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Link(nil), m.userLinks[userID]...)
}
