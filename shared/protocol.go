package shared

import (
	"encoding/gob"
	"time"
)

func init() {
	gob.Register(map[string]*Session{})
	gob.Register(&Session{})
	gob.Register(&Window{})
	gob.Register(&Pane{})
	gob.Register(&PaneUpdate{})
	gob.Register(&PaneContent{})
	gob.Register([]LineUpdate{})
	gob.Register(&LineMetadata{})
	gob.Register(&ProcessInfo{})
	gob.Register(&ErrorMessage{})
	gob.Register(&LoadingStatus{})
	gob.Register(&TmuxStatus{})
}

type MessageType int

const (
	MessageTypeSessionList MessageType = iota
	MessageTypePaneUpdate
	MessageTypePaneContent
	MessageTypeError
	MessageTypeSubscribe
	MessageTypeUnsubscribe
	MessageTypeLoadingStatus
	MessageTypeTmuxStatus
)

type Message struct {
	Type      MessageType
	SessionID string
	PaneID    string
	Data      interface{}
	Timestamp time.Time
}

type Session struct {
	ID      string
	Name    string
	Windows []Window
	Created time.Time
}

type Window struct {
	ID    string
	Name  string
	Panes []Pane
}

type Pane struct {
	ID              string
	Width           int
	Height          int
	Active          bool
	PID             int    // Process ID of the first process in pane
	CurrentCommand  string // Currently running command
	StartCommand    string // Command that started the pane
	CurrentPath     string // Current working directory
}

type PaneContent struct {
	PaneID    string
	Lines     []string
	CursorRow int
	CursorCol int
}

type PaneUpdate struct {
	PaneID    string
	Lines     []LineUpdate
	CursorRow int
	CursorCol int
}

type LineUpdate struct {
	Row      int
	Content  string
	Changed  bool
	Metadata *LineMetadata // Optional metadata for this line
}

type LineMetadata struct {
	Timestamp   time.Time    // When the line was captured
	PaneID      string       // Which pane produced this line
	ProcessInfo *ProcessInfo // Process info when line was captured
}

type ProcessInfo struct {
	PID            int    // Process ID
	Command        string // Current command
	WorkingDir     string // Working directory
	StartCommand   string // Command that started the process
}

type Cell struct {
	Char       rune
	Foreground Color
	Background Color
	Attributes CellAttributes
}

type Color struct {
	R, G, B uint8
}

type CellAttributes uint8

const (
	AttrBold CellAttributes = 1 << iota
	AttrUnderline
	AttrReverse
	AttrBlink
)

type SubscribeRequest struct {
	PaneID string
}

type ErrorMessage struct {
	Error string
}

type LoadingStatus struct {
	PaneID       string
	IsLoading    bool
	Progress     int // 0-100
	TotalLines   int
	LoadedLines  int
	Message      string
}

type TmuxStatus struct {
	IsRunning bool
	Message   string
}