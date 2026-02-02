# Example Configuration

## Setup

1. Build and install `cw`:
   ```bash
   go build -o cw .
   sudo mv cw /usr/local/bin/  # or add to PATH
   ```

2. Copy the hook script:
   ```bash
   mkdir -p ~/.claude/hooks
   cp scripts/post-tool-hook.sh ~/.claude/hooks/
   chmod +x ~/.claude/hooks/post-tool-hook.sh
   ```

3. Add hooks to `~/.claude/settings.json`:
   ```json
   {
     "hooks": {
       "SessionStart": [
         {
           "hooks": [
             {
               "type": "command",
               "command": "cw event session-start --session-id $CLAUDE_SESSION_ID --dir \"$CLAUDE_PROJECT_DIR\""
             }
           ]
         }
       ],
       "PostToolUse": [
         {
           "matcher": "Bash|Edit|Write|Read",
           "hooks": [
             {
               "type": "command",
               "command": "~/.claude/hooks/post-tool-hook.sh"
             }
           ]
         }
       ],
       "SessionEnd": [
         {
           "hooks": [
             {
               "type": "command",
               "command": "cw event session-end --session-id $CLAUDE_SESSION_ID"
             }
           ]
         }
       ]
     }
   }
   ```

## How It Works

### Session Tracking
- **SessionStart**: Registers the session in cw's database
- **PostToolUse**: Records activity and parses tool output for task references (LIN-XXX, #XXX)
- **SessionEnd**: Marks the session as complete

### Reference Auto-Detection
The `post-tool-hook.sh` script:
1. Reads JSON input from Claude (includes `tool_response`)
2. Extracts the tool output
3. Passes it to `cw event activity --output` for reference parsing

This means when Claude outputs something like "Created PR #42" or "Working on LIN-123", those refs are automatically linked to your session.

## Using with `cw start`

If you use `cw start` to launch sessions, it handles session registration automatically. The hooks then provide:
- Activity tracking during the session
- Automatic reference detection from tool output
