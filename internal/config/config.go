// internal/config/config.go
package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	DBPath     string
	TmuxPrefix string
}

func Load() *Config {
	// Allow override via env for testing
	dbPath := os.Getenv("CW_DB")
	if dbPath == "" {
		home, _ := os.UserHomeDir()
		dbPath = filepath.Join(home, ".claude", "cw.db")
	}

	tmuxPrefix := os.Getenv("CW_TMUX_PREFIX")
	if tmuxPrefix == "" {
		tmuxPrefix = "cw"
	}

	return &Config{
		DBPath:     dbPath,
		TmuxPrefix: tmuxPrefix,
	}
}
