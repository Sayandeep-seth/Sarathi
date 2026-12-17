// Package websocket delivers realtime trip, location, offer and order events.
// Every API pod runs a Hub that PSUBSCRIBEs to "sr:ch:*" in Redis, so an event
// published by any pod (or the worker) reaches sockets connected to any pod.
package websocket

import (
	"context"
	"log/slog"
	"net/http"
	"sync"

	ws "github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/sarathi/sarathi/backend/internal/cache"
)

type Hub struct {
	rdb        *redis.Client
	instanceID string
	log        *slog.Logger
	upgrader   ws.Upgrader

	mu       sync.RWMutex
	topics   map[string]map[*Client]struct{}
	subs     map[*Client]map[string]struct{}
	Clients  map[*Client]bool
	Rooms    map[string]*Room

	Register   chan *Client
	Unregister chan *Client
	Broadcast  chan []byte
}

func NewHub(rdb *redis.Client, instanceID string, log *slog.Logger) *Hub {
	return &Hub{
		rdb: rdb, instanceID: instanceID, log: log,
		upgrader: ws.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024, CheckOrigin: func(*http.Request) bool { return true }},
		topics:   map[string]map[*Client]struct{}{},
		subs:     map[*Client]map[string]struct{}{},
		Clients:  make(map[*Client]bool),
		Rooms:    make(map[string]*Room),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		Broadcast:  make(chan []byte),
	}
}

// Run fans Redis pub/sub messages out to local sockets until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	ps := h.rdb.PSubscribe(ctx, cache.ChannelPrefix+"*")
	defer ps.Close()
	ch := ps.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			topic := TopicOf(msg.Channel)
			h.mu.RLock()
			for c := range h.topics[topic] {
				c.trySend([]byte(msg.Payload))
			}
			h.mu.RUnlock()
		}
	}
}

// SendToRoom sends a message to all clients in a room.
func (h *Hub) SendToRoom(roomID string, message []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if room, ok := h.Rooms[roomID]; ok {
		for client := range room.Clients {
			client.trySend(message)
		}
	}
}

// SendToUser sends a message to a specific user by userID.
func (h *Hub) SendToUser(userID string, message []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.Clients {
		if client.UserID == userID {
			client.trySend(message)
		}
	}
}