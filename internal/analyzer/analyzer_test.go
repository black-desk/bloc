package analyzer

import "testing"

func TestAnalyzeCLineByLine(t *testing.T) {
	src := []byte(`// header comment

int a = 1; /* block start
   block end */ int b = 2;
char *s = "/* not a comment";
/* pure block
   comment */
int c = 3; // inline
`)
	fa, ok := Analyze("src/test.c", src)
	if !ok {
		t.Fatal("expected C file to be recognized")
	}
	if fa.Language != "C" {
		t.Errorf("Language = %q, want C", fa.Language)
	}
	want := []LineKind{
		Comment, // // header comment
		Blank,   // empty
		Code,    // int a = 1; /* block start
		Code,    // block end */ int b = 2;
		Code,    // char *s = "/* not a comment";
		Comment, // /* pure block
		Comment, // comment */
		Code,    // int c = 3; // inline
	}
	if len(fa.Lines) != len(want) {
		t.Fatalf("got %d lines (%v), want %d (%v)", len(fa.Lines), fa.Lines, len(want), want)
	}
	for i := range want {
		if fa.Lines[i] != want[i] {
			t.Errorf("line %d = %v, want %v", i+1, fa.Lines[i], want[i])
		}
	}
	if fa.Blank != 1 || fa.Comment != 3 || fa.Code != 4 {
		t.Errorf("counts = (%d/%d/%d), want (1/3/4)", fa.Blank, fa.Comment, fa.Code)
	}
}

func TestAnalyzeShellShebang(t *testing.T) {
	src := []byte("#!/bin/sh\n# comment\n\necho hi\n")
	fa, ok := Analyze("scripts/run.sh", src)
	if !ok {
		t.Fatal("expected shell script to be recognized")
	}
	if len(fa.Lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(fa.Lines))
	}
	if fa.Blank != 1 || fa.Comment+fa.Code != 3 {
		t.Errorf("unexpected counts: %+v", fa)
	}
}

func TestAnalyzeBinarySkipped(t *testing.T) {
	src := []byte{'i', 'n', 't', 0, 'a', '\n'}
	if _, ok := Analyze("bin.c", src); ok {
		t.Error("expected binary file to be skipped")
	}
}
