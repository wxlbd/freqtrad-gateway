package logging

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestNew_RespectsLevel(t *testing.T) {
	output := captureStderr(t, func() {
		logger := New("warn", true)
		logger.Info("hidden")
	})

	if strings.TrimSpace(output) != "" {
		t.Fatalf("expected no output, got %q", output)
	}
}

func TestNew_JSONFormat(t *testing.T) {
	output := captureStderr(t, func() {
		logger := New("info", true)
		logger.Info("hello")
	})

	lines := nonEmptyLines(output)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d: %q", len(lines), output)
	}

	var record map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
		t.Fatalf("expected valid JSON, got %q: %v", lines[0], err)
	}

	if record["msg"] != "hello" {
		t.Fatalf("expected msg hello, got %v", record["msg"])
	}
	if _, ok := record["level"]; !ok {
		t.Fatalf("expected level field, got %v", record)
	}
}

func TestNew_InvalidLevel_FallsBack(t *testing.T) {
	output := captureStderr(t, func() {
		logger := New("invalid", true)
		if logger == nil {
			t.Fatal("expected non-nil logger")
		}
		logger.Info("visible")
	})

	lines := nonEmptyLines(output)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %q", len(lines), output)
	}

	var warnRecord map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &warnRecord); err != nil {
		t.Fatalf("expected valid JSON warning, got %q: %v", lines[0], err)
	}
	if warnRecord["level"] != "WARN" {
		t.Fatalf("expected WARN level, got %v", warnRecord["level"])
	}
	msg, _ := warnRecord["msg"].(string)
	if !strings.Contains(msg, "falling back to info") {
		t.Fatalf("expected fallback warning, got %q", msg)
	}

	var infoRecord map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &infoRecord); err != nil {
		t.Fatalf("expected valid JSON info, got %q: %v", lines[1], err)
	}
	if infoRecord["level"] != "INFO" {
		t.Fatalf("expected INFO level, got %v", infoRecord["level"])
	}
	if infoRecord["msg"] != "visible" {
		t.Fatalf("expected msg visible, got %v", infoRecord["msg"])
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	oldStderr := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}

	os.Stderr = writer
	defer func() {
		os.Stderr = oldStderr
	}()

	done := make(chan string, 1)
	go func() {
		var buffer bytes.Buffer
		_, _ = io.Copy(&buffer, reader)
		done <- buffer.String()
	}()

	fn()

	if err := writer.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	return <-done
}

func nonEmptyLines(output string) []string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			filtered = append(filtered, line)
		}
	}
	return filtered
}
