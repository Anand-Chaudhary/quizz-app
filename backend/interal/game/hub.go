package game

import (
	"context"
	"sync"
	"time"
)

type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
	deps  RoomDeps
}

func NewHub(deps RoomDeps) *Hub {
	h := &Hub{rooms: map[string]*Room{}, deps: deps}
	h.deps.OnClosed = h.remove
	return h
}

func (h *Hub) remove(code string) {
	h.mu.Lock()
	delete(h.rooms, code)
	h.mu.Unlock()
}

func (h *Hub) Open(g GameRecord) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.openLocked(g)
}

func (h *Hub) openLocked(g GameRecord) *Room {
	r := NewRoom(g, h.deps)
	h.rooms[g.Code] = r
	return r
}

func (h *Hub) Lookup(code string) (*Room, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.rooms[code]
	return r, ok
}

func (h *Hub) Room(ctx context.Context, code string) (*Room, error) {
	if r, ok := h.Lookup(code); ok {
		return r, nil
	}

	rec, err := h.deps.Store.GetGameByCode(ctx, code)
	if err != nil {
		return nil, err
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if r, ok := h.rooms[code]; ok {
		return r, nil
	}
	return h.openLocked(rec), nil
}

func (h *Hub) Close() {
	h.mu.Lock()
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()
	for _, r := range rooms {
		r.Shutdown()
	}
	deadline := time.After(5 * time.Second)

	for _, r := range rooms {
		select {
		case <-r.Done():
		case <-deadline:
			return
		}
	}
}
