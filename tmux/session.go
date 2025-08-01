package tmux

import (
	"encoding/gob"
	"sync"
	"time"
	"tmuxviewer/shared"
)

func init() {
	gob.Register(&PaneContentUpdate{})
}

type SessionManager struct {
	client          *Client
	sessions        map[string]*shared.Session
	paneContents    map[string][]string
	paneHistories   map[string][]string  // Full history including scrollback
	lineMetadata    map[string][]*shared.LineMetadata // Metadata for each line in pane
	mu              sync.RWMutex
	updateChan      chan Update
	tmuxWasRunning  bool
}

type Update struct {
	Type          UpdateType
	Session       *shared.Session
	Pane          *PaneContentUpdate
	LoadingStatus *shared.LoadingStatus
	TmuxStatus    *shared.TmuxStatus
}

type UpdateType int

const (
	UpdateTypeSessionList UpdateType = iota
	UpdateTypePaneContent
	UpdateTypeLoadingStatus
	UpdateTypeTmuxStatus
)

type PaneContentUpdate struct {
	PaneID    string
	Lines     []shared.LineUpdate
	CursorRow int
	CursorCol int
}

func NewSessionManager() *SessionManager {
	return &SessionManager{
		client:        NewClient(),
		sessions:      make(map[string]*shared.Session),
		paneContents:  make(map[string][]string),
		paneHistories: make(map[string][]string),
		lineMetadata:  make(map[string][]*shared.LineMetadata),
		updateChan:    make(chan Update, 100),
	}
}

func (sm *SessionManager) Start() {
	go sm.pollLoop()
}

func (sm *SessionManager) Updates() <-chan Update {
	return sm.updateChan
}

func (sm *SessionManager) pollLoop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			sm.checkTmuxStatus()
			sm.updateSessions()
		}
	}
}

func (sm *SessionManager) checkTmuxStatus() {
	isRunning := sm.client.IsServerRunning()
	
	// Check if status changed
	if isRunning != sm.tmuxWasRunning {
		sm.tmuxWasRunning = isRunning
		
		status := &shared.TmuxStatus{
			IsRunning: isRunning,
			Message:   "TMux server is running",
		}
		
		if !isRunning {
			status.Message = "TMux server is not running"
		}
		
		sm.updateChan <- Update{
			Type:       UpdateTypeTmuxStatus,
			TmuxStatus: status,
		}
	}
}

func (sm *SessionManager) updateSessions() {
	sessions, err := sm.client.ListSessions()
	if err != nil {
		return
	}

	sm.mu.Lock()

	currentSessions := make(map[string]bool)
	sessionsChanged := false

	for _, sessionInfo := range sessions {
		currentSessions[sessionInfo.ID] = true

		if _, exists := sm.sessions[sessionInfo.ID]; !exists {
			session := &shared.Session{
				ID:      sessionInfo.ID,
				Name:    sessionInfo.Name,
				Created: time.Now(),
			}

			windows, _ := sm.client.ListWindows(sessionInfo.ID)
			panes, _ := sm.client.ListPanes(sessionInfo.ID)

			windowMap := make(map[string]*shared.Window)
			for _, w := range windows {
				window := &shared.Window{
					ID:    w.ID,
					Name:  w.Name,
					Panes: []shared.Pane{},
				}
				windowMap[w.ID] = window
			}

			for _, p := range panes {
				pane := shared.Pane{
					ID:             p.ID,
					Width:          p.Width,
					Height:         p.Height,
					Active:         p.Active,
					PID:            p.PID,
					CurrentCommand: p.CurrentCommand,
					StartCommand:   p.StartCommand,
					CurrentPath:    p.CurrentPath,
				}
				
				if window, ok := windowMap[p.WindowID]; ok {
					window.Panes = append(window.Panes, pane)
				}
			}
			
			for _, w := range windows {
				if window, ok := windowMap[w.ID]; ok {
					session.Windows = append(session.Windows, *window)
				}
			}

			sm.sessions[sessionInfo.ID] = session
			sessionsChanged = true
		}
	}

	for id := range sm.sessions {
		if !currentSessions[id] {
			delete(sm.sessions, id)
			sessionsChanged = true
		}
	}

	// Store sessions we need to update before releasing lock
	sessionsCopy := make([]*shared.Session, 0, len(sm.sessions))
	for _, s := range sm.sessions {
		sessionsCopy = append(sessionsCopy, s)
	}
	
	// Release lock before sending updates or updating panes
	sm.mu.Unlock()
	
	if sessionsChanged {
		sm.sendSessionList()
	}

	// Update panes without holding the main lock
	for _, session := range sessionsCopy {
		for _, window := range session.Windows {
			for _, pane := range window.Panes {
				sm.updatePaneContent(pane.ID)
			}
		}
	}
}

