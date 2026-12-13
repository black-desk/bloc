// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package progress renders a lightweight, thread-safe single-line terminal
// progress bar to an io.Writer (typically stderr).
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Bar renders progress for a fixed total number of items.
type Bar struct {
	mu        sync.Mutex
	w         io.Writer
	label     string
	total     int
	done      int
	width     int
	enabled   bool
	lastDraw  time.Time
	startedAt time.Time
	finished  bool
}

// IsTTY reports whether w is an *os.File connected to a character device.
func IsTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// New creates a progress bar. If enabled is false or total <= 0, all methods
// are no-ops.
func New(w io.Writer, label string, total int, enabled bool) *Bar {
	now := time.Now()
	b := &Bar{
		w:         w,
		label:     label,
		total:     total,
		width:     28,
		enabled:   enabled && total > 0 && w != nil,
		startedAt: now,
	}
	if b.enabled {
		b.drawLocked(true)
	}
	return b
}

// Inc increments the completed count by 1 and redraws if not throttled.
func (b *Bar) Inc() {
	if !b.enabled {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished {
		return
	}
	b.done++
	if b.done > b.total {
		b.done = b.total
	}
	b.drawLocked(b.done == b.total)
}

// Finish clears the progress line so subsequent output starts cleanly.
func (b *Bar) Finish() {
	if !b.enabled {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.finished {
		return
	}
	b.finished = true
	fmt.Fprint(b.w, "\r\033[K")
}

func (b *Bar) drawLocked(force bool) {
	now := time.Now()
	if !force && now.Sub(b.lastDraw) < 50*time.Millisecond {
		return
	}
	b.lastDraw = now

	pct := float64(b.done) * 100.0 / float64(b.total)
	filled := int(float64(b.width) * float64(b.done) / float64(b.total))
	if filled > b.width {
		filled = b.width
	}
	var bar string
	if filled >= b.width {
		bar = strings.Repeat("=", b.width)
	} else if filled > 0 {
		bar = strings.Repeat("=", filled-1) + ">" + strings.Repeat(" ", b.width-filled)
	} else {
		bar = strings.Repeat(" ", b.width)
	}
	elapsed := now.Sub(b.startedAt).Truncate(100 * time.Millisecond)
	if b.done > 0 && b.done < b.total && elapsed >= 500*time.Millisecond {
		rem := time.Duration(float64(elapsed) * float64(b.total-b.done) / float64(b.done))
		rem = rem.Truncate(time.Second)
		fmt.Fprintf(b.w, "\r\033[K%s [%s] %d/%d (%.0f%%) %s ETA %s",
			b.label, bar, b.done, b.total, pct, elapsed, rem)
		return
	}
	fmt.Fprintf(b.w, "\r\033[K%s [%s] %d/%d (%.0f%%) %s",
		b.label, bar, b.done, b.total, pct, elapsed)
}

// Spinner renders indeterminate progress (e.g. streaming git log) with a live
// counter and elapsed time.
type Spinner struct {
	mu        sync.Mutex
	w         io.Writer
	label     string
	unit      string
	count     int
	frame     int
	enabled   bool
	lastDraw  time.Time
	startedAt time.Time
	finished  bool
}

var spinFrames = []byte{'|', '/', '-', '\\'}

// NewSpinner creates a spinner. If enabled is false, all methods are no-ops.
func NewSpinner(w io.Writer, label, unit string, enabled bool) *Spinner {
	s := &Spinner{
		w:         w,
		label:     label,
		unit:      unit,
		enabled:   enabled && w != nil,
		startedAt: time.Now(),
	}
	if s.enabled {
		s.drawLocked(true)
	}
	return s
}

// Inc increments the counter and redraws if not throttled.
func (s *Spinner) Inc() {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return
	}
	s.count++
	s.drawLocked(false)
}

// Finish clears the spinner line.
func (s *Spinner) Finish() {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return
	}
	s.finished = true
	fmt.Fprint(s.w, "\r\033[K")
}

func (s *Spinner) drawLocked(force bool) {
	now := time.Now()
	if !force && now.Sub(s.lastDraw) < 80*time.Millisecond {
		return
	}
	s.lastDraw = now
	ch := spinFrames[s.frame%len(spinFrames)]
	s.frame++
	elapsed := now.Sub(s.startedAt).Truncate(100 * time.Millisecond)
	fmt.Fprintf(s.w, "\r\033[K%s %c %d %s (%s)", s.label, ch, s.count, s.unit, elapsed)
}
