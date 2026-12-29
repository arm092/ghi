package language_test

import (
	"bytes"
	"context"
	"ghi/internal/compiler"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledTesting(t *testing.T) {
	var log bytes.Buffer
	opts := compiler.TestOptions{Dir: filepath.Join("..", "..", "examples", "testing"), Log: &log, Verbose: true, Cover: true}
	if err := compiler.Test(context.Background(), opts); err != nil || !strings.Contains(log.String(), "PASS: TestUsers") || !strings.Contains(log.String(), "users/router.ghi: 100.0%") {
		t.Fatalf("%v\n%s", err, log.String())
	}
	dir := namespaceProject(t, map[string]string{
		"main.ghi":                 "namespace main\nfunc main(){}",
		"tests/fixtures/input.ghi": "not valid Ghi",
		"tests/nested/check.ghi": `namespace tests.nested
import ghi.test as suite
func TestFailures(t *suite.T) {
 suite.Equal(t, "not valid Ghi", suite.Fixture(t,"input.ghi"))
 suite.True(t,false)
 suite.JSONEqual(t,"9007199254740992","9007199254740993")
 suite.Require(t,false,"stop here")
 t.Error("continued after fatal")
}
func TestEscape(t *suite.T){suite.Fixture(t,"../../main.ghi")}
`,
	})
	log.Reset()
	err := compiler.Test(context.Background(), compiler.TestOptions{Dir: dir, Log: &log})
	if err == nil || strings.Contains(log.String(), "continued after fatal") {
		t.Fatalf("failure contract: %v %s", err, log.String())
	}
	for _, want := range []string{"expected true", "9007199254740993", "stop here", "fixture \"../../main.ghi\"", "FAIL: TestEscape"} {
		if !strings.Contains(log.String(), want) {
			t.Fatalf("missing %q: %s", want, log.String())
		}
	}
	dir = namespaceProject(t, map[string]string{"main.ghi": "namespace main\nimport ghi.test\nfunc main(){_=test.Equal}"})
	if err := compiler.Check(context.Background(), compiler.Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), "only under tests/") {
		t.Fatalf("production import: %v", err)
	}
}