func (sm *SessionManager) updatePaneContent(paneID string) {
	cursorRow, cursorCol, _ := sm.client.GetPaneCursor(paneID)

	// Get current process info for the pane
	processInfo, _ := sm.client.GetPaneProcessInfo(paneID)
	var procInfo *shared.ProcessInfo
	if processInfo != nil {
		procInfo = &shared.ProcessInfo{
			PID:          processInfo.PID,
			Command:      processInfo.CurrentCommand,
			WorkingDir:   processInfo.CurrentPath,
			StartCommand: processInfo.StartCommand,
		}
	}

	// Check if this is the first time we're seeing this pane
	history, exists := sm.paneHistories[paneID]
	if !exists {
		// Temporarily disabled for debugging
		// sm.updateChan <- Update{
		// 	Type: UpdateTypeLoadingStatus,
		// 	LoadingStatus: &shared.LoadingStatus{
		// 		PaneID:    paneID,
		// 		IsLoading: true,
		// 		Progress:  0,
		// 		Message:   "Loading historical data...",
		// 	},
		// }
		
		// First time - capture with scrollback history
		fullContent, err := sm.client.CapturePaneWithHistory(paneID, -1000)
		if err != nil {
			// Send loading failed status
			sm.updateChan <- Update{
				Type: UpdateTypeLoadingStatus,
				LoadingStatus: &shared.LoadingStatus{
					PaneID:    paneID,
					IsLoading: false,
					Progress:  0,
					Message:   "Failed to load history",
				},
			}
			return
		}
		
		sm.paneHistories[paneID] = fullContent
		sm.paneContents[paneID] = fullContent
		
		// Initialize line metadata
		metadata := make([]*shared.LineMetadata, len(fullContent))
		for i := range fullContent {
			metadata[i] = &shared.LineMetadata{
				Timestamp:   time.Now(),
				PaneID:      paneID,
				ProcessInfo: procInfo,
			}
		}
		sm.lineMetadata[paneID] = metadata
		
		// Send all lines as updates in chunks to show progress
		totalLines := len(fullContent)
		chunkSize := 100
		
		for start := 0; start < totalLines; start += chunkSize {
			end := start + chunkSize
			if end > totalLines {
				end = totalLines
			}
			
			// Temporarily disabled for debugging
			// progress := (start * 100) / totalLines
			// sm.updateChan <- Update{
			// 	Type: UpdateTypeLoadingStatus,
			// 	LoadingStatus: &shared.LoadingStatus{
			// 		PaneID:      paneID,
			// 		IsLoading:   true,
			// 		Progress:    progress,
			// 		TotalLines:  totalLines,
			// 		LoadedLines: start,
			// 		Message:     fmt.Sprintf("Loading %d/%d lines...", start, totalLines),
			// 	},
			// }
			
			// Send chunk of lines
			lines := make([]shared.LineUpdate, end-start)
			for i := start; i < end; i++ {
				lines[i-start] = shared.LineUpdate{
					Row:      i,
					Content:  fullContent[i],
					Changed:  true,
					Metadata: metadata[i],
				}
			}
			
			sm.updateChan <- Update{
				Type: UpdateTypePaneContent,
				Pane: &PaneContentUpdate{
					PaneID:    paneID,
					Lines:     lines,
					CursorRow: cursorRow,
					CursorCol: cursorCol,
				},
			}
		}
		
		// Temporarily disabled for debugging
		// sm.updateChan <- Update{
		// 	Type: UpdateTypeLoadingStatus,
		// 	LoadingStatus: &shared.LoadingStatus{
		// 		PaneID:      paneID,
		// 		IsLoading:   false,
		// 		Progress:    100,
		// 		TotalLines:  totalLines,
		// 		LoadedLines: totalLines,
		// 		Message:     "Loading complete",
		// 	},
		// }
		
		return
	}

	// Not first time - capture current visible content
	visibleContent, err := sm.client.CapturePane(paneID)
	if err != nil {
		return
	}

	// Find where the visible content matches in our history
	// This is a simple approach - in production you'd want something more sophisticated
	matchIndex := -1
	if len(history) > 0 && len(visibleContent) > 0 {
		// Look for the first line of visible content in our history
		firstVisibleLine := visibleContent[0]
		for i := len(history) - len(visibleContent) - 10; i < len(history); i++ {
			if i >= 0 && i < len(history) && history[i] == firstVisibleLine {
				// Check if more lines match
				match := true
				for j := 1; j < len(visibleContent) && j < 5; j++ {
					if i+j >= len(history) || history[i+j] != visibleContent[j] {
						match = false
						break
					}
				}
				if match {
					matchIndex = i
					break
				}
			}
		}
	}

	// Get existing metadata or initialize if needed
	metadata, exists := sm.lineMetadata[paneID]
	if !exists {
		metadata = make([]*shared.LineMetadata, 0)
		sm.lineMetadata[paneID] = metadata
	}

	// If we found a match, update the history
	if matchIndex >= 0 {
		// Replace the matched portion with the visible content
		newHistory := make([]string, 0, matchIndex+len(visibleContent))
		newHistory = append(newHistory, history[:matchIndex]...)
		newHistory = append(newHistory, visibleContent...)
		sm.paneHistories[paneID] = newHistory
		
		// Update metadata array to match new history
		newMetadata := make([]*shared.LineMetadata, matchIndex+len(visibleContent))
		copy(newMetadata, metadata[:matchIndex])
		
		// Send updates for changed lines
		var updates []shared.LineUpdate
		for i, line := range visibleContent {
			row := matchIndex + i
			if row >= len(history) || history[row] != line {
				// Create new metadata for this line
				newMetadata[row] = &shared.LineMetadata{
					Timestamp:   time.Now(),
					PaneID:      paneID,
					ProcessInfo: procInfo,
				}
				
				updates = append(updates, shared.LineUpdate{
					Row:      row,
					Content:  line,
					Changed:  true,
					Metadata: newMetadata[row],
				})
			} else if row < len(metadata) {
				// Keep existing metadata for unchanged lines
				newMetadata[row] = metadata[row]
			}
		}
		sm.lineMetadata[paneID] = newMetadata
		
		if len(updates) > 0 {
			sm.updateChan <- Update{
				Type: UpdateTypePaneContent,
				Pane: &PaneContentUpdate{
					PaneID:    paneID,
					Lines:     updates,
					CursorRow: cursorRow + matchIndex,
					CursorCol: cursorCol,
				},
			}
		}
	} else {
		// No match found - append the visible content
		startRow := len(history)
		sm.paneHistories[paneID] = append(history, visibleContent...)
		
		// Extend metadata array
		for range visibleContent {
			metadata = append(metadata, &shared.LineMetadata{
				Timestamp:   time.Now(),
				PaneID:      paneID,
				ProcessInfo: procInfo,
			})
		}
		sm.lineMetadata[paneID] = metadata
		
		// Send all visible lines as new updates
		lines := make([]shared.LineUpdate, len(visibleContent))
		for i, line := range visibleContent {
			lines[i] = shared.LineUpdate{
				Row:      startRow + i,
				Content:  line,
				Changed:  true,
				Metadata: metadata[startRow+i],
			}
		}
		
		sm.updateChan <- Update{
			Type: UpdateTypePaneContent,
			Pane: &PaneContentUpdate{
				PaneID:    paneID,
				Lines:     lines,
				CursorRow: startRow + cursorRow,
				CursorCol: cursorCol,
			},
		}
	}
	
	sm.paneContents[paneID] = sm.paneHistories[paneID]
}

