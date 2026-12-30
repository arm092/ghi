package performance_test

import (
	"context"
	"ghi/internal/compiler"
	"ghi/internal/toolchain"
	"ghi/tests/fixture"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt in: GHI_PERF=1 go test ./tests/performance -run TestComparison -v -count=1.
// Compilation is outside the runtime benchmarks. Both binaries use the same Go.
func TestComparison(t *testing.T) {
	if os.Getenv("GHI_PERF") != "1" {
		t.Skip("set GHI_PERF=1 to run performance comparisons")
	}
	ctx := context.Background()
	goPath, err := (toolchain.Manager{}).Ensure(ctx)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, goPath, "version")
	version, err := command.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(strings.TrimSpace(string(version)))
	driver, err := os.ReadFile("testdata/driver.txt")
	if err != nil {
		t.Fatal(err)
	}
	binaries := map[string]string{}
	for _, language := range []string{"Go", "Ghi"} {
		dir := t.TempDir()
		ext := strings.ToLower(language)
		source, err := os.ReadFile("testdata/main." + ext)
		if err != nil {
			t.Fatal(err)
		}
		write := func(name string, source []byte) error {
			for part, text := range fixture.Split(map[string]string{name: string(source)}) {
				if err := os.WriteFile(filepath.Join(dir, part), []byte(text), 0600); err != nil {
					return err
				}
			}
			return nil
		}
		if err := write("main."+ext, append(source, driver...)); err != nil {
			t.Fatal(err)
		}
		if err := filepath.WalkDir("testdata/packages", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || filepath.Ext(path) != "."+ext {
				return nil
			}
			rel, err := filepath.Rel("testdata/packages", path)
			if err != nil {
				return err
			}
			target := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return write(rel, data)
		}); err != nil {
			t.Fatal(err)
		}
		binary := filepath.Join(dir, "bench.exe")
		started := time.Now()
		if language == "Ghi" {
			if candidate := os.Getenv("GHI_PERF_COMPILER"); candidate != "" {
				cmd := exec.CommandContext(ctx, candidate, "build", "-o", binary, dir)
				cmd.Env = append(os.Environ(), "GHI_GO="+goPath)
				var output []byte
				output, err = cmd.CombinedOutput()
				if err != nil {
					t.Log(string(output))
				}
			} else {
				_, err = compiler.Build(ctx, compiler.Options{Dir: dir, Output: binary})
			}
		} else {
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module benchmark\n\ngo 1.26\n"), 0600); err != nil {
				t.Fatal(err)
			}
			command := exec.CommandContext(ctx, goPath, "build", "-o", binary, "main.go")
			command.Dir, command.Env = dir, toolchain.Env()
			var output []byte
			output, err = command.CombinedOutput()
			if err != nil {
				t.Log(string(output))
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s build (informational, warm caches not controlled): %s", language, time.Since(started))
		stat, err := os.Stat(binary)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s binary bytes: %d", language, stat.Size())
		binaries[language] = binary
	}
	// Alternate order to reduce systematic thermal/order bias.
	for sample := 0; sample < 5; sample++ {
		order := []string{"Go", "Ghi"}
		if sample%2 == 1 {
			order[0], order[1] = order[1], order[0]
		}
		for _, language := range order {
			command := exec.CommandContext(ctx, binaries[language], "-test.benchtime=150ms")
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", language, err, output)
			}
			t.Logf("%s sample %d\n%s", language, sample+1, output)
		}
	}
}

// TestLanguageFeatures compares the combined new constructs with the same
// transformation in Go. Both programs check the observable result.
func TestLanguageFeatures(t *testing.T) {
	if os.Getenv("GHI_PERF") != "1" {
		t.Skip("set GHI_PERF=1 to benchmark development features")
	}
	ctx := context.Background()
	goPath, err := (toolchain.Manager{}).Ensure(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app := filepath.Join(dir, "ghi.exe")
	native := filepath.Join(dir, "go.exe")
	source := filepath.Join("testdata", "features")
	if out, err := exec.CommandContext(ctx, goPath, "build", "-o", native, filepath.Join(source, "go", "main.go")).CombinedOutput(); err != nil {
		t.Fatalf("Go: %v %s", err, out)
	}
	if candidate := os.Getenv("GHI_PERF_COMPILER"); candidate != "" {
		cmd := exec.CommandContext(ctx, candidate, "build", "-o", app, filepath.Join(source, "ghi"))
		cmd.Env = append(os.Environ(), "GHI_GO="+goPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Ghi: %v %s", err, out)
		}
	} else if _, err := compiler.Build(ctx, compiler.Options{Dir: filepath.Join(source, "ghi"), Output: app}); err != nil {
		t.Fatal(err)
	}
	for trial := 0; trial <= 5; trial++ {
		order := []string{native, app}
		if trial%2 == 1 {
			order[0], order[1] = order[1], order[0]
		}
		for _, bin := range order {
			out, err := exec.CommandContext(ctx, bin, "-test.benchtime=300ms").CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v %s", bin, err, out)
			}
			if trial > 0 {
				t.Logf("%s sample %d %s", filepath.Base(bin), trial, out)
			}
		}
	}
}
