#!/bin/bash
# Post-tool hook for cw session tracking
# Reads JSON input from stdin and extracts tool info

# Read JSON from stdin
INPUT=$(cat)

# Extract fields using jq (or basic parsing if jq unavailable)
if command -v jq &> /dev/null; then
    SESSION_ID=$(echo "$INPUT" | jq -r '.session_id // empty')
    TOOL_NAME=$(echo "$INPUT" | jq -r '.tool_name // empty')
    TOOL_RESPONSE=$(echo "$INPUT" | jq -r '.tool_response | tostring // empty')
else
    # Fallback: extract session_id with grep/sed
    SESSION_ID=$(echo "$INPUT" | grep -o '"session_id":"[^"]*"' | cut -d'"' -f4)
    TOOL_NAME=$(echo "$INPUT" | grep -o '"tool_name":"[^"]*"' | cut -d'"' -f4)
    TOOL_RESPONSE=""
fi

# Skip if no session ID
[ -z "$SESSION_ID" ] && exit 0

# Record activity with output for ref detection
if [ -n "$TOOL_RESPONSE" ] && [ "$TOOL_RESPONSE" != "null" ]; then
    cw event activity --session-id "$SESSION_ID" --tool "$TOOL_NAME" --output "$TOOL_RESPONSE"
else
    cw event activity --session-id "$SESSION_ID" --tool "$TOOL_NAME"
fi
