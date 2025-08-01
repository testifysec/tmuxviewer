//go:build js && wasm

package main

import (
	"fmt"
	"math"
	"strings"
	"syscall/js"
	"time"
	"tmuxviewer/frontend/terminal"
	"tmuxviewer/shared"
	"tmuxviewer/tmux"
)

type UI struct {
	doc              js.Value
	appElement       js.Value
	sidebar          js.Value
	toolbar          js.Value
	tabsContainer    js.Value
	viewContainer    js.Value
	statusBar        js.Value
	mainContent      js.Value
	loadingOverlay   js.Value
	loadingBar       js.Value
	loadingText      js.Value
	terminals        map[string]*terminal.DOMRenderer
	sessions         map[string]*shared.Session
	sessionOrder     []string                   // Order of sessions by activity
	sessionActivity  map[string]time.Time      // Last activity time
	paneContents     map[string][]string        // Store pane content
	lineMetadata     map[string][]*shared.LineMetadata // Line metadata for filtering
	activeSessionID  string
	selectedWindows  map[string]bool  // Selected windows for multi-view
	requestedSession string  // Session requested via URL
	viewMode         string // "tab", "grid", "multi", "auto"
	layoutMode       string // "grid", "horizontal", "vertical", "auto"
	searchTerm       string  // Current search term
	processFilter    string  // Process filter term
	loadingPanes     map[string]bool // Track which panes are loading
	totalPanes       int
	loadedPanes      int
	scrollLocked     bool    // Whether to keep scroll at bottom
	scrollLockButton js.Value // Scroll lock button reference
	tmuxStatusBar    js.Value // TMux status indicator
	client           *WebSocketClient // WebSocket client reference
}

func NewUI(doc, appElement js.Value) *UI {
	ui := &UI{
		doc:        doc,
		appElement: appElement,
		terminals:       make(map[string]*terminal.DOMRenderer),
		sessions:        make(map[string]*shared.Session),
		sessionOrder:    make([]string, 0),
		sessionActivity: make(map[string]time.Time),
		paneContents:    make(map[string][]string),
		lineMetadata:    make(map[string][]*shared.LineMetadata),
		selectedWindows: make(map[string]bool),
		loadingPanes:    make(map[string]bool),
		viewMode:        "tab",
		layoutMode:      "auto",
		scrollLocked:    false,
	}
	
	ui.createLayout()
	
	// Periodically update tabs to refresh activity indicators
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ui.renderTabs()
		}
	}()
	
	return ui
}

func (ui *UI) createLayout() {
	// Create sidebar
	ui.sidebar = ui.createElement("div", "sidebar")
	ui.tabsContainer = ui.createElement("div", "tabs")
	ui.sidebar.Call("appendChild", ui.tabsContainer)
	
	// Add event delegation for checkbox changes
	ui.sidebar.Call("addEventListener", "change", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if len(args) == 0 {
			return nil
		}
		
		event := args[0]
		target := event.Get("target")
		
		if target.Get("type").String() == "checkbox" {
			windowKey := target.Get("id").String()
			checked := target.Get("checked").Bool()
			
			if checked {
				ui.selectedWindows[windowKey] = true
			} else {
				delete(ui.selectedWindows, windowKey)
			}
			
			// Re-render view if in multi-view mode
			if ui.viewMode == "multi" {
				ui.renderView()
			}
		}
		
		return nil
	}))
	
	// Create main content area
	ui.mainContent = ui.createElement("div", "main-content")
	
	// Create toolbar
	ui.toolbar = ui.createElement("div", "toolbar")
	
	// Add tmux status indicator
	ui.tmuxStatusBar = ui.createElement("div", "tmux-status")
	ui.tmuxStatusBar.Set("textContent", "TMux: Checking...")
	ui.toolbar.Call("appendChild", ui.tmuxStatusBar)
	
	// Add search box
	searchBox := ui.createElement("div", "search-box")
	searchInput := ui.createElement("input", "search-input")
	searchInput.Set("type", "text")
	searchInput.Set("placeholder", "Search...")
	searchInput.Call("addEventListener", "input", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.performSearch(searchInput.Get("value").String())
		return nil
	}))
	searchBox.Call("appendChild", searchInput)
	ui.toolbar.Call("appendChild", searchBox)
	
	// Add process filter
	processBox := ui.createElement("div", "process-box")
	processInput := ui.createElement("input", "process-input")
	processInput.Set("type", "text")
	processInput.Set("placeholder", "Filter by process...")
	processInput.Call("addEventListener", "input", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.filterByProcess(processInput.Get("value").String())
		return nil
	}))
	processBox.Call("appendChild", processInput)
	ui.toolbar.Call("appendChild", processBox)
	
	viewSwitcher := ui.createElement("div", "view-switcher")
	
	tabButton := ui.createElement("button", "view-button active")
	tabButton.Set("textContent", "Tab View")
	tabButton.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.setViewMode("tab")
		return nil
	}))
	
	gridButton := ui.createElement("button", "view-button")
	gridButton.Set("textContent", "Grid View")
	gridButton.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.setViewMode("grid")
		return nil
	}))
	
	multiButton := ui.createElement("button", "view-button")
	multiButton.Set("textContent", "Multi View")
	multiButton.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.setViewMode("multi")
		return nil
	}))
	
	viewSwitcher.Call("appendChild", tabButton)
	viewSwitcher.Call("appendChild", gridButton)
	viewSwitcher.Call("appendChild", multiButton)
	ui.toolbar.Call("appendChild", viewSwitcher)
	
	// Add layout mode selector for multi-view
	layoutSelector := ui.createElement("div", "layout-selector")
	layoutSelector.Get("style").Set("display", "none") // Hidden by default
	
	layoutLabel := ui.createElement("span", "layout-label")
	layoutLabel.Set("textContent", "Layout:")
	layoutSelector.Call("appendChild", layoutLabel)
	
	layoutSelect := ui.createElement("select", "layout-select")
	layouts := []struct {
		value string
		text  string
	}{
		{"auto", "Auto"},
		{"grid", "Grid"},
		{"horizontal", "Horizontal"},
		{"vertical", "Vertical"},
	}
	
	for _, layout := range layouts {
		option := ui.createElement("option", "")
		option.Set("value", layout.value)
		option.Set("textContent", layout.text)
		if layout.value == ui.layoutMode {
			option.Set("selected", true)
		}
		layoutSelect.Call("appendChild", option)
	}
	
	layoutSelect.Set("onchange", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.layoutMode = layoutSelect.Get("value").String()
		if ui.viewMode == "multi" {
			ui.renderView()
		}
		return nil
	}))
	
	layoutSelector.Call("appendChild", layoutSelect)
	ui.toolbar.Call("appendChild", layoutSelector)
	
	// Add scroll lock button
	ui.scrollLockButton = ui.createElement("button", "scroll-lock-button")
	ui.scrollLockButton.Set("textContent", "🔓 Scroll")
	ui.scrollLockButton.Set("title", "Click to lock scroll to bottom")
	ui.scrollLockButton.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ui.toggleScrollLock()
		return nil
	}))
	ui.toolbar.Call("appendChild", ui.scrollLockButton)
	
	// Create terminal container and status bar
	ui.viewContainer = ui.createElement("div", "terminal-container")
	ui.statusBar = ui.createElement("div", "status-bar")
	
	// Assemble main content
	ui.mainContent.Call("appendChild", ui.toolbar)
	ui.mainContent.Call("appendChild", ui.viewContainer)
	ui.mainContent.Call("appendChild", ui.statusBar)
	
	// Add to app
	ui.appElement.Call("appendChild", ui.sidebar)
	ui.appElement.Call("appendChild", ui.mainContent)
	
	// Create loading overlay
	ui.createLoadingOverlay()
	
	ui.SetStatus("Initializing...")
}

