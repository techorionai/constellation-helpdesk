package services

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
)

// U27: the start log has the message when the FS is nil, and not otherwise.
func TestU27_NoWebUILog(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	logNoWebUI(log, nil)
	if got := strings.Count(buf.String(), "the binary has no web UI"); got != 1 {
		t.Fatalf("records with nil FS = %d, log = %q", got, buf.String())
	}
	buf.Reset()
	logNoWebUI(log, fstest.MapFS{"index.html": {Data: []byte("x")}})
	if buf.Len() != 0 {
		t.Fatalf("log with a MapFS = %q", buf.String())
	}
}
