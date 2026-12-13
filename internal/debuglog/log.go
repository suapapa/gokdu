// Package debuglog writes detailed progress logs when LOG_LEVEL is DEBUG.
package debuglog

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	mu  sync.Mutex
	out io.Writer = os.Stderr
)

// Enabled reports whether LOG_LEVEL is DEBUG.
func Enabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("LOG_LEVEL")), "DEBUG")
}

// Debugf writes one debug line to stderr when debug logging is enabled.
func Debugf(format string, args ...any) {
	if !Enabled() {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	fmt.Fprintf(out, "%s debug %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
}