func (ui *UI) createElement(tag, className string) js.Value {
	elem := ui.doc.Call("createElement", tag)
	if className != "" {
		elem.Set("className", className)
	}
	return elem
}

func (ui *UI) updateStatusBar(pane *shared.Pane) {
	if ui.statusBar.IsNull() || ui.statusBar.IsUndefined() {
		return
	}
	
	// Clear existing content
	ui.statusBar.Set("innerHTML", "")
	
	// Left side - process info
	leftInfo := ui.createElement("div", "status-left")
	
	// Truncate command if too long
	cmdDisplay := pane.CurrentCommand
	if len(cmdDisplay) > 80 {
		cmdDisplay = cmdDisplay[:77] + "..."
	}
	
	processText := fmt.Sprintf("PID: %d | %s", pane.PID, cmdDisplay)
	leftInfo.Set("textContent", processText)
	
	// Add tooltip with full info
	leftInfo.Set("title", fmt.Sprintf("Full command: %s\nPath: %s", 
		pane.CurrentCommand, pane.CurrentPath))
	
	// Right side - pane info
	rightInfo := ui.createElement("div", "status-right")
	rightInfo.Set("textContent", fmt.Sprintf("Pane: %s", pane.ID))
	
	ui.statusBar.Call("appendChild", leftInfo)
	ui.statusBar.Call("appendChild", rightInfo)
}

func (ui *UI) SetStatus(status string) {
	ui.statusBar.Set("textContent", status)
}

func (ui *UI) toggleScrollLock() {
	ui.scrollLocked = !ui.scrollLocked
	
	if ui.scrollLocked {
		ui.scrollLockButton.Set("textContent", "🔒 Locked")
		ui.scrollLockButton.Set("title", "Click to unlock scroll")
		ui.scrollLockButton.Get("classList").Call("add", "locked")
		
		// Scroll all visible terminals to bottom
		for _, renderer := range ui.terminals {
			renderer.ScrollToBottom()
		}
	} else {
		ui.scrollLockButton.Set("textContent", "🔓 Scroll")
		ui.scrollLockButton.Set("title", "Click to lock scroll to bottom")
		ui.scrollLockButton.Get("classList").Call("remove", "locked")
	}
}

func (ui *UI) createLoadingOverlay() {
	// Create overlay
	ui.loadingOverlay = ui.createElement("div", "loading-overlay")
	ui.loadingOverlay.Get("style").Set("display", "none")
	
	// Loading container
	loadingContainer := ui.createElement("div", "loading-container")
	
	// Loading title
	title := ui.createElement("div", "loading-title")
	title.Set("textContent", "Loading Historical Data")
	loadingContainer.Call("appendChild", title)
	
	// Progress bar container
	progressContainer := ui.createElement("div", "progress-container")
	
	// Progress bar
	ui.loadingBar = ui.createElement("div", "progress-bar")
	ui.loadingBar.Get("style").Set("width", "0%")
	progressContainer.Call("appendChild", ui.loadingBar)
	
	// Progress text
	ui.loadingText = ui.createElement("div", "loading-text")
	ui.loadingText.Set("textContent", "Loading panes...")
	
	loadingContainer.Call("appendChild", progressContainer)
	loadingContainer.Call("appendChild", ui.loadingText)
	
	ui.loadingOverlay.Call("appendChild", loadingContainer)
	ui.doc.Get("body").Call("appendChild", ui.loadingOverlay)
}

