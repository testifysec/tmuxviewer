package tmux

import (
	"bytes"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type Client struct{}

func (c *Client) IsServerRunning() bool {
	_, err := c.runCommand("list-sessions")
	return err == nil || !strings.Contains(err.Error(), "no server running")
}

func NewClient() *Client {
	return &Client{}
}


func (c *Client) ListSessions() ([]SessionInfo, error) {
	output, err := c.runCommand("list-sessions", "-F", "#{session_id}:#{session_name}:#{session_created}")
	if err != nil {
		if strings.Contains(err.Error(), "no server running") {
			return []SessionInfo{}, nil
		}
		return nil, err
	}

	var sessions []SessionInfo
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) >= 2 {
			sessions = append(sessions, SessionInfo{
				ID:   parts[0],
				Name: parts[1],
			})
		}
	}
	return sessions, nil
}

func (c *Client) ListWindows(sessionID string) ([]WindowInfo, error) {
	output, err := c.runCommand("list-windows", "-t", sessionID, "-F", "#{window_id}:#{window_name}:#{window_index}")
	if err != nil {
		return nil, err
	}

	var windows []WindowInfo
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) >= 2 {
			windows = append(windows, WindowInfo{
				ID:   parts[0],
				Name: parts[1],
			})
		}
	}
	return windows, nil
}

func (c *Client) ListPanes(sessionID string) ([]PaneInfo, error) {
	output, err := c.runCommand("list-panes", "-s", "-t", sessionID, "-F", 
		"#{pane_id}:#{pane_width}:#{pane_height}:#{pane_active}:#{window_id}:#{pane_pid}:#{pane_current_command}:#{pane_start_command}:#{pane_current_path}")
	if err != nil {
		return nil, err
	}

	var panes []PaneInfo
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 9)
		if len(parts) >= 5 {
			pane := PaneInfo{
				ID:       parts[0],
				Width:    parseInt(parts[1]),
				Height:   parseInt(parts[2]),
				Active:   parts[3] == "1",
				WindowID: parts[4],
			}
			
			// Add process information if available
			if len(parts) >= 9 {
				pane.PID = parseInt(parts[5])
				pane.CurrentCommand = parts[6]
				pane.StartCommand = parts[7]
				pane.CurrentPath = parts[8]
				
				// Only try to get full command if it's not a shell
				if pane.PID > 0 && !isShell(pane.CurrentCommand) {
					fullCmd := c.getFullCommand(pane.PID)
					if fullCmd != "" && !strings.HasPrefix(fullCmd, "-") {
						pane.CurrentCommand = fullCmd
					}
				}
			}
			
			panes = append(panes, pane)
		}
	}
	return panes, nil
}

