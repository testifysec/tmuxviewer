package main

import (
	"bytes"
	"encoding/gob"
	"log"
	"time"

	"github.com/gorilla/websocket"
	"tmuxviewer/shared"
)

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan *shared.Message
	register   chan *Client
	unregister chan *Client
}

func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan *shared.Message),
		register:   make(chan *Client),
		unregister: make(chan *Client),
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			log.Printf("Client connected. Total clients: %d", len(h.clients))

		case client := <-h.unregister:
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
				log.Printf("Client disconnected. Total clients: %d", len(h.clients))
			}

		case message := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(h.clients, client)
				}
			}
		}
	}
}

func (h *Hub) Register(client *Client) {
	h.register <- client
}

func (h *Hub) Unregister(client *Client) {
	h.unregister <- client
}

func (h *Hub) Broadcast(message *shared.Message) {
	h.broadcast <- message
}

type Client struct {
	hub     *Hub
	conn    *websocket.Conn
	send    chan *shared.Message
	encoder *gob.Encoder
	decoder *gob.Decoder
}

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512 * 1024
)

func (c *Client) ReadPump() {
	log.Printf("ReadPump started")
	defer func() {
		log.Printf("ReadPump exiting")
		c.hub.Unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		var msg shared.Message
		decoder := gob.NewDecoder(bytes.NewReader(message))
		if err := decoder.Decode(&msg); err != nil {
			log.Printf("Decode error: %v", err)
			continue
		}

		switch msg.Type {
		case shared.MessageTypeSubscribe:
			log.Printf("Client subscribed to pane: %s", msg.PaneID)
		}
	}
}


func (c *Client) WritePump() {
	log.Printf("WritePump started")
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		log.Printf("WritePump exiting")
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			var buf bytes.Buffer
			encoder := gob.NewEncoder(&buf)
			if err := encoder.Encode(message); err != nil {
				log.Printf("Encode error: %v", err)
				continue
			}

			if err := c.conn.WriteMessage(websocket.BinaryMessage, buf.Bytes()); err != nil {
				log.Printf("WriteMessage error: %v", err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}