func (ui *UI) showLoading() {
	if !ui.loadingOverlay.IsNull() && !ui.loadingOverlay.IsUndefined() {
		ui.loadingOverlay.Get("style").Set("display", "flex")
	}
}

func (ui *UI) hideLoading() {
	if !ui.loadingOverlay.IsNull() && !ui.loadingOverlay.IsUndefined() {
		ui.loadingOverlay.Get("style").Set("display", "none")
	}
}

func (ui *UI) updateLoadingProgress(percent int, text string) {
	if ui.loadingBar.IsNull() || ui.loadingBar.IsUndefined() {
		return
	}
	
	ui.loadingBar.Get("style").Set("width", fmt.Sprintf("%d%%", percent))
	
	if ui.loadingText.Truthy() && text != "" {
		ui.loadingText.Set("textContent", text)
	}
}

func (ui *UI) UpdateLoadingStatus(data interface{}) {
	status, ok := data.(*shared.LoadingStatus)
	if !ok {
		fmt.Printf("Invalid loading status data type: %T\n", data)
		return
	}
	
	if status.IsLoading {
		ui.showLoading()
		ui.updateLoadingProgress(status.Progress, status.Message)
	} else {
		// Hide loading after a short delay to ensure user sees completion
		js.Global().Call("setTimeout", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			ui.hideLoading()
			return nil
		}), 500)
	}
}

func (ui *UI) UpdateTmuxStatus(data interface{}) {
	status, ok := data.(*shared.TmuxStatus)
	if !ok {
		fmt.Printf("Invalid tmux status data type: %T\n", data)
		return
	}
	
	if ui.tmuxStatusBar.IsNull() || ui.tmuxStatusBar.IsUndefined() {
		return
	}
	
	if status.IsRunning {
		ui.tmuxStatusBar.Set("textContent", "TMux: Connected")
		ui.tmuxStatusBar.Get("classList").Call("remove", "disconnected")
		ui.tmuxStatusBar.Get("classList").Call("add", "connected")
	} else {
		ui.tmuxStatusBar.Set("textContent", "TMux: Not Running")
		ui.tmuxStatusBar.Get("classList").Call("remove", "connected")
		ui.tmuxStatusBar.Get("classList").Call("add", "disconnected")
		
		// Show a more prominent warning
		if ui.viewContainer.Truthy() {
			warningDiv := ui.createElement("div", "tmux-warning")
			warningDiv.Set("innerHTML", `
				<div style="text-align: center; padding: 50px; color: #ff6b6b;">
					<h2>TMux Server Not Running</h2>
					<p>The TMux server is not available. Please start TMux to view sessions.</p>
					<p style="margin-top: 20px; color: #999;">Sessions will appear automatically when TMux is running.</p>
				</div>
			`)
			ui.viewContainer.Set("innerHTML", "")
			ui.viewContainer.Call("appendChild", warningDiv)
		}
	}
}

func (ui *UI) UpdateSessions(data interface{}) {
	fmt.Printf("UpdateSessions received data type: %T\n", data)
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] UpdateSessions data type: %T", data))
	
	sessions, ok := data.(map[string]*shared.Session)
	if !ok {
		fmt.Printf("Invalid session data, expected map[string]*shared.Session, got %T\n", data)
		js.Global().Get("console").Call("error", fmt.Sprintf("[UI] Invalid session data type: %T", data))
		return
	}
	
	fmt.Printf("UpdateSessions: Processing %d sessions\n", len(sessions))
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] Processing %d sessions", len(sessions)))
	
	ui.sessions = sessions
	
	// Add new sessions to order
	for id := range sessions {
		found := false
		for _, existingID := range ui.sessionOrder {
			if existingID == id {
				found = true
				break
			}
		}
		if !found {
			ui.sessionOrder = append(ui.sessionOrder, id)
			ui.sessionActivity[id] = time.Now()
		}
	}
	
	// Remove deleted sessions from order
	newOrder := make([]string, 0)
	for _, id := range ui.sessionOrder {
		if _, exists := sessions[id]; exists {
			newOrder = append(newOrder, id)
		} else {
			delete(ui.sessionActivity, id)
		}
	}
	ui.sessionOrder = newOrder
	
	ui.renderTabs()
	
	// Check if we have a requested session
	if ui.requestedSession != "" {
		if _, exists := ui.sessions[ui.requestedSession]; exists {
			ui.setActiveSession(ui.requestedSession)
			ui.requestedSession = "" // Clear after using
		}
	} else if ui.activeSessionID == "" && len(ui.sessionOrder) > 0 && ui.viewMode != "multi" {
		// Only auto-set active session if not in multi-view mode
		ui.setActiveSession(ui.sessionOrder[0])
	}
	
	// Don't re-render view if we're in multi-view mode with selections
	if ui.viewMode == "multi" && len(ui.selectedWindows) > 0 {
		// Just update the content, don't re-render the entire view
		return
	}
}

