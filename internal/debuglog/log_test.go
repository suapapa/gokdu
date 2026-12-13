package debuglog

import (
	"bytes"
	"strings"
	"testing"
)

func TestDebugfWritesOnlyWhenDebug(t *testing.T) {
	var buf bytes.Buffer
	mu.Lock()
	prev := out
	out = &buf
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		out = prev
		mu.Unlock()
	})

	t.Setenv("LOG_LEVEL", "INFO")
	Debugf("hidden %s", "value")
	if buf.Len() != 0 {
		t.Fatalf("info level wrote %q", buf.String())
	}

	t.Setenv("LOG_LEVEL", "debug")
	Debugf("shown %s", "step")
	got := buf.String()
	if !strings.Contains(got, "debug shown step") {
		t.Fatalf("debug line = %q", got)
	}
}

func TestEnabledRequiresDebug(t *testing.T) {
	t.Setenv("LOG_LEVEL", "")
	if Enabled() {
		t.Fatal("empty LOG_LEVEL should stay quiet")
	}
	t.Setenv("LOG_LEVEL", "DEBUG")
	if !Enabled() {
		t.Fatal("DEBUG should enable logs")
	}
}
