package logging

import "log/slog"

// Setup sets the minimum level of the default slog logger and returns it.
// Unknown or empty levels fall back to info.
func Setup(logLevel string) slog.Level {
	level := slog.LevelInfo
	if err := level.UnmarshalText([]byte(logLevel)); err != nil {
		level = slog.LevelInfo
	}
	slog.SetLogLoggerLevel(level)
	return level
}
