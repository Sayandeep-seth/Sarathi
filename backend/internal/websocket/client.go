package websocket

import (
	"context"
	"encoding/json"
	"time"

	ws "github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 50 * time.Second
	maxMessage = 64 * 1024
)

// Client is one connected socket.
type Client struct {
	Hub    *Hub
	Conn   *ws.Conn
	Send   chan []byte

	UserID string
	Role   string
	RideID string
}

type clientMsg struct {
	Action string `json:"action"` // subscribe | unsubscribe
	Topic  string `json:"topic"`
}

// ReadPump handles incoming messages from the app.
// Supports both the simple subscribe/unsubscribe protocol and the richer event protocol.
func (c *Client) ReadPump(ctx context.Context) {
	defer func() {
		c.Hub.Unregister <- c
		c.Conn.Close()
	}()
	c.Conn.SetReadLimit(maxMessage)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		return c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, data, err := c.Conn.ReadMessage()
		if err != nil {
			return
		}

		// First try to parse as the richer event format (Message)
		var msg Message
		if err := json.Unmarshal(data, &msg); err == nil && msg.Event != "" {
			c.handleIncoming(data)
			continue
		}

		// Fall back to simple subscribe/unsubscribe protocol
		var m clientMsg
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch m.Action {
		case "subscribe":
			c.Hub.Register <- c
			c.trySend(mustJSON(map[string]string{"type": "subscribed", "topic": m.Topic}))
		case "unsubscribe":
			c.Hub.Unregister <- c
		}
	}
}

// WritePump forwards hub messages and keeps the connection alive.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.Conn.WriteMessage(ws.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(ws.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(ws.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// trySend never blocks the hub: slow clients drop messages.
func (c *Client) trySend(b []byte) {
	select {
	case c.Send <- b:
	default:
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
