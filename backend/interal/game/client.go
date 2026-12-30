package game

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait = 10 * time.Second
	pongWait  = 60 * time.Second
	pingPeriod = 25 * time.Second
	maxMessageBytes = 4096
	sendBuffer = 32
)

type Client struct {
	userID string
	name string
	host bool
	conn *websocket.Conn
	send chan []byte

	closeOnce sync.Once
}

func NewClient(conn *websocket.Conn, userID, name string) *Client {
	return &Client{
		userID: userID,
		name: name,
		conn: conn,
		send: make(chan []byte, sendBuffer),
	}
}

func (c *Client) closeSend(){
	c.closeOnce.Do(func() {
		close(c.send)
	})
}

func (c *Client) ReadPump(room *Room) {
	defer room.Leave(c)

	c.conn.SetReadLimit(maxMessageBytes)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}

		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))

		var m ClientMessage
		if err := json.Unmarshal(data, &m); err != nil {
			m = ClientMessage{Type: "invalid"}
		}

		room.Message(c, m)
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}