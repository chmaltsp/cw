# Example Configuration

## hooks.json

Copy this to `~/.claude/settings.json` to enable automatic session tracking.

This configuration:
- Registers sessions when Claude starts
- Tracks activity on Bash, Edit, and Write tool usage
- Marks sessions complete when Claude exits

### Environment Variables

The hooks use these Claude-provided variables:
- `$CLAUDE_SESSION_ID` - Unique session identifier
- `$TOOL_NAME` - Name of the tool being used (for PostToolUse)
- `$PWD` - Current working directory

### Usage with cw start

If you use `cw start` to launch Claude sessions, the session registration
and cleanup is handled automatically. The hooks provide additional activity
tracking during the session.
