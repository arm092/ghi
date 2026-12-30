package tests

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ghi/internal/quality"
)

func TestRealCompilerSafeParameterBoundaries(t *testing.T) {
	cases := []struct{ name, source, expected string }{
		{"public named API", "namespace main\npublic func f(unused int) {}\nfunc main() {}\n", "func f(unused int)"},
		{"plain", "namespace main\nfunc f(unused int) { println(\"x\") }\nfunc main() { f(1) }\n", "func f(_ int)"},
		{"method", "namespace main\nclass Box { public func f(unused int) { println(\"x\") } }\nfunc main() {}\n", "func f(unused int)"},
		{"default", "namespace main\nfunc f(unused int = 1) { println(\"x\") }\nfunc main() { f() }\n", "func f(unused int = 1)"},
		{"closure", "namespace main\nfunc main() { f := func(unused int) { println(\"x\") }; f(1) }\n", "func(unused int)"},
		{"referenced", "namespace main\nfunc f(unused int) { println(unused) }\nfunc main() { f(1) }\n", "func f(unused int)"},
		{"grouped", "namespace main\nfunc f(a, b int) { println(\"x\") }\nfunc main() { f(1, 2) }\n", "func f(a, b int)"},
		{"independent", "namespace main\nfunc f(first int, second bool) { println(\"x\") }\nfunc main() { f(1, true) }\n", "func f(_ int, _ bool)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, file := project(t, tc.source)
			var out, errOut bytes.Buffer
			code := quality.RunWithRunner([]string{"quality", dir}, &out, &errOut, quality.CompilerRunner{})
			if code != 0 {
				t.Fatalf("run failed %d: %s %s", code, out.String(), errOut.String())
			}
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(content), tc.expected) {
				t.Fatalf("unsafe or missing edit: %s", content)
			}
		})
	}
}

func TestRealCompilerSyntaxFailurePreservesSource(t *testing.T) {
	dir, file := project(t, "namespace main\nfunc broken( {\n")
	before, _ := os.ReadFile(file)
	var out, errOut bytes.Buffer
	code := quality.RunWithRunner([]string{"quality", dir}, &out, &errOut, quality.CompilerRunner{})
	if code != 2 || !strings.Contains(errOut.String(), "unclosed") {
		t.Fatalf("syntax error not reported: code=%d stderr=%q", code, errOut.String())
	}
	after, _ := os.ReadFile(filepath.Clean(file))
	if !bytes.Equal(before, after) {
		t.Fatal("syntax failure changed source")
	}
}
