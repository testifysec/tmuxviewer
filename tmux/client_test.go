package tmux

import (
	"fmt"
	"os/exec"
	"testing"
	"time"
)

func TestTmuxClient(t *testing.T) {
	client := NewClient()
	
	// Create a test tmux session
	testSessionName := fmt.Sprintf("test-%d", time.Now().Unix())
	cmd := exec.Command("tmux", "new-session", "-d", "-s", testSessionName, "echo 'Hello from test session'; sleep 1; echo 'Line 2'; sleep 1; echo 'Line 3'")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to create test session: %v", err)
	}
	defer exec.Command("tmux", "kill-session", "-t", testSessionName).Run()
	
	// Give tmux time to start
	time.Sleep(100 * time.Millisecond)
	
	// Test ListSessions
	t.Run("ListSessions", func(t *testing.T) {
		sessions, err := client.ListSessions()
		if err != nil {
			t.Fatalf("ListSessions failed: %v", err)
		}
		
		found := false
		for _, s := range sessions {
			t.Logf("Found session: ID=%s, Name=%s", s.ID, s.Name)
			if s.Name == testSessionName {
				found = true
			}
		}
		
		if !found {
			t.Errorf("Test session %s not found", testSessionName)
		}
	})
	
	// Test ListPanes
	t.Run("ListPanes", func(t *testing.T) {
		sessions, _ := client.ListSessions()
		for _, session := range sessions {
			if session.Name == testSessionName {
				panes, err := client.ListPanes(session.ID)
				if err != nil {
					t.Fatalf("ListPanes failed: %v", err)
				}
				
				if len(panes) == 0 {
					t.Error("No panes found")
				}
				
				for _, pane := range panes {
					t.Logf("Found pane: ID=%s, Size=%dx%d, Active=%v", 
						pane.ID, pane.Width, pane.Height, pane.Active)
				}
			}
		}
	})
	
	// Test CapturePane
	t.Run("CapturePane", func(t *testing.T) {
		sessions, _ := client.ListSessions()
		for _, session := range sessions {
			if session.Name == testSessionName {
				panes, _ := client.ListPanes(session.ID)
				if len(panes) > 0 {
					content, err := client.CapturePane(panes[0].ID)
					if err != nil {
						t.Fatalf("CapturePane failed: %v", err)
					}
					
					t.Logf("Captured %d lines from pane %s", len(content), panes[0].ID)
					for i, line := range content {
						if line != "" {
							t.Logf("Line %d: %q", i, line)
						}
					}
					
					if len(content) == 0 {
						t.Error("No content captured from pane")
					}
				}
			}
		}
	})
}