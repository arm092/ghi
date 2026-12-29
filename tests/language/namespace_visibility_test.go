package language_test

import (
	"context"
	"ghi/internal/compiler"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These fixtures are authored in the strict layout: no fixture normalization or
// implicit public exports can mask namespace accessibility failures.
func namespaceProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestExplicitNamespaceExports(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi": `namespace main
import app.users as users
func main() {
 box := users.make()
 maker := users.make
 other := maker(5)
 users.count++
 count := &users.count
 *count += 2
 println(box.value, other.value, users.label(), users.code, users.count)
}
`,
		"app/users/box.ghi": `namespace app.users
public class Box[T any] {
 public value T
 constructor(value T) { this.value = value }
}
`,
		"app/users/functions.ghi": `namespace app.users
public func make(value int = 4) Box[int] { return new Box[int](value) }
private func decorate(value string) string { return value + "!" }
public func label() string { return decorate("ok") }
`,
		"app/users/constants.ghi": "namespace app.users\npublic const code = 7\n",
		"app/users/state.ghi":     "namespace app.users\npublic var count int = 0\n",
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "4 5 ok! 7 3\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestNamespacePrivateIsExact(t *testing.T) {
	for name, body := range map[string]string{
		"default uppercase":  "func Hidden() int {return 1}",
		"explicit uppercase": "private func Hidden() int {return 1}",
		"private constant":   "private const Hidden = 1",
	} {
		t.Run(name, func(t *testing.T) {
			expression := "users.Hidden()"
			if strings.Contains(body, "const") {
				expression = "users.Hidden"
			}
			dir := namespaceProject(t, map[string]string{
				"main.ghi":                "namespace main\nimport app.users as users\nfunc main(){_=" + expression + "}\n",
				"app/users/functions.ghi": "namespace app.users\n" + body + "\n",
			})
			err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), "private") {
				t.Fatalf("wanted private access error, got %v", err)
			}
		})
	}
	for _, target := range []string{"app.users", "app.users.repositories"} {
		t.Run(target, func(t *testing.T) {
			caller := "app.users.repositories"
			if target == caller {
				caller = "app.users"
			}
			dir := namespaceProject(t, map[string]string{
				"main.ghi": "namespace main\nfunc main(){}\n",
				strings.ReplaceAll(target, ".", "/") + "/functions.ghi": "namespace " + target + "\nprivate func Hidden() int {return 1}\n",
				strings.ReplaceAll(caller, ".", "/") + "/functions.ghi": "namespace " + caller + "\nimport " + target + " as other\nfunc read()int{return other.Hidden()}\n",
			})
			err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), "private") {
				t.Fatalf("wanted private access error, got %v", err)
			}
		})
	}
}

func TestPrivateTypeImportAndProtectedNamespace(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"private type": {
			"main.ghi":         "namespace main\nimport users.Secret\nfunc main(){_=new Secret()}\n",
			"users/secret.ghi": "namespace users\nclass Secret{}\n",
		},
		"protected declaration": {"main.ghi": "namespace main\nprotected func main(){}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			err := compiler.Check(context.Background(), compiler.Options{Dir: namespaceProject(t, files)})
			if err == nil || (!strings.Contains(err.Error(), "private") && !strings.Contains(err.Error(), "protected")) {
				t.Fatalf("wanted visibility error, got %v", err)
			}
		})
	}
}

func TestStrictProductionFileOrganization(t *testing.T) {
	for name, item := range map[string]struct{ file, source, want string }{
		"filename":          {"wrong.ghi", "class User{}", "user.ghi"},
		"snake case":        {"BadFile.ghi", "func helper(){}", "snake_case"},
		"two types":         {"a.ghi", "class A{};class B{}", "one named type"},
		"mixed functions":   {"user.ghi", "class User{};func helper(){}", "cannot mix"},
		"mixed constants":   {"functions.ghi", "const limit=1;func helper(){}", "cannot mix"},
		"blank initializer": {"user.ghi", "class User{};var _=1", "cannot mix"},
		"test suffix":       {"user_test.ghi", "class User{}", "user.ghi"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := namespaceProject(t, map[string]string{"main.ghi": "namespace main\nfunc main(){}\n", item.file: "namespace main\n" + item.source + "\n"})
			err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), item.want) {
				t.Fatalf("wanted %q, got %v", item.want, err)
			}
		})
	}
}

func TestLowercasePublicTypesAndProtectedInheritance(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi": `namespace main
import library.reader as Reader
import library.direction as Direction
import library as lib
import child.Child
func main() {
 var value Reader[int] = new Child()
 println(value.read(), lib.identity("generic"), Direction.North == Direction.North)
 var label lib.label = "named"
 println(label)
}
`,
		"library/reader.ghi": `namespace library
public abstract class reader[T any] {
 protected value int
 constructor(){this.value=8}
 protected func protectedRead() int {return this.value}
 public abstract func read() int
}
`,
		"library/direction.ghi": "namespace library\npublic enum direction{North,South}\n",
		"library/label.ghi":     "namespace library\npublic type label string\n",
		"library/functions.ghi": "namespace library\npublic func identity[T any](value T) T{return value}\n",
		"child/child.ghi": `namespace child
import library.reader as Reader
public class Child extends Reader[int] {
 public override func read()int{return parent.protectedRead()}
}
`,
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "8 generic true\nnamed\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestDefaultPrivateWithinNamespaceAndNativeGoIsolation(t *testing.T) {
	files := map[string]string{
		"main.ghi":    "namespace main\nfunc main(){println(Hidden())}\n",
		"helpers.ghi": "namespace main\nfunc Hidden()int{return 8}\n",
	}
	if err := compiler.Check(context.Background(), compiler.Options{Dir: namespaceProject(t, files)}); err != nil {
		t.Fatal(err)
	}
	dir := namespaceProject(t, map[string]string{
		"main.ghi": "namespace main\nimport users \"go:ghi.generated/users\"\nfunc main(){_=users.Hidden()}\n",
	})
	if err := compiler.Check(context.Background(), compiler.Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), "compiler-generated") {
		t.Fatalf("native import bypass: %v", err)
	}
}

func TestExplicitNamespaceTypeAnalysis(t *testing.T) {
	source := `namespace main
import library as lib
func main(){value:=lib.echo(3);_=value;_=lib.echo;var text lib.label="ok";_=text;_=lib.count}
`
	dir := namespaceProject(t, map[string]string{
		"main.ghi":              source,
		"library/functions.ghi": "namespace library\npublic func echo(value int)int{return value}\n",
		"library/label.ghi":     "namespace library\npublic type label string\n",
		"library/state.ghi":     "namespace library\npublic var count int\n",
	})
	result := compiler.AnalyzeExpressionTypes(context.Background(), dir, filepath.Join(dir, "main.ghi"), []byte(source))
	if len(result.Diagnostics) > 0 {
		t.Fatal(result.Diagnostics)
	}
	for expression, want := range map[string]string{"lib.echo(3)": "int", "lib.echo": "func(value int) int", "text": "lib.label", "lib.count": "int"} {
		start := strings.LastIndex(source, expression)
		found := false
		for _, value := range result.ExpressionTypes {
			if value.Start == start && value.End == start+len(expression) {
				found = value.Type == want
			}
		}
		if !found {
			t.Errorf("missing %s: %s in %v", expression, want, result.ExpressionTypes)
		}
	}
}

func TestNamespaceDefaultsUseDeclaringScope(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi": `namespace main
import config as cfg
func main(){fallback:=99;prefix:="caller";_=fallback;_=prefix;println(cfg.number(),cfg.name(),cfg.choose[int](),cfg.message)}
`,
		"config/functions.ghi": `namespace config
private func seed()int{return 2}
public func number(value int=seed()+fallback)int{return value}
public func name(value string=prefix)string{return value}
public func choose[T ~int](value T=0)T{return value}
`,
		"config/constants.ghi": "namespace config\nprivate const prefix=\"own\"\n",
		"config/state.ghi":     "namespace config\nprivate var fallback=5\npublic var message=\"hello\"\n",
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "7 own 0 hello\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestNamespaceDirectoriesMatchExactly(t *testing.T) {
	for name, source := range map[string]string{
		"wrong/functions.ghi":     "namespace app.users\nfunc helper(){}\n",
		"app.users/functions.ghi": "namespace app.users\nfunc helper(){}\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := namespaceProject(t, map[string]string{"main.ghi": "namespace main\nfunc main(){}\n", name: source})
			err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
			if err == nil || (!strings.Contains(err.Error(), "directory") && !strings.Contains(err.Error(), "directories")) {
				t.Fatalf("wanted namespace directory error, got %v", err)
			}
		})
	}
}

func TestNamespaceAccessRespectsLocalShadows(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi": `namespace main
import library as lib
func read(lib Local) int { return lib.Hidden() }
func main(){println(lib.visible(),read(new Local()))}
`,
		"local.ghi":             "namespace main\nclass Local{public func Hidden()int{return 9}}\n",
		"library/functions.ghi": "namespace library\nprivate func Hidden()int{return 1}\npublic func visible()int{return Hidden()}\n",
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "1 9\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestProtectedMemberIsNotNamespacePublic(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi":       "namespace main\nimport model.Base\nfunc main(){value:=new Base();_=value.hidden()}\n",
		"model/base.ghi": "namespace model\npublic class Base{protected func hidden()int{return 1}}\n",
	})
	err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("wanted protected access error, got %v", err)
	}
}

func TestLowercaseNamespaceErrorFunctions(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi": `namespace main
import library as lib
import errors "go:errors"
import io "go:io"
func main(){
 println(lib.read(false))
 try { lib.read(true) } catch e GoError { println(errors.Is(e.cause,io.EOF)) }
 reader:=lib.read
 try { reader(true) } catch e GoError { println(errors.Is(e.cause,io.EOF)) }
}
`,
		"library/functions.ghi": `namespace library
import io "go:io"
public func read(fail bool)(int,error){if fail{return 0,io.EOF};return 7,nil}
`,
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "7\ntrue\ntrue\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestNamespaceFunctionsWithUnnamedParameters(t *testing.T) {
	dir := namespaceProject(t, map[string]string{
		"main.ghi":              "namespace main\nimport library as lib\nfunc main(){lib.ignore(3);lib.discard(1,2,3);println(lib.value())}\n",
		"library/functions.ghi": "namespace library\npublic func ignore(int){}\npublic func discard(...int){}\nprivate func hidden(string)int{return 7}\npublic func value()int{return hidden(\"x\")}\n",
	})
	built, err := compiler.Build(context.Background(), compiler.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(built.Executable).CombinedOutput()
	if err != nil || string(out) != "7\n" {
		t.Fatalf("output=%q err=%v", out, err)
	}
}

func TestPrivateNamespaceTypeHeaderDiagnostics(t *testing.T) {
	for _, header := range []string{"extends lib.Secret", "implements lib.Contract"} {
		t.Run(header, func(t *testing.T) {
			dir := namespaceProject(t, map[string]string{
				"main.ghi":             "namespace main\nfunc main(){}\n",
				"child/child.ghi":      "namespace child\nimport library as lib\n\n\npublic class Child " + header + "{}\n",
				"library/secret.ghi":   "namespace library\nprivate class Secret{}\n",
				"library/contract.ghi": "namespace library\nprivate interface Contract{}\n",
			})
			err := compiler.Check(context.Background(), compiler.Options{Dir: dir})
			if err == nil || !strings.Contains(err.Error(), "child.ghi:5:") || !strings.Contains(err.Error(), "private") {
				t.Fatalf("wrong source diagnostic: %v", err)
			}
		})
	}
}
