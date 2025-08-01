//go:build js && wasm

package main

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"syscall/js"
	"tmuxviewer/shared"
	"tmuxviewer/tmux"
)

func init() {
	// Register types that will be received from backend
	gob.Register(&tmux.PaneContentUpdate{})
}

type WebSocketClient struct {
	url          string
	ws           js.Value
	OnMessage    func(msgType string, data interface{})
	OnConnect    func()
	OnDisconnect func()
}

func NewWebSocketClient(url string) *WebSocketClient {
	return &WebSocketClient{
		url: url,
	}
}

func (c *WebSocketClient) Connect() error {
	ws := js.Global().Get("WebSocket").New(c.url)
	c.ws = ws
	
	ws.Set("binaryType", "arraybuffer")
	
	ws.Set("onopen", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if c.OnConnect != nil {
			c.OnConnect()
		}
		return nil
	}))
	
	ws.Set("onclose", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if c.OnDisconnect != nil {
			c.OnDisconnect()
		}
		return nil
	}))
	
	ws.Set("onerror", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		fmt.Println("WebSocket error")
		return nil
	}))
	
	ws.Set("onmessage", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		event := args[0]
		data := event.Get("data")
		
		arrayBuffer := data
		uint8Array := js.Global().Get("Uint8Array").New(arrayBuffer)
		length := uint8Array.Get("length").Int()
		
		goBytes := make([]byte, length)
		js.CopyBytesToGo(goBytes, uint8Array)
		
		var msg shared.Message
		decoder := gob.NewDecoder(bytes.NewReader(goBytes))
		if err := decoder.Decode(&msg); err != nil {
			fmt.Printf("Failed to decode message: %v\n", err)
			return nil
		}
		
		js.Global().Get("console").Call("log", fmt.Sprintf("[WS] Received message type: %v, data type: %T", msg.Type, msg.Data))
		c.handleMessage(msg)
		return nil
	}))
	
	return nil
}

func (c *WebSocketClient) handleMessage(msg shared.Message) {
	fmt.Printf("WebSocket handleMessage: Type=%v, Data type=%T\n", msg.Type, msg.Data)
	
	var msgType string
	switch msg.Type {
	case shared.MessageTypeSessionList:
		msgType = "SessionList"
	case shared.MessageTypePaneUpdate:
		msgType = "PaneUpdate"
	case shared.MessageTypeError:
		msgType = "Error"
	case shared.MessageTypeLoadingStatus:
		msgType = "LoadingStatus"
	case shared.MessageTypeTmuxStatus:
		msgType = "TmuxStatus"
	default:
		fmt.Printf("Unknown message type: %v\n", msg.Type)
		return
	}
	
	if c.OnMessage != nil {
		c.OnMessage(msgType, msg.Data)
	}
}

func (c *WebSocketClient) Send(msg *shared.Message) error {
	if c.ws.IsUndefined() || c.ws.IsNull() {
		return fmt.Errorf("websocket not connected")
	}
	
	var buf bytes.Buffer
	encoder := gob.NewEncoder(&buf)
	if err := encoder.Encode(msg); err != nil {
		return err
	}
	
	uint8Array := js.Global().Get("Uint8Array").New(len(buf.Bytes()))
	js.CopyBytesToJS(uint8Array, buf.Bytes())
	
	c.ws.Call("send", uint8Array.Get("buffer"))
	return nil
}

func (c *WebSocketClient) Close() {
	if !c.ws.IsUndefined() && !c.ws.IsNull() {
		c.ws.Call("close")
	}
}