func (c *Client) CapturePane(paneID string) ([]string, error) {
	// Use -e to capture ANSI escape sequences  
	// Use -E to preserve trailing spaces on each line
	// Note: Removed -J flag as it was causing issues with prompt display
	output, err := c.runCommand("capture-pane", "-p", "-t", paneID, "-e", "-E")
	if err != nil {
		return nil, err
	}

	lines := strings.Split(output, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

func (c *Client) CapturePaneWithHistory(paneID string, startLine int) ([]string, error) {
	// Capture pane with scrollback starting from a specific line
	// -S specifies start line (negative for lines before visible, 0 for visible start)
	// -E specifies end line (positive for lines after visible end)
	// -e captures ANSI escape sequences
	// -E preserves trailing spaces
	// Note: Removed -J flag as it was causing issues with prompt display
	args := []string{"capture-pane", "-p", "-t", paneID, "-e", "-E"}
	if startLine < 0 {
		args = append(args, "-S", fmt.Sprintf("%d", startLine))
	}
	
	output, err := c.runCommand(args...)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(output, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

func (c *Client) GetPaneCursor(paneID string) (row, col int, err error) {
	output, err := c.runCommand("display-message", "-p", "-t", paneID, "#{cursor_y}:#{cursor_x}")
	if err != nil {
		return 0, 0, err
	}
	
	parts := strings.Split(strings.TrimSpace(output), ":")
	if len(parts) == 2 {
		row = parseInt(parts[0])
		col = parseInt(parts[1])
	}
	return row, col, nil
}

func (c *Client) GetPaneProcessInfo(paneID string) (*PaneProcessInfo, error) {
	output, err := c.runCommand("display-message", "-p", "-t", paneID, 
		"#{pane_pid}:#{pane_current_command}:#{pane_current_path}:#{pane_start_command}")
	if err != nil {
		return nil, err
	}
	
	parts := strings.SplitN(strings.TrimSpace(output), ":", 4)
	if len(parts) < 4 {
		return nil, fmt.Errorf("unexpected output format")
	}
	
	pid := parseInt(parts[0])
	info := &PaneProcessInfo{
		PID:            pid,
		CurrentCommand: parts[1],
		CurrentPath:    parts[2],
		StartCommand:   parts[3],
	}
	
	// Only try to get full command if it's not a shell
	if pid > 0 && !isShell(info.CurrentCommand) {
		fullCmd := c.getFullCommand(pid)
		if fullCmd != "" && !strings.HasPrefix(fullCmd, "-") {
			info.CurrentCommand = fullCmd
		}
	}
	
	return info, nil
}

// getFullCommand retrieves the full command line with arguments for a given PID
func (c *Client) getFullCommand(pid int) string {
	if runtime.GOOS == "darwin" {
		// On macOS, we need to get the actual running process, not the shell
		// First try to get child processes of the given PID
		cmd := exec.Command("pgrep", "-P", fmt.Sprintf("%d", pid))
		output, err := cmd.Output()
		if err == nil && len(output) > 0 {
			// Get the first child process
			childPids := strings.Split(strings.TrimSpace(string(output)), "\n")
			if len(childPids) > 0 && childPids[0] != "" {
				childPid := parseInt(childPids[0])
				if childPid > 0 {
					// Get the command of the child process
					cmd = exec.Command("ps", "-p", fmt.Sprintf("%d", childPid), "-o", "command=")
					output, err = cmd.Output()
					if err == nil {
						result := strings.TrimSpace(string(output))
						if result != "" && !strings.HasPrefix(result, "-") {
							return result
						}
					}
				}
			}
		}
		
		// Fallback to original PID
		cmd = exec.Command("ps", "-p", fmt.Sprintf("%d", pid), "-o", "command=")
		output, err = cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(output))
	} else {
		// On Linux, read from /proc
		cmd := exec.Command("cat", fmt.Sprintf("/proc/%d/cmdline", pid))
		output, err := cmd.Output()
		if err != nil {
			return ""
		}
		
		result := strings.TrimSpace(string(output))
		// /proc/pid/cmdline uses null bytes as separators
		result = strings.ReplaceAll(result, "\x00", " ")
		return result
	}
}

func (c *Client) runCommand(args ...string) (string, error) {
	cmd := exec.Command("tmux", args...)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	
	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("tmux %s: %v - %s", args[0], err, stderr.String())
	}
	
	return out.String(), nil
}

func parseInt(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

func isShell(cmd string) bool {
	shells := []string{"bash", "zsh", "sh", "fish", "tcsh", "csh", "ksh"}
	for _, shell := range shells {
		if cmd == shell {
			return true
		}
	}
	return false
}

type SessionInfo struct {
	ID   string
	Name string
}

type WindowInfo struct {
	ID   string
	Name string
}

type PaneInfo struct {
	ID             string
	Width          int
	Height         int
	Active         bool
	WindowID       string
	PID            int
	CurrentCommand string
	StartCommand   string
	CurrentPath    string
}

type PaneProcessInfo struct {
	PID            int
	CurrentCommand string
	CurrentPath    string
	StartCommand   string
}