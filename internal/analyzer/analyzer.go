// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package analyzer classifies source files into languages and per-line
// Blank / Comment / Code kinds using boyter/scc's deterministic state machine.
package analyzer

import (
	"path"
	"sync"

	"github.com/boyter/scc/v3/processor"
)

// LineKind is the classification of a single line.
type LineKind uint8

const (
	Blank LineKind = iota
	Comment
	Code
)

func (k LineKind) String() string {
	switch k {
	case Blank:
		return "blank"
	case Comment:
		return "comment"
	case Code:
		return "code"
	default:
		return "unknown"
	}
}

// FileAnalysis holds scc's language detection and per-line classification.
type FileAnalysis struct {
	Path     string
	Language string
	Blank    int
	Comment  int
	Code     int
	Lines    []LineKind
}

var initOnce sync.Once

// Init initializes scc's internal language definitions once.
func Init() {
	initOnce.Do(func() {
		processor.ProcessConstants()
	})
}

type lineCollector struct {
	lines []LineKind
}

func (c *lineCollector) ProcessLine(_ *processor.FileJob, _ int64, lineType processor.LineType) bool {
	switch lineType {
	case processor.LINE_BLANK:
		c.lines = append(c.lines, Blank)
	case processor.LINE_COMMENT:
		c.lines = append(c.lines, Comment)
	case processor.LINE_CODE:
		c.lines = append(c.lines, Code)
	}
	return true
}

// Analyze detects the language of relPath from its name and content, and
// classifies every line as Blank, Comment, or Code. It returns (nil, false)
// for empty, unrecognized, or binary files.
func Analyze(relPath string, content []byte) (*FileAnalysis, bool) {
	Init()
	if len(content) == 0 {
		return nil, false
	}

	base := path.Base(relPath)
	possibleLangs, ext := processor.DetectLanguage(base)
	lang := processor.DetermineLanguage(base, "", possibleLangs, content)
	if lang == "" {
		return nil, false
	}

	col := &lineCollector{}
	job := &processor.FileJob{
		Language:          lang,
		PossibleLanguages: possibleLangs,
		Filename:          base,
		Extension:         ext,
		Location:          relPath,
		Content:           content,
		Bytes:             int64(len(content)),
		Callback:          col,
	}
	processor.CountStats(job)
	if job.Binary {
		return nil, false
	}

	return &FileAnalysis{
		Path:     relPath,
		Language: job.Language,
		Blank:    int(job.Blank),
		Comment:  int(job.Comment),
		Code:     int(job.Code),
		Lines:    col.lines,
	}, true
}
