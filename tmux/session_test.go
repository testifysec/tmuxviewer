package tmux

import (
	"fmt"
	"os/exec"
	"testing"
	"time"
)

func TestSessionManager(t *testing.T) {
	// Create a test session
	testSessionName := fmt.Sprintf("test-manager-%d", time.Now().Unix())
	cmd := exec.Command("tmux", "new-session", "-d", "-s", testSessionName, "echo 'Testing session manager'; sleep 10")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to create test session: %v", err)
	}
	defer exec.Command("tmux", "kill-session", "-t", testSessionName).Run()
	
	// Create session manager
	sm := NewSessionManager()
	sm.Start()
	
	// Collect updates
	updates := []Update{}
	done := make(chan bool)
	
	go func() {
		timeout := time.After(3 * time.Second)
		for {
			select {
			case update := <-sm.Updates():
				updates = append(updates, update)
				t.Logf("Received update type: %v", update.Type)
				if update.Type == UpdateTypePaneContent && update.Pane != nil {
					t.Logf("Pane update: ID=%s, Lines=%d", 
						update.Pane.PaneID, len(update.Pane.Lines))
					for _, line := range update.Pane.Lines {
						if line.Changed && line.Content != "" {
							t.Logf("  Line %d: %q", line.Row, line.Content)
						}
					}
				}
			case <-timeout:
				done <- true
				return
			}
		}
	}()
	
	<-done
	
	// Check we got updates
	if len(updates) == 0 {
		t.Error("No updates received")
	}
	
	// Check for session list update
	gotSessionList := false
	gotPaneContent := false
	
	for _, update := range updates {
		switch update.Type {
		case UpdateTypeSessionList:
			gotSessionList = true
		case UpdateTypePaneContent:
			gotPaneContent = true
		}
	}
	
	if !gotSessionList {
		t.Error("Did not receive session list update")
	}
	
	if !gotPaneContent {
		t.Error("Did not receive pane content update")
	}
}