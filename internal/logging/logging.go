package logging

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Config holds logging configuration
type Config struct {
	// Directory to write log files (defaults to current directory)
	Dir string
	// Level sets the minimum log level
	Level zerolog.Level
	// Console enables console output (in addition to file)
	Console bool
}

// Setup initializes logging to a timestamped file
func Setup(cfg Config) (*os.File, error) {
	if cfg.Dir == "" {
		cfg.Dir = "."
	}

	// Create log directory if needed
	if err := os.MkdirAll(cfg.Dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create log directory: %w", err)
	}

	// Create timestamped log file
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("conductor_%s.log", timestamp)
	logPath := filepath.Join(cfg.Dir, filename)

	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	// Set up writers
	var writers []io.Writer
	writers = append(writers, file)

	if cfg.Console {
		writers = append(writers, zerolog.ConsoleWriter{
			Out:        os.Stderr,
			TimeFormat: time.Kitchen,
		})
	}

	// Configure zerolog
	multi := io.MultiWriter(writers...)
	log.Logger = zerolog.New(multi).With().Timestamp().Logger()
	zerolog.SetGlobalLevel(cfg.Level)

	log.Info().Str("file", logPath).Msg("logging initialized")

	return file, nil
}

// SetupFileOnly sets up logging to file only (no console output)
func SetupFileOnly(dir string) (*os.File, error) {
	return Setup(Config{
		Dir:     dir,
		Level:   zerolog.DebugLevel,
		Console: false,
	})
}

// SetupQuiet disables all logging output
func SetupQuiet() {
	zerolog.SetGlobalLevel(zerolog.Disabled)
}
