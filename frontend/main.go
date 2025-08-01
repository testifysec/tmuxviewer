//go:build js && wasm

package main

import (
	"fmt"
	"syscall/js"
	_ "tmuxviewer/shared" // Import for gob registration side effects
)

func main() {
	fmt.Println("TMux Viewer WASM starting...")
	
	app := NewApp()
	app.Start()
	
	select {}
}

type App struct {
	doc        js.Value
	window     js.Value
	appElement js.Value
	client     *WebSocketClient
	ui         *UI
	renderer   *Renderer
}

func NewApp() *App {
	return &App{
		doc:    js.Global().Get("document"),
		window: js.Global().Get("window"),
	}
}

func (a *App) Start() {
	a.appElement = a.doc.Call("getElementById", "app")
	a.appElement.Set("innerHTML", "")
	
	a.ui = NewUI(a.doc, a.appElement)
	a.renderer = NewRenderer()
	a.client = NewWebSocketClient(a.getWebSocketURL())
	
	// Pass client reference to UI
	a.ui.SetClient(a.client)
	
	// Check for session in URL params
	urlParams := a.window.Get("URLSearchParams").New(a.window.Get("location").Get("search"))
	if urlParams.Call("has", "session").Bool() {
		sessionID := urlParams.Call("get", "session").String()
		a.ui.SetRequestedSession(sessionID)
	}
	
	// Listen for URL changes
	a.window.Call("addEventListener", "popstate", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		urlParams := a.window.Get("URLSearchParams").New(a.window.Get("location").Get("search"))
		if urlParams.Call("has", "session").Bool() {
			sessionID := urlParams.Call("get", "session").String()
			a.ui.SetActiveSessionByID(sessionID)
		}
		return nil
	}))
	
	a.client.OnMessage = a.handleMessage
	a.client.OnConnect = func() {
		fmt.Println("Connected to server")
		a.ui.SetStatus("Connected")
	}
	a.client.OnDisconnect = func() {
		fmt.Println("Disconnected from server")
		a.ui.SetStatus("Disconnected")
	}
	
	if err := a.client.Connect(); err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		a.ui.SetStatus("Connection failed")
	}
}

func (a *App) getWebSocketURL() string {
	location := a.window.Get("location")
	protocol := location.Get("protocol").String()
	hostname := location.Get("hostname").String()
	port := location.Get("port").String()
	
	wsProtocol := "ws:"
	if protocol == "https:" {
		wsProtocol = "wss:"
	}
	
	if port != "" {
		return fmt.Sprintf("%s//%s:%s/ws", wsProtocol, hostname, port)
	}
	return fmt.Sprintf("%s//%s/ws", wsProtocol, hostname)
}

func (a *App) handleMessage(msgType string, data interface{}) {
	fmt.Printf("handleMessage called with type: %s, data type: %T\n", msgType, data)
	js.Global().Get("console").Call("log", fmt.Sprintf("[App] handleMessage: %s, data type: %T", msgType, data))
	
	switch msgType {
	case "SessionList":
		fmt.Println("Received session list")
		js.Global().Get("console").Call("log", "[App] Processing SessionList")
		a.ui.UpdateSessions(data)
	case "PaneUpdate":
		fmt.Println("Received pane update")
		js.Global().Get("console").Call("log", "[App] Processing PaneUpdate")
		a.ui.UpdatePane(data)
	case "LoadingStatus":
		fmt.Println("Received loading status")
		js.Global().Get("console").Call("log", "[App] Processing LoadingStatus")
		a.ui.UpdateLoadingStatus(data)
	case "TmuxStatus":
		fmt.Println("Received tmux status")
		js.Global().Get("console").Call("log", "[App] Processing TmuxStatus")
		a.ui.UpdateTmuxStatus(data)
	case "Error":
		fmt.Printf("Error: %v\n", data)
		js.Global().Get("console").Call("error", fmt.Sprintf("[App] Error: %v", data))
	}
}