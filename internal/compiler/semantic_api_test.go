package compiler

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func semanticTest(t *testing.T, dir string, r SemanticRequest) fact {
	t.Helper()
	out, err := AnalyzeSemantic(context.Background(), dir, r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func semanticFind(t *testing.T, out fact, section, key string, value any) fact {
	t.Helper()
	for _, v := range out[section].([]fact) {
		if v[key] == value {
			return v
		}
	}
	t.Fatalf("missing %s %s=%v: %v", section, key, value, out["diagnostics"])
	return nil
}
func TestSemanticBuffers(t *testing.T) {
	dir := t.TempDir()
	const original = "namespace main\nclass User { public name string }\n"
	const source = "namespace main\nfunc first[T any](items []T) T { return items[0] }\nfunc main(){\n users := []User{}\n u := first(users)\n { u := 42; println(u) }\n println(u.name)\n}\n"
	for name, body := range map[string]string{"user.ghi": original, "main.ghi": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	main := strings.ReplaceAll(source, "name)", "title)")
	req := SemanticRequest{SchemaVersion: 1, Cursor: &SemanticCursor{"main.ghi", strings.Index(main, "u.title")}, Overlays: map[string]string{"main.ghi": main, "user.ghi": strings.Replace(original, "name string", "title string", 1)}, Rename: "person"}
	out := semanticTest(t, dir, req)
	if out["complete"] != true {
		t.Fatal(out["diagnostics"])
	}
	field := semanticFind(t, out, "symbols", "name", "title")
	if semanticFind(t, out, "references", "start", req.Cursor.Offset+2)["symbolId"] != field["symbolId"] {
		t.Fatal("wrong field")
	}
	typ := semanticFind(t, out, "calls", "start", strings.Index(main, "first(users)"))["substitutions"].(fact)["T"]
	if semanticFind(t, out, "types", "typeId", typ)["display"] != "User" {
		t.Fatal(typ)
	}
	rename := out["rename"].(fact)
	if rename["allowed"] != true || len(rename["edits"].([]fact)) != 2 {
		t.Fatal(rename)
	}
	for _, edit := range rename["edits"].([]fact) {
		if edit["start"] != strings.Index(main, "u := first") && edit["start"] != req.Cursor.Offset {
			t.Fatal(edit)
		}
	}
	req.Rename = "users"
	req.SnapshotID = out["snapshotId"].(string)
	if semanticTest(t, dir, req)["rename"].(fact)["allowed"] != false {
		t.Fatal("capture")
	}
	delete(req.Overlays, "user.ghi")
	if _, err := AnalyzeSemantic(context.Background(), dir, req); err == nil {
		t.Fatal("missing stale snapshot error")
	}
	for name, want := range map[string]string{"user.ghi": original, "main.ghi": source} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Fatal(name)
		}
	}
}
func TestSemanticRecovery(t *testing.T) {
	dir := t.TempDir()
	text := "namespace main\r\nfunc main(){\r\n // Հայերեն 🐍\r\n u := new User()\r\n u."
	req := SemanticRequest{SchemaVersion: 1, Cursor: &SemanticCursor{"main.ghi", len(text)}, Overlays: map[string]string{"main.ghi": text, "user.ghi": "namespace main\nclass User { public name string }"}}
	out := semanticTest(t, dir, req)
	if out["complete"] != false || semanticFind(t, out, "diagnostics", "code", "incomplete_selector")["start"] != len(text)-1 {
		t.Fatal(out["diagnostics"])
	}
	field := semanticFind(t, out, "symbols", "name", "name")
	ids := out["completion"].(fact)["members"].([]string)
	if len(ids) != 1 || ids[0] != field["symbolId"] {
		t.Fatal(ids)
	}
	semanticFind(t, out, "files", "sha256", fmt.Sprintf("%x", sha256.Sum256([]byte(text))))
	req.Cursor = nil
	req.Overlays["main.ghi"] = "namespace main\nfunc main(){"
	out = semanticTest(t, dir, req)
	semanticFind(t, out, "symbols", "name", "User")
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
func TestSemanticTypes(t *testing.T) {
	text := "namespace main\nimport strconv \"go:strconv\"\nfunc f(u ?User){ if u == nil {return}; println(u.name); u = nil; println(u) }\nfunc main(){ m:=map[string]int{}; n,ok:=m[\"x\"]; println(n,ok,strconv.Atoi(\"1\")) }"
	out := semanticTest(t, t.TempDir(), SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{"main.ghi": text, "user.ghi": "namespace main\nclass User { public name string }"}})
	if out["complete"] != true {
		t.Fatal(out["diagnostics"])
	}
	narrow := semanticFind(t, out, "references", "start", strings.Index(text, "u.name"))
	reset := semanticFind(t, out, "references", "start", strings.Index(text, "u) }"))
	if narrow["narrowed"] != true || reset["typeId"] != narrow["declaredTypeId"] || reset["narrowed"] != nil {
		t.Fatal(narrow, reset)
	}
	if semanticFind(t, out, "expressions", "commaOK", true)["type"] != "(int, bool)" || semanticFind(t, out, "expressions", "errorBridge", true)["type"] != "int" {
		t.Fatal("result types")
	}
}
func TestSemanticAmbiguity(t *testing.T) {
	out := semanticTest(t, t.TempDir(), SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{"main.ghi": "namespace main\nfunc main(){ var u any; u.name() }", "left.ghi": "namespace main\ninterface Left { func name() string }", "right.ghi": "namespace main\ninterface Right { func name() string }"}})
	ref := semanticFind(t, out, "references", "status", "ambiguous")
	if ref["symbolId"] != "" || len(ref["candidates"].([]string)) != 2 || out["complete"] != false {
		t.Fatal(ref)
	}
}
func TestSemanticConstructor(t *testing.T) {
	out := semanticTest(t, "../../examples/language-features", SemanticRequest{SchemaVersion: 1, Tests: true})
	if out["complete"] != true {
		t.Fatal(out["diagnostics"])
	}
	semanticFind(t, out, "files", "test", true)
	semanticFind(t, out, "references", "role", "namedArgument")
	for _, call := range out["calls"].([]fact) {
		a := call["arguments"].([]fact)
		if len(a) == 3 && a[0]["parameter"] == "name" && a[1]["parameter"] == "id" && a[2]["parameter"] == "nickname" && a[2]["default"] == true {
			return
		}
	}
	t.Fatal("missing named constructor arguments")
}

