package platform

import (
	"log/slog"
	"os"
)

// NewLogger membuat logger JSON ke stdout dan menjadikannya default.
func NewLogger() *slog.Logger {
	l := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(l)
	return l
}
