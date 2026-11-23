package logging

import (
	"io"
	"log/slog"
)

func NewLogger(w io.Writer, level slog.Level, secrets []string) *slog.Logger {
	if w == nil {
		w = io.Discard
	}
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(NewRedactingHandler(base, secrets))
}
