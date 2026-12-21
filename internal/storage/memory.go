package storage

import (
	"errors"
	"strconv"
	"sync"
)

type Link struct {
	ID          string
	OriginalURL string
}

type Memory struct {
	mu       sync.RWMutex
	nextID   uint64
	byID     map[string]string
	byUserID map[string][]Link
}

func New() *Memory {
	return &Memory{
		byID:     make(map[string]string),
		byUserID: make(map[string][]Link),
	}
}

func (m *Memory) Save(userID, originalURL string) (Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.nextID == ^uint64(0) {
		return Link{}, errors.New("short link ID space exhausted")
	}
	m.nextID++
	link := Link{ID: strconv.FormatUint(m.nextID, 36), OriginalURL: originalURL}
	m.byID[link.ID] = link.OriginalURL
	m.byUserID[userID] = append(m.byUserID[userID], link)
	return link, nil
}

func (m *Memory) Find(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	originalURL, ok := m.byID[id]
	return originalURL, ok
}

func (m *Memory) UserLinks(userID string) []Link {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return append([]Link(nil), m.byUserID[userID]...)
}
