package tests

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ghi/internal/quality"
)

type fakeRunner struct {
	failAnalyze, failFormat bool
	tokens                  []quality.Token
}

func (f fakeRunner) Analyze(name string, source []byte) (quality.Analysis, error) {
	if f.failAnalyze {
		return quality.Analysis{}, errors.New("parser unavailable")
	}
	findings := []quality.Finding{}
	if strings.Contains(string(source), "badname") {
		findings = append(findings, quality.Finding{Rule: "naming", Message: "name does not match style", Line: 1, Column: 1})
	}
	return quality.Analysis{SchemaVersion: 1, Filename: name, SHA256: fmt.Sprintf("%x", sha256.Sum256(source)), Capabilities: []string{"syntax", "tokens", "delimiterPairs"}, Tokens: f.tokens, Diagnostics: findings}, nil
}

func (f fakeRunner) Format(name string, source []byte) ([]byte, error) {
	if f.failFormat {
		return nil, errors.New("formatter failed")
	}
	return []byte(strings.ReplaceAll(string(source), "fmtbad", "formatted")), nil
}

func project(t *testing.T, source string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.ghi")
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return dir, file
}

func invoke(t *testing.T, runner quality.Runner, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := quality.RunWithRunner(args, &out, &errOut, runner)
	return code, out.String(), errOut.String()
}