func (ui *UI) renderTabs() {
	ui.tabsContainer.Set("innerHTML", "")
	
	// Create display order - active session first, then maintain original order
	displayOrder := make([]string, 0, len(ui.sessionOrder))
	
	// Add active session first if it exists
	if ui.activeSessionID != "" {
		for _, id := range ui.sessionOrder {
			if id == ui.activeSessionID {
				displayOrder = append(displayOrder, id)
				break
			}
		}
	}
	
	// Add remaining sessions in their original order
	for _, sessionID := range ui.sessionOrder {
		if sessionID != ui.activeSessionID {
			displayOrder = append(displayOrder, sessionID)
		}
	}
	
	for _, sessionID := range displayOrder {
		session, exists := ui.sessions[sessionID]
		if !exists {
			continue
		}
		
		var tab js.Value
		
		// Different rendering for multi-view mode
		if ui.viewMode == "multi" {
			// Simple container for multi-view
			tab = ui.createElement("div", "multi-session")
		} else {
			// Regular tab for other modes
			tab = ui.createElement("div", "tab session-tab")
			if sessionID == ui.activeSessionID {
				tab.Get("classList").Call("add", "active")
			}
			
			sessionHeader := ui.createElement("div", "session-header")
			
			// Create tab content with name and activity indicator
			nameSpan := ui.createElement("span", "tab-name")
			nameSpan.Set("textContent", session.Name)
			
			activityDot := ui.createElement("div", "tab-activity")
		
			// Calculate activity fade based on time elapsed
			timeSince := time.Since(ui.sessionActivity[sessionID])
			if timeSince < 3*time.Minute {
				// Calculate opacity from 1.0 (full green) to 0.3 (faded) over 3 minutes
				opacity := 1.0 - (timeSince.Seconds() / (3 * 60)) * 0.7
				if opacity < 0.3 {
					opacity = 0.3
				}
				
				activityDot.Get("classList").Call("add", "active")
				activityDot.Get("style").Set("opacity", fmt.Sprintf("%.2f", opacity))
				
				// Also fade from green to gray
				// Green (#0f0) to Gray (#666)
				greenValue := int(255 * opacity)
				grayValue := int(102 + (153 * (1 - opacity))) // 102 is #666 in decimal
				color := fmt.Sprintf("rgb(%d, %d, %d)", grayValue, greenValue, grayValue)
				activityDot.Get("style").Set("backgroundColor", color)
			}
			
			sessionHeader.Call("appendChild", nameSpan)
			sessionHeader.Call("appendChild", activityDot)
			
			// Simple click handler
			(func(id string) {
				sessionHeader.Set("onclick", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
					ui.setActiveSession(id)
					return nil
				}))
			})(sessionID)
			
			tab.Call("appendChild", sessionHeader)
		}
		
		// Add simple window list for multi-view mode
		if ui.viewMode == "multi" {
			// Session name in header
			sessionLabel := ui.createElement("div", "session-label")
			sessionLabel.Set("textContent", session.Name)
			tab.Call("appendChild", sessionLabel)
			
			windowList := ui.createElement("div", "window-list")
			
			for _, window := range session.Windows {
				windowItem := ui.createElement("div", "window-item")
				
				// Create unique key for this window
				windowKey := fmt.Sprintf("%s:%s", sessionID, window.ID)
				
				// Checkbox
				checkbox := ui.createElement("input", "")
				checkbox.Set("type", "checkbox")
				checkbox.Set("id", windowKey)
				checkbox.Set("checked", ui.selectedWindows[windowKey])
				
				// Label
				label := ui.createElement("label", "")
				label.Set("for", windowKey)
				label.Set("textContent", fmt.Sprintf("%s (%d panes)", window.Name, len(window.Panes)))
				
				windowItem.Call("appendChild", checkbox)
				windowItem.Call("appendChild", label)
				windowList.Call("appendChild", windowItem)
			}
			
			tab.Call("appendChild", windowList)
		}
		
		ui.tabsContainer.Call("appendChild", tab)
	}
}

func (ui *UI) setActiveSession(sessionID string) {
	ui.activeSessionID = sessionID
	ui.renderTabs()
	
	// Only render view if not in multi-view mode
	if ui.viewMode != "multi" {
		ui.renderView()
	}
	
	// Update URL
	url := js.Global().Get("URL").New(js.Global().Get("location").Get("href"))
	url.Get("searchParams").Call("set", "session", sessionID)
	js.Global().Get("history").Call("pushState", nil, "", url.Get("href"))
}

func (ui *UI) toggleSessionExpansion(sessionName string) {
	ui.addDebugMessage(fmt.Sprintf("toggleSessionExpansion: %s", sessionName))
	
	tabs := ui.tabsContainer.Call("querySelectorAll", ".session-tab")
	for i := 0; i < tabs.Length(); i++ {
		tab := tabs.Index(i)
		header := tab.Call("querySelector", ".session-header")
		if header.IsNull() || header.IsUndefined() {
			continue
		}
		
		nameSpan := header.Call("querySelector", ".tab-name")
		if nameSpan.IsNull() || nameSpan.IsUndefined() {
			continue
		}
		
		if nameSpan.Get("textContent").String() != sessionName {
			continue
		}
		
		// Found the right tab
		windowList := tab.Call("querySelector", ".window-list")
		arrow := header.Call("querySelector", ".expand-arrow")
		
		if !windowList.IsNull() && !windowList.IsUndefined() && 
		   !arrow.IsNull() && !arrow.IsUndefined() {
			currentDisplay := windowList.Get("style").Get("display").String()
			if currentDisplay == "none" || currentDisplay == "" {
				windowList.Get("style").Set("display", "block")
				arrow.Set("textContent", "▼")
				tab.Get("classList").Call("add", "expanded")
			} else {
				windowList.Get("style").Set("display", "none")
				arrow.Set("textContent", "▶")
				tab.Get("classList").Call("remove", "expanded")
			}
		}
		break
	}
}

