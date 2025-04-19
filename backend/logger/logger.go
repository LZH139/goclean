package logger

import (
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"
)

var (
	// Logger is the global logger instance
	Logger zerolog.Logger
)

// Config represents logger configuration options
type Config struct {
	// Level sets the minimum level of logs to output
	Level string
	// Output specifies where to write logs
	Output io.Writer
	// UseConsoleWriter determines if logs should be formatted for console
	UseConsoleWriter bool
	// TimeFormat defines the format for timestamps
	TimeFormat string
}

// DefaultConfig returns a default configuration
func DefaultConfig() Config {
	return Config{
		Level:            "info",
		Output:           os.Stdout,
		UseConsoleWriter: true,
		TimeFormat:       time.RFC3339,
	}
}

// Init initializes the logger with the provided configuration
func Init(config Config) {
	// Set global log level
	level, err := zerolog.ParseLevel(config.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)

	// Set time field format
	zerolog.TimeFieldFormat = config.TimeFormat

	// Create output writer
	var output io.Writer = config.Output
	if config.UseConsoleWriter {
		output = zerolog.ConsoleWriter{
			Out:        config.Output,
			TimeFormat: config.TimeFormat,
		}
	}

	// Initialize global logger
	Logger = zerolog.New(output).With().Timestamp().Caller().Logger()
}

// SetLevel changes the current log level
func SetLevel(level string) {
	lvl, err := zerolog.ParseLevel(level)
	if err != nil {
		Error().Err(err).Str("level", level).Msg("Invalid log level, using info")
		lvl = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(lvl)
}

// Debug returns a debug logger
func Debug() *zerolog.Event {
	return Logger.Debug()
}

// Info returns an info logger
func Info() *zerolog.Event {
	return Logger.Info()
}

// Warn returns a warning logger
func Warn() *zerolog.Event {
	return Logger.Warn()
}

// Error returns an error logger
func Error() *zerolog.Event {
	return Logger.Error()
}

// Fatal returns a fatal logger
func Fatal() *zerolog.Event {
	return Logger.Fatal()
}

// Print logs a message with no level
func Print(msg string) {
	Logger.Print(msg)
}

// InitDefault initializes the logger with default configuration
func InitDefault() {
	Init(DefaultConfig())
}

func init() {
	// Initialize with default settings when package is imported
	InitDefault()
}
