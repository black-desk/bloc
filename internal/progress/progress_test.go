package progress

import (
	"bytes"
	"strings"
	"testing"
)

func TestBarOutputAndFinish(t *testing.T) {
	var buf bytes.Buffer
	b := New(&buf, "blame", 2, true)
	b.Inc()
	b.Inc()
	b.Finish()

	out := buf.String()
	if !strings.Contains(out, "blame [") {
		t.Errorf("expected progress bar output, got %q", out)
	}
	if !strings.Contains(out, "2/2 (100%)") {
		t.Errorf("expected 100%% completion in output, got %q", out)
	}
	if !strings.HasSuffix(out, "\r\033[K") {
		t.Errorf("expected Finish to clear line, got %q", out)
	}
}

func TestBarDisabledIsNoOp(t *testing.T) {
	var buf bytes.Buffer
	b := New(&buf, "blame", 5, false)
	b.Inc()
	b.Finish()
	if buf.Len() != 0 {
		t.Errorf("expected no output when disabled, got %q", buf.String())
	}
}