func (ui *UI) SetRequestedSession(sessionID string) {
	ui.requestedSession = sessionID
}

func (ui *UI) SetActiveSessionByID(sessionID string) {
	// Check if session exists
	if _, exists := ui.sessions[sessionID]; exists {
		ui.setActiveSession(sessionID)
	}
}

func (ui *UI) setViewMode(mode string) {
	ui.viewMode = mode
	
	buttons := ui.toolbar.Call("querySelectorAll", ".view-button")
	for i := 0; i < buttons.Length(); i++ {
		button := buttons.Index(i)
		button.Get("classList").Call("remove", "active")
		if (mode == "tab" && i == 0) || (mode == "grid" && i == 1) || (mode == "multi" && i == 2) {
			button.Get("classList").Call("add", "active")
		}
	}
	
	// Show/hide layout selector
	layoutSelector := ui.toolbar.Call("querySelector", ".layout-selector")
	if !layoutSelector.IsNull() {
		if mode == "multi" {
			layoutSelector.Get("style").Set("display", "flex")
		} else {
			layoutSelector.Get("style").Set("display", "none")
		}
	}
	
	// Re-render tabs to show/hide window selection
	ui.renderTabs()
	ui.renderView()
}

func (ui *UI) renderView() {
	// Clear existing terminals
	ui.clearTerminals()
	
	// Clear the container
	ui.viewContainer.Set("innerHTML", "")
	
	if ui.viewMode == "multi" {
		ui.renderSimpleMultiView()
		return
	}
	
	session, exists := ui.sessions[ui.activeSessionID]
	if !exists {
		return
	}
	
	if ui.viewMode == "grid" {
		ui.renderGridView(session)
	} else {
		ui.renderTabView(session)
	}
}

func (ui *UI) renderTabView(session *shared.Session) {
	// In tab view, show only the active pane from the first window
	var activePane *shared.Pane
	for _, window := range session.Windows {
		for _, pane := range window.Panes {
			if pane.Active {
				activePane = &pane
				break
			}
		}
		if activePane != nil {
			break
		}
	}
	
	// If no active pane, use the first pane
	if activePane == nil && len(session.Windows) > 0 && len(session.Windows[0].Panes) > 0 {
		activePane = &session.Windows[0].Panes[0]
	}
	
	if activePane != nil {
		terminalDiv := ui.createElement("div", "terminal-output")
		ui.viewContainer.Call("appendChild", terminalDiv)
		
		renderer := terminal.NewDOMRenderer(terminalDiv)
		ui.terminals[activePane.ID] = renderer
		ui.addDebugMessage(fmt.Sprintf("Tab view: Created terminal for active pane %s", activePane.ID))
		
		// Restore content if we have it
		if content, exists := ui.paneContents[activePane.ID]; exists {
			ui.addDebugMessage(fmt.Sprintf("Restoring %d lines for pane %s", len(content), activePane.ID))
			renderer.UpdateContent(content, 0, 0)
		}
		
		// Update status bar with process info
		ui.updateStatusBar(activePane)
	}
}

func (ui *UI) renderSimpleMultiView() {
	// Show selected windows, or all if none selected
	var allPanes []struct {
		Pane        shared.Pane
		SessionName string
		WindowName  string
	}
	
	// If windows are selected, show only those
	if len(ui.selectedWindows) > 0 {
		for windowKey := range ui.selectedWindows {
			parts := strings.Split(windowKey, ":")
			if len(parts) != 2 {
				continue
			}
			
			sessionID := parts[0]
			windowID := parts[1]
			
			session, exists := ui.sessions[sessionID]
			if !exists {
				continue
			}
			
			for _, window := range session.Windows {
				if window.ID == windowID {
					for _, pane := range window.Panes {
						allPanes = append(allPanes, struct {
							Pane        shared.Pane
							SessionName string
							WindowName  string
						}{
							Pane:        pane,
							SessionName: session.Name,
							WindowName:  window.Name,
						})
					}
					break
				}
			}
		}
	} else {
		// No selection - show all panes
		for _, sessionID := range ui.sessionOrder {
			session, exists := ui.sessions[sessionID]
			if !exists {
				continue
			}
			
			for _, window := range session.Windows {
				for _, pane := range window.Panes {
					allPanes = append(allPanes, struct {
						Pane        shared.Pane
						SessionName string
						WindowName  string
					}{
						Pane:        pane,
						SessionName: session.Name,
						WindowName:  window.Name,
					})
				}
			}
		}
	}
	
	if len(allPanes) == 0 {
		message := ui.createElement("div", "empty-message")
		if len(ui.selectedWindows) > 0 {
			message.Set("textContent", "No panes found in selected windows")
		} else {
			message.Set("textContent", "Select windows from the sidebar to display")
		}
		ui.viewContainer.Call("appendChild", message)
		return
	}
	
	// Create a simple grid
	grid := ui.createElement("div", "multi-grid")
	
	// Calculate grid dimensions
	count := len(allPanes)
	cols := int(math.Ceil(math.Sqrt(float64(count))))
	rows := (count + cols - 1) / cols
	
	grid.Get("style").Set("display", "grid")
	grid.Get("style").Set("gridTemplateColumns", fmt.Sprintf("repeat(%d, 1fr)", cols))
	grid.Get("style").Set("gridTemplateRows", fmt.Sprintf("repeat(%d, 1fr)", rows))
	grid.Get("style").Set("gap", "4px")
	grid.Get("style").Set("padding", "4px")
	grid.Get("style").Set("height", "100%")
	
	// Render each pane
	for _, item := range allPanes {
		paneDiv := ui.createElement("div", "multi-pane-container")
		
		// Header
		header := ui.createElement("div", "multi-pane-header")
		headerText := fmt.Sprintf("%s > %s", item.SessionName, item.WindowName)
		header.Set("textContent", headerText)
		paneDiv.Call("appendChild", header)
		
		// Terminal
		terminalDiv := ui.createElement("div", "terminal-output")
		terminalDiv.Get("style").Set("height", "calc(100% - 25px)")
		paneDiv.Call("appendChild", terminalDiv)
		
		grid.Call("appendChild", paneDiv)
		
		// Create renderer
		renderer := terminal.NewDOMRenderer(terminalDiv)
		ui.terminals[item.Pane.ID] = renderer
		
		// Restore content
		if content, exists := ui.paneContents[item.Pane.ID]; exists {
			renderer.UpdateContent(content, 0, 0)
		}
	}
	
	ui.viewContainer.Call("appendChild", grid)
}

