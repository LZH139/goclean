package log

import (
	"goclean/config"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

var (
	// Logger is the global logger instance
	Logger zerolog.Logger
	// 文件输出
	fileWriter io.WriteCloser
	// 单例初始化保护
	once sync.Once
	// 默认日志文件路径
	defaultLogFile = path.Join(config.GocleanPath, config.LoggerFileName)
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
	// FilePath specifies the log file path, empty means no file output
	FilePath string
	// WriteToFile determines if logs should be written to a file
	WriteToFile bool
	// WriteToConsole determines if logs should be written to console
	WriteToConsole bool
}

// DefaultConfig returns a default configuration
func DefaultConfig() Config {
	return Config{
		Level:            "debug",
		Output:           os.Stdout,
		UseConsoleWriter: true,
		TimeFormat:       time.RFC3339,
		FilePath:         defaultLogFile,
		WriteToFile:      true,
		WriteToConsole:   true,
	}
}

// Init initializes the logger with the provided configuration
func Init(config Config) error {
	// Set global log level
	level, err := zerolog.ParseLevel(config.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)

	// Set time field format
	zerolog.TimeFieldFormat = config.TimeFormat

	// Create multi-writer for output to both console and file if needed
	var writers []io.Writer

	// Add console writer if needed
	if config.WriteToConsole {
		var consoleWriter io.Writer = config.Output
		if config.UseConsoleWriter {
			consoleWriter = zerolog.ConsoleWriter{
				Out:        config.Output,
				TimeFormat: config.TimeFormat,
			}
		}
		writers = append(writers, consoleWriter)
	}

	// Add file writer if needed
	if config.WriteToFile && config.FilePath != "" {
		// Close existing file writer if any
		if fileWriter != nil {
			fileWriter.Close()
		}

		// Create directory if it doesn't exist
		dir := filepath.Dir(config.FilePath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return err
			}
		}

		// Open log file
		file, err := os.OpenFile(config.FilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		fileWriter = file
		writers = append(writers, file)
	}

	// Create multi-writer
	var output io.Writer
	if len(writers) == 1 {
		output = writers[0]
	} else {
		output = io.MultiWriter(writers...)
	}

	// Initialize global logger
	Logger = zerolog.New(output).With().Timestamp().Caller().Logger()
	return nil
}

// SetLogFile changes the log file path and reinitializes the logger
func SetLogFile(filePath string) error {
	config := DefaultConfig()
	config.FilePath = filePath
	return Init(config)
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

// Close properly closes the logger and any open file handles
func Close() error {
	if fileWriter != nil {
		return fileWriter.Close()
	}
	return nil
}

// ConfigureLogger allows changing the logger configuration after initialization
func ConfigureLogger(logLevel string, logFile string, writeToConsole bool) error {
	cc := DefaultConfig()
	cc.Level = logLevel
	cc.FilePath = logFile
	cc.WriteToConsole = writeToConsole
	return Init(cc)
}

func init() {
	// 使用sync.Once确保初始化只执行一次
	once.Do(func() {
		// 配置调用者信息，只显示文件名和行号
		zerolog.CallerMarshalFunc = func(pc uintptr, file string, line int) string {
			return filepath.Base(file) + ":" + strconv.Itoa(line)
		}

		// 使用默认配置初始化日志
		cc := DefaultConfig()
		if err := Init(cc); err != nil {
			// 初始化失败，回退到只使用控制台输出
			cc.WriteToFile = false
			cc.WriteToConsole = true
			if initErr := Init(cc); initErr != nil {
				// 如果仍然失败，写入标准错误
				os.Stderr.WriteString("Failed to initialize logger: " + err.Error() + "\n")
			}
		}

		// 记录日志初始化成功
		Info().
			Str("level", cc.Level).
			Str("file", cc.FilePath).
			Bool("console", cc.WriteToConsole).
			Msg("Logger initialized successfully")
	})
}