func (sm *SessionManager) sendSessionList() {
	var sessions []*shared.Session
	for _, s := range sm.sessions {
		sessions = append(sessions, s)
	}
	
	sm.updateChan <- Update{
		Type: UpdateTypeSessionList,
	}
}

func (sm *SessionManager) GetSessions() map[string]*shared.Session {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	result := make(map[string]*shared.Session)
	for k, v := range sm.sessions {
		result[k] = v
	}
	return result
}


func (sm *SessionManager) GetPaneContent(paneID string) *PaneContentUpdate {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	// Use history if available, otherwise fall back to regular content
	content, exists := sm.paneHistories[paneID]
	if !exists {
		content, exists = sm.paneContents[paneID]
		if !exists {
			return nil
		}
	}
	
	// Get metadata if available
	metadata := sm.lineMetadata[paneID]
	
	// Return full content as line updates
	lines := make([]shared.LineUpdate, len(content))
	for i, line := range content {
		lineUpdate := shared.LineUpdate{
			Row:     i,
			Content: line,
			Changed: true,
		}
		
		// Add metadata if available
		if i < len(metadata) {
			lineUpdate.Metadata = metadata[i]
		}
		
		lines[i] = lineUpdate
	}
	
	cursorRow, cursorCol, _ := sm.client.GetPaneCursor(paneID)
	
	return &PaneContentUpdate{
		PaneID:    paneID,
		Lines:     lines,
		CursorRow: cursorRow,
		CursorCol: cursorCol,
	}
}