func (ui *UI) renderMultiView() {
	ui.addDebugMessage(fmt.Sprintf("renderMultiView: selected windows = %d", len(ui.selectedWindows)))
	
	// Get all selected windows
	var selectedPanes []struct {
		SessionID   string
		SessionName string
		WindowID    string
		WindowName  string
		Panes       []shared.Pane
	}
	
	for key := range ui.selectedWindows {
		ui.addDebugMessage(fmt.Sprintf("Processing selected window: %s", key))
		parts := strings.Split(key, ":")
		if len(parts) != 2 {
			continue
		}
		
		sessionID := parts[0]
		windowID := parts[1]
		
		session, exists := ui.sessions[sessionID]
		if !exists {
			ui.addDebugMessage(fmt.Sprintf("Session %s not found", sessionID))
			continue
		}
		
		for _, window := range session.Windows {
			if window.ID == windowID {
				selectedPanes = append(selectedPanes, struct {
					SessionID   string
					SessionName string
					WindowID    string
					WindowName  string
					Panes       []shared.Pane
				}{
					SessionID:   sessionID,
					SessionName: session.Name,
					WindowID:    windowID,
					WindowName:  window.Name,
					Panes:       window.Panes,
				})
				ui.addDebugMessage(fmt.Sprintf("Added window %s with %d panes", window.Name, len(window.Panes)))
				break
			}
		}
	}
	
	if len(selectedPanes) == 0 {
		// Show message
		message := ui.createElement("div", "empty-message")
		message.Set("textContent", "Select windows from the sidebar to display")
		ui.viewContainer.Call("appendChild", message)
		ui.addDebugMessage("No windows selected, showing empty message")
		return
	}
	
	// Create multi-window container
	multiContainer := ui.createElement("div", "multi-window-container")
	
	// Auto-layout based on number of windows
	windowCount := len(selectedPanes)
	cols := 1
	rows := 1
	
	if ui.layoutMode == "auto" {
		// Auto calculate best grid
		if windowCount <= 2 {
			cols = windowCount
			rows = 1
		} else if windowCount <= 4 {
			cols = 2
			rows = 2
		} else if windowCount <= 6 {
			cols = 3
			rows = 2
		} else if windowCount <= 9 {
			cols = 3
			rows = 3
		} else {
			cols = 4
			rows = (windowCount + 3) / 4
		}
	} else if ui.layoutMode == "horizontal" {
		cols = windowCount
		rows = 1
	} else if ui.layoutMode == "vertical" {
		cols = 1
		rows = windowCount
	} else { // grid
		cols = int(math.Ceil(math.Sqrt(float64(windowCount))))
		rows = (windowCount + cols - 1) / cols
	}
	
	multiContainer.Get("style").Set("gridTemplateColumns", fmt.Sprintf("repeat(%d, 1fr)", cols))
	multiContainer.Get("style").Set("gridTemplateRows", fmt.Sprintf("repeat(%d, 1fr)", rows))
	
	// Render each window
	for _, window := range selectedPanes {
		windowDiv := ui.createElement("div", "window-container")
		
		// Window header
		windowHeader := ui.createElement("div", "window-header")
		windowTitle := ui.createElement("span", "window-title")
		windowTitle.Set("textContent", fmt.Sprintf("%s > %s", window.SessionName, window.WindowName))
		windowHeader.Call("appendChild", windowTitle)
		windowDiv.Call("appendChild", windowHeader)
		
		// Window content (panes)
		paneContainer := ui.createElement("div", "window-panes")
		
		// Simple layout for panes within window
		if len(window.Panes) == 1 {
			// Single pane takes full space
			ui.renderPaneInContainer(window.Panes[0], paneContainer, "single-pane")
		} else {
			// Grid layout for multiple panes
			paneCols := int(math.Ceil(math.Sqrt(float64(len(window.Panes)))))
			paneRows := (len(window.Panes) + paneCols - 1) / paneCols
			
			paneContainer.Get("style").Set("display", "grid")
			paneContainer.Get("style").Set("gridTemplateColumns", fmt.Sprintf("repeat(%d, 1fr)", paneCols))
			paneContainer.Get("style").Set("gridTemplateRows", fmt.Sprintf("repeat(%d, 1fr)", paneRows))
			paneContainer.Get("style").Set("gap", "2px")
			
			for _, pane := range window.Panes {
				ui.renderPaneInContainer(pane, paneContainer, "multi-pane")
			}
		}
		
		windowDiv.Call("appendChild", paneContainer)
		multiContainer.Call("appendChild", windowDiv)
	}
	
	ui.viewContainer.Call("appendChild", multiContainer)
}

