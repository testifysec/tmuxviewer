#!/bin/bash

# Create a new tmux session named "demo"
tmux new-session -d -s demo

# Send commands to the session
tmux send-keys -t demo 'n=1; while true; do echo "hello $n"; n=$((n+1)); sleep 1; done' C-m

echo "Demo tmux session 'demo' created!"
echo "It will print 'hello \$n' where n increments every second"
echo ""
echo "You can attach to it with: tmux attach -t demo"
echo "Or view it in the tmux viewer at: http://localhost:8765?session=\$demo"