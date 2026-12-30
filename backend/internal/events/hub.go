package events

import (
	"sync"
	"time"

	"farmacia-inventario/backend/internal/domain"
)

const (
	EventMedsUpdated        = "meds.updated"
	EventLotesUpdated       = "lotes.updated"
	EventPedidosUpdated     = "pedidos.updated"
	EventRegistrosUpdated   = "registros.updated"
	EventUsuariosUpdated    = "usuarios.updated"
	EventSolicitudesUpdated = "solicitudes.updated"
	EventSolicitudCreated   = "solicitud.created"
	EventAuditUpdated       = "audit.updated"
)

// Event represents a lightweight real-time invalidation/notification message pushed over SSE.
type Event struct {
	Name        string `json:"name"`
	ResourceID  int64  `json:"resource_id,omitempty"`
	Message     string `json:"message,omitempty"`
	Timestamp   string `json:"timestamp"`
	ManagerOnly bool   `json:"-"`
}

// Client represents a single SSE subscriber.
type Client struct {
	Role string
	Ch   chan Event
}

// Hub manages connected SSE clients with non-blocking fan-out and role filtering.
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[*Client]struct{}),
	}
}

func (h *Hub) Subscribe(role string) *Client {
	c := &Client{
		Role: role,
		Ch:   make(chan Event, 16),
	}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	return c
}

func (h *Hub) Unsubscribe(c *Client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.Ch)
	}
	h.mu.Unlock()
}

// Publish sends an event to all eligible subscribers without blocking slow clients.
func (h *Hub) Publish(name string, resourceID int64, managerOnly bool) {
	h.PublishMessage(name, resourceID, "", managerOnly)
}

// PublishMessage sends an event with an optional user-facing message to eligible subscribers.
func (h *Hub) PublishMessage(name string, resourceID int64, message string, managerOnly bool) {
	ev := Event{
		Name:        name,
		ResourceID:  resourceID,
		Message:     message,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		ManagerOnly: managerOnly,
	}
	h.mu.RLock()
	for c := range h.clients {
		if managerOnly && !domain.IsManagerRole(c.Role) {
			continue
		}
		select {
		case c.Ch <- ev:
		default:
			// Drop when client buffer is full; client refreshes on next heartbeat/reconnect.
		}
	}
	h.mu.RUnlock()
}

func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