func (ui *UI) renderPaneInContainer(pane shared.Pane, container js.Value, className string) {
	paneDiv := ui.createElement("div", className)
	if pane.Active {
		paneDiv.Get("classList").Call("add", "active")
	}
	
	// Add pane header with process info
	paneHeader := ui.createElement("div", "pane-header-small")
	processInfo := ui.createElement("span", "process-info-small")
	processText := fmt.Sprintf("[%d] %s", pane.PID, pane.CurrentCommand)
	if len(processText) > 30 {
		processText = processText[:27] + "..."
	}
	processInfo.Set("textContent", processText)
	processInfo.Set("title", fmt.Sprintf("Command: %s\nPID: %d\nPath: %s", 
		pane.CurrentCommand, pane.PID, pane.CurrentPath))
	paneHeader.Call("appendChild", processInfo)
	paneDiv.Call("appendChild", paneHeader)
	
	// Terminal content
	terminalDiv := ui.createElement("div", "terminal-output")
	terminalDiv.Get("style").Set("height", "calc(100% - 20px)")
	paneDiv.Call("appendChild", terminalDiv)
	
	container.Call("appendChild", paneDiv)
	
	// Create renderer
	renderer := terminal.NewDOMRenderer(terminalDiv)
	ui.terminals[pane.ID] = renderer
	
	// Restore content if available
	if content, exists := ui.paneContents[pane.ID]; exists {
		renderer.UpdateContent(content, 0, 0)
	}
}

func (ui *UI) renderGridView(session *shared.Session) {
	var panes []shared.Pane
	for _, window := range session.Windows {
		panes = append(panes, window.Panes...)
	}
	
	if len(panes) == 0 {
		return
	}
	
	grid := ui.createElement("div", "grid-view")
	
	cols := 2
	rows := (len(panes) + cols - 1) / cols
	
	grid.Get("style").Set("gridTemplateColumns", fmt.Sprintf("repeat(%d, 1fr)", cols))
	grid.Get("style").Set("gridTemplateRows", fmt.Sprintf("repeat(%d, 1fr)", rows))
	
	// DOM renderer handles sizing automatically, no need to calculate dimensions
	
	for _, pane := range panes {
		paneDiv := ui.createElement("div", "pane")
		if pane.Active {
			paneDiv.Get("classList").Call("add", "active")
		}
		
		// Add pane header with process info
		paneHeader := ui.createElement("div", "pane-header")
		
		// Process info text
		processInfo := ui.createElement("span", "process-info")
		
		// Extract just the command name for display (first word)
		displayCmd := pane.CurrentCommand
		if idx := strings.IndexAny(displayCmd, " \t"); idx > 0 {
			// Show command name + "..." if there are arguments
			displayCmd = displayCmd[:idx] + "..."
		}
		
		processText := fmt.Sprintf("[%d] %s", pane.PID, displayCmd)
		processInfo.Set("textContent", processText)
		
		// Tooltip with full details
		processInfo.Set("title", fmt.Sprintf("Command: %s\nPID: %d\nPath: %s\nStarted with: %s", 
			pane.CurrentCommand, pane.PID, pane.CurrentPath, pane.StartCommand))
		
		paneHeader.Call("appendChild", processInfo)
		paneDiv.Call("appendChild", paneHeader)
		
		terminalDiv := ui.createElement("div", "terminal-output")
		terminalDiv.Get("style").Set("height", "calc(100% - 25px)") // Account for header
		terminalDiv.Get("style").Set("overflow", "auto")
		paneDiv.Call("appendChild", terminalDiv)
		grid.Call("appendChild", paneDiv)
		
		renderer := terminal.NewDOMRenderer(terminalDiv)
		ui.terminals[pane.ID] = renderer
		ui.addDebugMessage(fmt.Sprintf("Grid: Created terminal for pane %s", pane.ID))
		
		// Restore content if we have it
		if content, exists := ui.paneContents[pane.ID]; exists {
			renderer.UpdateContent(content, 0, 0)
		}
	}
	
	ui.viewContainer.Call("appendChild", grid)
}