func TestFormatCheckReportsDifferenceWithoutWrite(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, _, _ := invoke(t, fakeRunner{}, "format", "--check", dir)
	if code != 1 {
		t.Fatalf("want formatting exit 1, got %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("format --check wrote source")
	}
}

func TestFixDryRunShowsDiffWithoutWrite(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, output, _ := invoke(t, fakeRunner{}, "fix", "--dry-run", dir)
	if code != 0 || !strings.Contains(output, "-fmtbad") || !strings.Contains(output, "+formatted") {
		t.Fatalf("diff missing: code=%d output=%q", code, output)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("dry run wrote source")
	}
}

func TestJSONLintReportCanBeConsumed(t *testing.T) {
	dir, _ := project(t, "badname\n")
	code, output, _ := invoke(t, fakeRunner{}, "lint", "--json", dir)
	if code != 0 {
		t.Fatalf("warning must not fail CI: %d", code)
	}
	var report struct {
		Diagnostics []quality.Finding `json:"diagnostics"`
		Remaining   int               `json:"remaining"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil || len(report.Diagnostics) != 1 || report.Diagnostics[0].Severity != "warning" || report.Remaining != 1 {
		t.Fatalf("bad JSON report: %v %q", err, output)
	}
}

type concurrentRunner struct {
	path string
	fakeRunner
}

type secondFileConcurrentRunner struct {
	second string
	fakeRunner
}

func (r secondFileConcurrentRunner) Format(name string, source []byte) ([]byte, error) {
	if name == r.second {
		if err := os.WriteFile(r.second, []byte("concurrent edit\n"), 0600); err != nil {
			return nil, err
		}
	}
	return []byte(strings.ReplaceAll(string(source), "fmtbad", "formatted")), nil
}

func TestLaterFileConflictKeepsEarlierCompletedFile(t *testing.T) {
	dir, first := project(t, "fmtbad\n")
	second := filepath.Join(dir, "z.ghi")
	if err := os.WriteFile(second, []byte("fmtbad\n"), 0600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := invoke(t, secondFileConcurrentRunner{second: second}, "quality", dir)
	if code != 2 {
		t.Fatalf("wanted conflict exit 2, got %d", code)
	}
	firstContent, _ := os.ReadFile(first)
	secondContent, _ := os.ReadFile(second)
	if string(firstContent) != "formatted\n" || string(secondContent) != "concurrent edit\n" {
		t.Fatalf("per-file commit semantics broken: %q %q", firstContent, secondContent)
	}
}

func TestSymlinkTargetFailsClosed(t *testing.T) {
	dir, _ := project(t, "fmtbad\n")
	link := filepath.Join(dir, "linked.ghi")
	if err := os.Symlink(filepath.Join(dir, "main.ghi"), link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	code, _, _ := invoke(t, fakeRunner{}, "format", dir)
	if code != 2 {
		t.Fatalf("symlink source accepted: %d", code)
	}
}

func (r concurrentRunner) Format(name string, source []byte) ([]byte, error) {
	if err := os.WriteFile(r.path, []byte("concurrent edit\n"), 0600); err != nil {
		return nil, err
	}
	return []byte("formatted\n"), nil
}

func TestConcurrentEditIsNeverOverwritten(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, _, _ := invoke(t, concurrentRunner{path: file}, "format", dir)
	if code != 2 {
		t.Fatalf("wanted concurrency refusal, got %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "concurrent edit\n" {
		t.Fatal("concurrent edit lost")
	}
}

func TestRunFormatsThenReportsRemaining(t *testing.T) {
	dir, file := project(t, "fmtbad badname\n")
	if err := os.WriteFile(filepath.Join(dir, "quality.json"), []byte(`{"version":1,"rules":{"naming":{"severity":"error"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	code, output, _ := invoke(t, fakeRunner{}, "quality", dir)
	if code != 1 || !strings.Contains(output, "fixed: 1") || !strings.Contains(output, "remaining: 1") {
		t.Fatalf("counts/exit wrong: %d %q", code, output)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "formatted badname\n" {
		t.Fatal("safe formatting not applied")
	}
}

type parameterRunner struct{ fakeRunner }

func (p parameterRunner) Analyze(name string, source []byte) (quality.Analysis, error) {
	text := string(source)
	tokens := []quality.Token{}
	if strings.HasPrefix(text, "func f(") {
		parameter := "unused"
		if strings.Contains(text, "func f(_ int)") {
			parameter = "_"
		}
		start := 7
		tokens = []quality.Token{
			{Kind: "func", Text: "func", Start: 0, End: 4}, {Kind: "IDENT", Text: "f", Start: 5, End: 6},
			{Kind: "(", Text: "(", Start: 6, End: 7, Matching: 5},
			{Kind: "IDENT", Text: parameter, Start: start, End: start + len(parameter), Line: 1, Column: 8},
			{Kind: "IDENT", Text: "int", Start: start + len(parameter) + 1, End: start + len(parameter) + 4},
			{Kind: ")", Text: ")", Matching: 2}, {Kind: "{", Text: "{", Matching: 7}, {Kind: "}", Text: "}", Matching: 6},
		}
	}
	return quality.Analysis{SchemaVersion: 1, Filename: name, SHA256: fmt.Sprintf("%x", sha256.Sum256(source)), Capabilities: []string{"syntax", "tokens", "delimiterPairs"}, Tokens: tokens}, nil
}

func TestFixRenamesOnlyUnreferencedPlainParameter(t *testing.T) {
	dir, file := project(t, "func f(unused int) {}\n")
	code, output, _ := invoke(t, parameterRunner{}, "fix", dir)
	if code != 0 || !strings.Contains(output, "fixed: 1") {
		t.Fatalf("safe fix missing: %d %q", code, output)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "func f(_ int) {}\n" {
		t.Fatalf("unexpected fix %q", content)
	}
}

func TestRunDryRunPreviewsWithoutWrite(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, output, _ := invoke(t, fakeRunner{}, "quality", "--dry-run", dir)
	if code != 0 || !strings.Contains(output, "fixed: 0") || !strings.Contains(output, "would fix: 1") {
		t.Fatalf("preview counts wrong: %d %q", code, output)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("run dry run wrote source")
	}
}

func TestAnalyzeFailureLeavesSourceUntouched(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, _, _ := invoke(t, fakeRunner{failAnalyze: true}, "quality", dir)
	if code != 2 {
		t.Fatalf("want operational exit 2, got %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("source changed after analysis failure")
	}
}

func TestFormatterFailureLeavesSourceUntouched(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	code, _, _ := invoke(t, fakeRunner{failFormat: true}, "format", dir)
	if code != 2 {
		t.Fatalf("want operational exit 2, got %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("source changed after formatter failure")
	}
}

func TestInvalidConfigFailsClosed(t *testing.T) {
	dir, file := project(t, "fmtbad\n")
	if err := os.WriteFile(filepath.Join(dir, "quality.json"), []byte(`{"version":1,"rules":{"naming":{"severity":"extreme"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := invoke(t, fakeRunner{}, "quality", dir)
	if code != 2 {
		t.Fatalf("want config exit 2, got %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "fmtbad\n" {
		t.Fatal("invalid config changed source")
	}
}

func TestNoCheckCommand(t *testing.T) {
	dir, _ := project(t, "value\n")
	code, _, stderr := invoke(t, fakeRunner{}, "check", dir)
	if code != 2 || !strings.Contains(stderr, "unknown command") {
		t.Fatalf("unexpected command accepted: %d %q", code, stderr)
	}
}

func TestEmptyCatchAndUnreachableUseCompilerTokens(t *testing.T) {
	dir, _ := project(t, "ignored by fake parser\n")
	tokens := []quality.Token{
		{Kind: "{", Text: "{", Matching: 8, Line: 1, Column: 1},
		{Kind: "IDENT", Text: "catch", Line: 2, Column: 1},
		{Kind: "IDENT", Text: "err", Line: 2, Column: 7},
		{Kind: "IDENT", Text: "GoError", Line: 2, Column: 11},
		{Kind: "{", Text: "{", Matching: 5, Line: 2, Column: 19},
		{Kind: "}", Text: "}", Matching: 4, Line: 2, Column: 20},
		{Kind: "return", Text: "return", Line: 3, Column: 1},
		{Kind: ";", Text: "\n", Implicit: true, Line: 3, Column: 7},
		{Kind: "}", Text: "}", Matching: 0, Line: 4, Column: 1},
	}
	code, output, _ := invoke(t, fakeRunner{tokens: tokens}, "lint", dir)
	if code != 0 || !strings.Contains(output, "empty_catch") {
		t.Fatalf("empty catch missed: %d %q", code, output)
	}
}

func TestConservativeUnusedLocalRequiresNoOtherNameOccurrence(t *testing.T) {
	dir, _ := project(t, "ignored by fake parser\n")
	tokens := []quality.Token{
		{Kind: "IDENT", Text: "lost", Line: 1, Column: 1},
		{Kind: ":=", Text: ":=", Line: 1, Column: 6},
		{Kind: "INT", Text: "1", Line: 1, Column: 9},
		{Kind: ";", Text: "\n", Implicit: true},
		{Kind: "IDENT", Text: "used", Line: 2, Column: 1},
		{Kind: ":=", Text: ":=", Line: 2, Column: 6},
		{Kind: "INT", Text: "2", Line: 2, Column: 9},
		{Kind: ";", Text: "\n", Implicit: true},
		{Kind: "IDENT", Text: "used", Line: 3, Column: 1},
	}
	code, output, _ := invoke(t, fakeRunner{tokens: tokens}, "lint", dir)
	if code != 1 || strings.Count(output, "[unused_local]") != 1 {
		t.Fatalf("unused under-approximation wrong: %d %q", code, output)
	}
}

func TestIdenticalConditionAndBranchAreReported(t *testing.T) {
	dir, _ := project(t, "ignored by fake parser\n")
	tokens := []quality.Token{
		{Kind: "if", Text: "if"}, {Kind: "IDENT", Text: "a"}, {Kind: "{", Text: "{", Matching: 6},
		{Kind: "IDENT", Text: "x"}, {Kind: "(", Text: "(", Matching: 5}, {Kind: ")", Text: ")", Matching: 4}, {Kind: "}", Text: "}", Matching: 2},
		{Kind: "else", Text: "else"}, {Kind: "if", Text: "if"}, {Kind: "IDENT", Text: "a"}, {Kind: "{", Text: "{", Matching: 14},
		{Kind: "IDENT", Text: "y"}, {Kind: "(", Text: "(", Matching: 13}, {Kind: ")", Text: ")", Matching: 12}, {Kind: "}", Text: "}", Matching: 10},
		{Kind: "else", Text: "else"}, {Kind: "{", Text: "{", Matching: 20},
		{Kind: "IDENT", Text: "y"}, {Kind: "(", Text: "(", Matching: 19}, {Kind: ")", Text: ")", Matching: 18}, {Kind: "}", Text: "}", Matching: 16},
	}
	code, output, _ := invoke(t, fakeRunner{tokens: tokens}, "lint", dir)
	if code != 0 || !strings.Contains(output, "[identical_condition]") || !strings.Contains(output, "[identical_branch]") {
		t.Fatalf("duplicate checks missed: %d %q", code, output)
	}
}

func TestDisabledUnusedParameterIsNotFixed(t *testing.T) {
	dir, file := project(t, "func f(unused int) {}\n")
	if err := os.WriteFile(filepath.Join(dir, "quality.json"), []byte(`{"version":1,"rules":{"unused_parameter":{"severity":"off"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := invoke(t, parameterRunner{}, "fix", dir)
	if code != 0 {
		t.Fatalf("fix failed %d", code)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "func f(unused int) {}\n" {
		t.Fatal("disabled rule was fixed")
	}
}