func TestSemanticStructuralMethods(t *testing.T) {
	main := "namespace main\nfunc f(l Left,r Right){println(l.name(),r.name())}\nfunc main(){}"
	req := SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{"main.ghi": main, "left.ghi": "namespace main\ninterface Left { func name() string }", "right.ghi": "namespace main\ninterface Right { func name() string }", "user.ghi": "namespace main\nclass User {public func name() string {return \"\"}}"}}
	out := semanticTest(t, t.TempDir(), req)
	if out["complete"] != true || len(out["relations"].([]fact)) != 4 {
		t.Fatal(out["diagnostics"], out["relations"])
	}
	for _, item := range []struct{ call, file string }{{"l.name", "left.ghi"}, {"r.name", "right.ghi"}} {
		ref := semanticFind(t, out, "references", "start", strings.Index(main, item.call)+2)
		if !strings.Contains(ref["symbolId"].(string), item.file+"#") {
			t.Fatal(ref)
		}
	}
}

func TestSemanticProjectRename(t *testing.T) {
	dir := t.TempDir()
	main := "namespace main\nfunc main(){println(new User().label())}"
	body := "namespace main\nclass User implements Named { public func label() string {return \"x\"} }"
	if err := os.WriteFile(filepath.Join(dir, "user.ghi"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	r := SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{"main.ghi": main, "named.ghi": "namespace main\ninterface Named {func label() string}"}, Cursor: &SemanticCursor{"main.ghi", strings.Index(main, "User")}, Rename: "Customer"}
	plan := semanticTest(t, dir, r)["rename"].(fact)
	if plan["allowed"] != true || len(plan["edits"].([]fact)) != 2 || len(plan["fileMoves"].([]fact)) != 1 {
		t.Fatal(plan)
	}
	r.Cursor.Offset = strings.Index(main, "label")
	r.Rename = "title"
	plan = semanticTest(t, dir, r)["rename"].(fact)
	if plan["allowed"] != true || len(plan["edits"].([]fact)) != 3 {
		t.Fatal(plan)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "user.ghi")); err != nil || string(b) != body {
		t.Fatal("source changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "customer.ghi")); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
}
func TestSemanticMemberCompletion(t *testing.T) {
	for _, tc := range []struct{ imports, expr, name string }{
		{"", "([]User{})[0].", "name"},
		{"import time \"go:time\"", "time.Now().", "Year"},
		{"import strings \"go:strings\"", "strings.", "TrimSpace"},
	} {
		src := "namespace main\n" + tc.imports + "\nfunc main(){ " + tc.expr
		r := SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{"main.ghi": src, "user.ghi": "namespace main\nclass User {public name string}"}, Cursor: &SemanticCursor{"main.ghi", len(src)}}
		out := semanticTest(t, t.TempDir(), r)
		found := false
		for _, key := range out["completion"].(fact)["members"].([]string) {
			if semanticFind(t, out, "symbols", "symbolId", key)["name"] == tc.name {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s: %v", tc.expr, out["diagnostics"])
		}
	}
}

func TestSemanticQualifiedInterface(t *testing.T) {
	req := SemanticRequest{SchemaVersion: 1, Overlays: map[string]string{
		"main.ghi":                   "namespace main\nimport domain.task\nfunc printTask(t task.Task){println(t.id)}\nfunc main(){}",
		"domain/task/task.ghi":       "namespace domain.task\npublic class Task { public id int }",
		"domain/task/repository.ghi": "namespace domain.task\nimport context \"go:context\"\npublic interface Repository { func Find(ctx context.Context, id int) Task }",
	}}
	out := semanticTest(t, t.TempDir(), req)
	if out["referencesComplete"] != true {
		t.Fatal(out["diagnostics"], out["references"])
	}
	if semanticFind(t, out, "symbols", "name", "ctx")["kind"] != "parameter" {
		t.Fatal("interface parameter")
	}
}

func TestSemanticSelectorInCall(t *testing.T) {
	for _, suffix := range []string{"println(u.", "println(len(u.\r\n", "println(u.)\n}", "println(], u."} {
		src := "namespace main\nfunc main(){u:=new User(); " + suffix
		pos := strings.Index(src, "u.") + 2
		out := semanticTest(t, t.TempDir(), SemanticRequest{SchemaVersion: 1, Cursor: &SemanticCursor{"main.ghi", pos}, Overlays: map[string]string{"main.ghi": src, "user.ghi": "namespace main\nclass User { public name string }"}})
		for _, diag := range out["diagnostics"].([]fact) {
			start, end := diag["start"].(int), diag["end"].(int)
			if start < 0 || end < start || end > len(src) {
				t.Fatalf("%q: %v", suffix, diag)
			}
		}
		if !strings.Contains(suffix, "]") {
			field := semanticFind(t, out, "symbols", "name", "name")
			ids := out["completion"].(fact)["members"].([]string)
			if len(ids) != 1 || ids[0] != field["symbolId"] {
				t.Fatalf("%q: %v %v", suffix, ids, out["diagnostics"])
			}
		}
	}
}