func (ui *UI) UpdatePane(data interface{}) {
	fmt.Printf("UpdatePane called with data type: %T\n", data)
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] UpdatePane called with data type: %T", data))
	
	// Update debug panel
	ui.addDebugMessage(fmt.Sprintf("UpdatePane: data type=%T", data))
	
	// Try to handle both types of updates
	var paneID string
	var lines []shared.LineUpdate
	var cursorRow, cursorCol int
	
	switch v := data.(type) {
	case *shared.PaneUpdate:
		paneID = v.PaneID
		lines = v.Lines
		cursorRow = v.CursorRow
		cursorCol = v.CursorCol
	case *tmux.PaneContentUpdate:
		paneID = v.PaneID
		lines = v.Lines
		cursorRow = v.CursorRow
		cursorCol = v.CursorCol
	default:
		fmt.Printf("Invalid pane update data type: %T\n", data)
		js.Global().Get("console").Call("error", fmt.Sprintf("[UI] Invalid pane update data type: %T", data))
		return
	}
	
	fmt.Printf("Updating pane %s with %d line updates\n", paneID, len(lines))
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] Updating pane %s with %d line updates", paneID, len(lines)))
	ui.addDebugMessage(fmt.Sprintf("Pane %s: %d lines", paneID, len(lines)))
	
	// Build the full content from updates
	// Start with existing content if we have it
	existingContent, hasExisting := ui.paneContents[paneID]
	
	// Find the maximum row number from updates
	maxRow := 0
	for _, lineUpdate := range lines {
		if lineUpdate.Row > maxRow {
			maxRow = lineUpdate.Row
		}
	}
	
	// Determine the size of our content array
	contentSize := maxRow + 1
	if hasExisting && len(existingContent) > contentSize {
		contentSize = len(existingContent)
	}
	
	// Create array, starting with existing content or empty strings
	allLines := make([]string, contentSize)
	if hasExisting {
		copy(allLines, existingContent)
	}
	
	// Handle metadata
	existingMetadata, hasMetadata := ui.lineMetadata[paneID]
	allMetadata := make([]*shared.LineMetadata, contentSize)
	if hasMetadata {
		copy(allMetadata, existingMetadata)
	}
	
	// Apply the updates
	for _, lineUpdate := range lines {
		if lineUpdate.Changed && lineUpdate.Row < len(allLines) {
			allLines[lineUpdate.Row] = lineUpdate.Content
			// Store metadata if available
			if lineUpdate.Metadata != nil {
				allMetadata[lineUpdate.Row] = lineUpdate.Metadata
			}
		}
	}
	
	// Always store the content and metadata, even if we don't have a renderer yet
	ui.paneContents[paneID] = allLines
	ui.lineMetadata[paneID] = allMetadata
	
	// Find which session this pane belongs to and update activity
	for sessionID, session := range ui.sessions {
		for _, window := range session.Windows {
			for _, pane := range window.Panes {
				if pane.ID == paneID {
					ui.sessionActivity[sessionID] = time.Now()
					// Re-render tabs to update activity indicators
					ui.renderTabs()
					goto found
				}
			}
		}
	}
	found:
	
	renderer, exists := ui.terminals[paneID]
	if !exists {
		// This is OK - we're receiving updates for panes that aren't currently visible
		ui.addDebugMessage(fmt.Sprintf("Storing content for hidden pane %s (%d lines)", paneID, len(allLines)))
		return
	}
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] Found renderer for pane %s", paneID))
	ui.addDebugMessage(fmt.Sprintf("Updating visible pane %s", paneID))
	
	js.Global().Get("console").Call("log", fmt.Sprintf("[UI] Calling renderer.UpdateContent with %d lines", len(allLines)))
	
	// Apply filters if active
	if ui.processFilter != "" {
		ui.applyFilters()
	} else {
		renderer.UpdateContentWithScrollLock(allLines, cursorRow, cursorCol, ui.scrollLocked)
	}
	
	// Re-apply search highlight if there's an active search
	if ui.searchTerm != "" {
		renderer.HighlightText(ui.searchTerm)
	}
}

func (ui *UI) getTerminalKeys() []string {
	keys := make([]string, 0, len(ui.terminals))
	for k := range ui.terminals {
		keys = append(keys, k)
	}
	return keys
}

func (ui *UI) addDebugMessage(msg string) {
	// Debug messages disabled
}

func (ui *UI) clearTerminals() {
	// Clear all terminal renderers
	for paneID := range ui.terminals {
		delete(ui.terminals, paneID)
	}
	ui.terminals = make(map[string]*terminal.DOMRenderer)
	ui.addDebugMessage(fmt.Sprintf("Cleared all terminals"))
}

func (ui *UI) performSearch(term string) {
	ui.searchTerm = term
	
	ui.addDebugMessage(fmt.Sprintf("Search called with term: '%s', terminals: %d", term, len(ui.terminals)))
	
	// If no search term, clear highlights
	if term == "" {
		for _, renderer := range ui.terminals {
			renderer.ClearHighlight()
		}
		return
	}
	
	// Highlight search term in all visible terminals
	for paneID, renderer := range ui.terminals {
		ui.addDebugMessage(fmt.Sprintf("Highlighting in pane %s", paneID))
		renderer.HighlightText(term)
	}
}

func (ui *UI) filterByProcess(filter string) {
	ui.processFilter = filter
	ui.applyFilters()
}

func (ui *UI) applyFilters() {
	// Apply process filter to all active terminals
	for paneID, renderer := range ui.terminals {
		metadata, hasMetadata := ui.lineMetadata[paneID]
		content, hasContent := ui.paneContents[paneID]
		
		if !hasContent || !hasMetadata {
			continue
		}
		
		// Build filtered content
		filteredContent := make([]string, 0)
		
		for i, line := range content {
			// Check if we have metadata for this line
			if i < len(metadata) && metadata[i] != nil && metadata[i].ProcessInfo != nil {
				// Apply process filter if set
				if ui.processFilter != "" {
					// Check if process matches filter
					procInfo := metadata[i].ProcessInfo
					if !strings.Contains(strings.ToLower(procInfo.Command), strings.ToLower(ui.processFilter)) &&
					   !strings.Contains(fmt.Sprintf("%d", procInfo.PID), ui.processFilter) {
						// Skip this line if it doesn't match the filter
						continue
					}
				}
			}
			
			filteredContent = append(filteredContent, line)
		}
		
		// Update the terminal with filtered content
		renderer.UpdateContentWithScrollLock(filteredContent, 0, 0, ui.scrollLocked)
	}
}

func (ui *UI) SetClient(client *WebSocketClient) {
	ui.client = client
}