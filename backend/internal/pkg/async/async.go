package async

import (
	"log/slog"
	"runtime/debug"
)

// Go launches a named background goroutine with panic recovery.
// Bare `go func()` is forbidden across internal/module and internal/router by arch_gate_test.go.
func Go(taskName string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("background task panicked",
					slog.String("task", taskName),
					slog.Any("panic", r),
					slog.String("stack", string(debug.Stack())),
				)
			}
		}()
		fn()
	}()
}
