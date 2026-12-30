package cli_test

import (
	"archive/zip"
	"bytes"
	"context"
	"ghi/internal/compiler"
	"ghi/tests/fixture"
	"github.com/arm092/mojave/pkg/mojave"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestSemanticNamespaceReuse(t *testing.T) {
	dir := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := fixture.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("base/base.ghi", `namespace base
import strconv "go:strconv"
public class Box[T any] {
 public value T
 constructor(value T) { this.value = value }
 public func get() T { return this.value }
 public func parse(s string = "7") int { return strconv.Atoi(s) }
 public func fail() { throw new Exception("cached") }
}
`)
	write("model/model.ghi", `namespace model
import base.Box
public class Number extends Box[int] { constructor(value int = 4) { parent(value) } }
`)
	write("independent/reader.ghi", `namespace independent
class Reader {
 public func read(n int) int { if n<0 { throw new Exception("cached",9) }; return n }
}
`)
	write("independent/value.ghi", `namespace independent
public func Value() int {
 r:=new Reader()
 try {return r.read(-1)} catch err Exception {return err.code}
 return 0
}
`)
	main := `namespace main
import model.Number
import independent
import strings "go:strings"
func main() {
 n := new Number()
 println(n.get(), n.parse(), independent.Value())
 try { n.fail() } catch err Exception { println(strings.HasSuffix(err.stackTrace[0].file,"box.ghi"),err.stackTrace[0].line) }
}
`
	write("main.ghi", main)
	var stats compiler.CheckStats
	options := compiler.Options{Dir: dir, Stats: &stats}
	build := func() {
		t.Helper()
		result, err := compiler.Build(context.Background(), options)
		if err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(result.Executable).CombinedOutput()
		if err != nil || strings.ReplaceAll(string(out), "\r\n", "\n") != "4 7 9\ntrue 8\n" {
			t.Fatalf("%v: %s", err, out)
		}
	}
	build()
	if len(stats.ReusedNamespaces) != 0 {
		t.Fatalf("cold reuse: %+v", stats)
	}
	write("main.ghi", main+"\n// edit caller\n")
	build()
	if !slices.Equal(stats.CheckedNamespaces, []string{"main"}) || !slices.Equal(stats.ReusedNamespaces, []string{"base", "independent", "model"}) {
		t.Fatalf("caller edit: %+v", stats)
	}
	write("model/model.ghi", `namespace model
import base.Box
public class Number extends Box[int] { constructor(value int = 4) { parent(value) } public func extra() int { return this.get() } }
`)
	build()
	if !slices.Equal(stats.ReusedNamespaces, []string{"independent"}) {
		t.Fatalf("inheritance edit: %+v", stats)
	}
	write("independent/value.ghi", "namespace independent\npublic func Value() string { return \"changed\" }\n")
	write("main.ghi", strings.Replace(main, "independent.Value()", "independent.Value() + 1", 1))
	if err := compiler.Check(context.Background(), options); err == nil {
		t.Fatal("changed dependency API accepted")
	}
	if slices.Contains(stats.ReusedNamespaces, "main") || slices.Contains(stats.ReusedNamespaces, "independent") {
		t.Fatalf("stale dependency reused: %+v", stats)
	}
}

func TestCachedBuildWaitsForDependencyVerification(t *testing.T) {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	module := "module example.test/verified\ngo 1.26.0\n"
	for name, content := range map[string]string{"go.mod": module, "value.go": "package verified\nfunc Value() int {return 1}\n"} {
		file, err := writer.Create("example.test/verified@v1.0.0/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/example.test/verified/@v/v1.0.0.info":
			w.Write([]byte(`{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`))
		case "/example.test/verified/@v/v1.0.0.mod":
			w.Write([]byte(module))
		case "/example.test/verified/@v/v1.0.0.zip":
			w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GOPROXY", server.URL)
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOFLAGS", "-modcacherw")
	cache := t.TempDir()
	t.Setenv("GOMODCACHE", cache)
	dir := t.TempDir()
	for name, content := range map[string]string{
		"mojave.json": `{"version":1,"goDependencies":{"example.test/verified":"v1.0.0"}}`,
		"main.ghi":    "namespace main\nimport verified \"go:example.test/verified\"\nfunc main(){println(verified.Value())}\n",
	} {
		if err := fixture.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := mojave.Install(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	result, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(result.Executable)
	if err != nil {
		t.Fatal(err)
	}
	// Same API and valid Go code: only checksum verification should reject it.
	moduleSource := filepath.Join(cache, "example.test/verified@v1.0.0/value.go")
	if err := os.Chmod(moduleSource, 0600); err != nil {
		t.Fatal(err)
	}
	if err := fixture.WriteFile(moduleSource, []byte("package verified\nfunc Value() int {return 99}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "modified") {
		t.Fatalf("altered dependency accepted: %v", err)
	}
	after, err := os.ReadFile(result.Executable)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed verification replaced the executable")
	}
	// Restore the extracted source, then alter only the cached ZIP while its
	// ziphash and the locked checksum still describe the original download.
	if err := fixture.WriteFile(moduleSource, []byte("package verified\nfunc Value() int {return 1}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var altered bytes.Buffer
	zw := zip.NewWriter(&altered)
	for name, content := range map[string]string{"go.mod": module, "value.go": "package verified\nfunc Value() int {return 99}\n"} {
		entry, err := zw.Create("example.test/verified@v1.0.0/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(cache, "cache/download/example.test/verified/@v/v1.0.0.zip")
	if err := os.Chmod(zipPath, 0600); err != nil {
		t.Fatal(err)
	}
	if err := fixture.WriteFile(zipPath, altered.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "zip has been modified") {
		t.Fatalf("altered ZIP accepted: %v", err)
	}
	after, err = os.ReadFile(result.Executable)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("ZIP failure replaced executable")
	}
}

// A cached successful check must never hide edits, missing files or invalid
// code, nor replace the last working executable after a failed compilation.
func TestIncrementalBuildInvalidation(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := fixture.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("main.ghi", "namespace main\nimport model\nfunc main(){println(model.Value())}\n")
	write("model/value.ghi", "namespace model\npublic func Value() int { return 1 }\n")
	options := compiler.Options{Dir: dir, Output: filepath.Join(dir, "result.exe")}
	run := func(want string) {
		t.Helper()
		out, err := exec.Command(options.Output).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Fatalf("run: %v, %s; want %s", err, out, want)
		}
	}
	build := func(want string) {
		t.Helper()
		if _, err := compiler.Build(context.Background(), options); err != nil {
			t.Fatal(err)
		}
		run(want)
	}
	state := filepath.Join(dir, ".ghi/build/state.json")
	build("1")
	before, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	build("1")
	after, err := os.Stat(state)
	if err != nil {
		t.Fatal(err)
	}
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("unchanged build did not reuse validated generation")
	}

	write("model/value.ghi", "namespace model\npublic func Value() int { return 2 }\n")
	build("2")
	write("model/value.ghi", "namespace model\npublic func Value() int { return \"invalid\" }\n")
	if _, err := compiler.Build(context.Background(), options); err == nil {
		t.Fatal("cached check hid a type error")
	}
	run("2")
	write("model/value.ghi", "namespace model\npublic func Value() int { return 2 }\n")
	write("extra/invalid.ghi", "namespace extra\npublic func Invalid() int { return \"invalid\" }\n")
	if err := compiler.Check(context.Background(), compiler.Options{Dir: dir}); err == nil {
		t.Fatal("cache hid an added invalid namespace")
	}
	if err := os.Remove(filepath.Join(dir, "extra/invalid.ghi")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "model/value.ghi")); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(context.Background(), options); err == nil {
		t.Fatal("cache hid a deleted dependency")
	}
	write("model/value.ghi", "namespace model\npublic func Value() int { return 2 }\n")
	build("2")
	write(".ghi/build/work/model/ghi_source_0.go", "corrupted generated source")
	build("2")
	write(".ghi/build/state.json", "interrupted metadata")
	build("2")

	// An editor overlay and debug build must not populate or consume a cached
	// production check: their semantic input / metadata requirements differ.
	saved, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	options.Overlay = map[string][]byte{filepath.Join(dir, "model/value.ghi"): []byte("namespace model\npublic func Value() int { return 3 }\n")}
	build("3")
	options.Overlay = nil
	options.Debug = true
	build("2")
	actual, err := os.ReadFile(state)
	if err != nil || string(saved) != string(actual) {
		t.Fatal("overlay/debug changed production cache")
	}
	options.Debug = false
	t.Setenv("GOFLAGS", "-tags=ghi_cache_test")
	build("2")
	actual, err = os.ReadFile(state)
	if err != nil || string(saved) == string(actual) {
		t.Fatal("changed Go build settings did not invalidate generation")
	}
}

func TestIncrementalConcurrentBuilds(t *testing.T) {
	dir := t.TempDir()
	if err := fixture.WriteFile(filepath.Join(dir, "main.ghi"), []byte("namespace main\nfunc main(){println(42)}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for _, name := range []string{"first.exe", "second.exe"} {
		wait.Go(func() {
			result, err := compiler.Build(context.Background(), compiler.Options{Dir: dir, Output: filepath.Join(dir, name)})
			if err != nil {
				t.Error(err)
				return
			}
			out, err := exec.Command(result.Executable).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != "42" {
				t.Errorf("concurrent build: %v: %s", err, out)
			}
		})
	}
	wait.Wait()
}

func TestIncrementalLocalGoDependency(t *testing.T) {
	dir := t.TempDir()
	dep := filepath.Join(dir, "native")
	if err := os.MkdirAll(dep, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":          "module app\ngo 1.26.0\nrequire example.test/native v0.0.0\nreplace example.test/native => ./native\n",
		"native/go.mod":   "module example.test/native\ngo 1.26.0\n",
		"native/value.go": "package native\nfunc Value() int {return 1}\n",
		"main.ghi":        "namespace main\nimport native \"go:example.test/native\"\nfunc main(){ var value int = native.Value(); println(value) }\n",
	}
	for name, content := range files {
		if err := fixture.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	options := compiler.Options{Dir: dir}
	for i := 0; i < 2; i++ {
		if err := compiler.Check(context.Background(), options); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.WriteFile(filepath.Join(dep, "value.go"), []byte("package native\nfunc Value() string {return \"changed API\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := compiler.Check(context.Background(), options); err == nil || !strings.Contains(err.Error(), "main.ghi") {
		t.Fatalf("cached native API: %v", err)
	}
}
