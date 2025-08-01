# TMuxViewer Development Workflow

## Overview
TMuxViewer is a web-based viewer for tmux sessions that displays terminal output in real-time through WebSocket connections.

## Development Setup

### Running the Server
Always run the tmuxviewer server in a tmux session to ensure it continues running:

```bash
# Start the server in a tmux session
tmux new-session -d -s tmuxviewer-server "./tmuxviewer -addr :8765"

# View server logs
tmux attach -t tmuxviewer-server

# Kill and restart the server
pkill -f tmuxviewer
tmux new-session -d -s tmuxviewer-server "./tmuxviewer -addr :8765"
```

### Building the Project

```bash
# Build the server (from project root)
cd /Users/nkennedy/proj/tmuxviewer
go build -o tmuxviewer .

# Build the frontend WASM
cd frontend && GOOS=js GOARCH=wasm go build -o ../static/main.wasm
```

### Common Issues and Solutions

1. **Sessions not showing in UI**: This is often due to browser caching the old WASM file
   - Solution: Add cache-busting query parameter to WASM URL in index.html
   - Hard refresh browser (Cmd+Shift+R)

2. **WebSocket connection failing repeatedly**: Usually indicates gob encoding/decoding mismatch
   - Check that all types are registered in shared/protocol.go init()
   - Ensure frontend imports shared package for gob registration side effects
   - Check for deadlocks in session manager (see below)

3. **"No rule to make target 'build'"**: No Makefile exists
   - Use direct go build commands instead

4. **Deadlock in session manager**: If client connects but immediately disconnects
   - Check if updateSessions() is holding mutex while sending updates
   - Ensure GetSessions() can acquire read lock without blocking
   - Fix: Release mutex before sending updates through channels

## Debug Tips

1. Add logging to track message flow:
   - Server side: `log.Printf()` statements
   - Frontend: `js.Global().Get("console").Call("log", ...)`

2. Check tmux sessions are available:
   ```bash
   tmux list-sessions
   ```

3. Monitor server logs in real-time:
   ```bash
   tmux attach -t tmuxviewer-server
   ```

## Testing Features

1. Create test tmux sessions:
   ```bash
   tmux new-session -d -s test-session "echo 'Test output'; sleep infinity"
   ```

2. Access the viewer:
   ```
   http://localhost:8765
   ```

## Recent Features Added
- Loading bar for historical data (shows progress when loading tmux scrollback)
- Scroll lock button (🔓/🔒) to keep terminal scrolled to bottom
- Multi-view mode for viewing multiple tmux windows simultaneously
- Process metadata tracking (shows which process generated each line)
- Search and filter functionality