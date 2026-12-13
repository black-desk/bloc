package glob

import "testing"

func TestGlob(t *testing.T) {
	cases := []struct {
		pat  string
		name string
		want bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "a/b/main.go", true},
		{"*.go", "main.c", false},
		{"/*.go", "main.go", true},
		{"/*.go", "a/main.go", false},
		{"src/**/*.c", "src/a.c", true},
		{"src/**/*.c", "src/x/y/a.c", true},
		{"src/**/*.c", "other/a.c", false},
		{"*.{c,h}", "foo.c", true},
		{"*.{c,h}", "dir/foo.h", true},
		{"*.{c,h}", "dir/foo.go", false},
		{"foo?.txt", "foo1.txt", true},
		{"foo?.txt", "foo12.txt", false},
		{"[!a]*.txt", "b.txt", true},
		{"[!a]*.txt", "a.txt", false},
	}
	for _, tc := range cases {
		got, err := Match(tc.pat, tc.name)
		if err != nil {
			t.Fatalf("Match(%q, %q) error: %v", tc.pat, tc.name, err)
		}
		if got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.pat, tc.name, got, tc.want)
		}
	}
}
