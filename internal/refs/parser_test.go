// internal/refs/parser_test.go
package refs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseLinearRefs(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"Working on LIN-421", []string{"LIN-421"}},
		{"LIN-421 and LIN-389", []string{"LIN-421", "LIN-389"}},
		{"No references here", nil},
		{"Mixed: LIN-1, PR #99, LIN-2", []string{"LIN-1", "LIN-2"}},
		{"lowercase lin-123 doesn't match", nil},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			refs := ParseLinearRefs(tt.input)
			assert.Equal(t, tt.expected, refs)
		})
	}
}

func TestParsePRRefs(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"Created PR #127", []string{"#127"}},
		{"See #1, #2, #3", []string{"#1", "#2", "#3"}},
		{"Issue #50 and PR #51", []string{"#50", "#51"}},
		{"No hash refs", nil},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			refs := ParsePRRefs(tt.input)
			assert.Equal(t, tt.expected, refs)
		})
	}
}

func TestParseAllRefs(t *testing.T) {
	input := "Working on LIN-421, created PR #89"
	refs := ParseAll(input)

	assert.Contains(t, refs, Ref{Type: "linear", ID: "LIN-421"})
	assert.Contains(t, refs, Ref{Type: "github", ID: "#89"})
}
