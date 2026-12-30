package compiler

import (
	"context"
	"strings"
	"testing"
)

func TestObjectModifiers(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
class Base {
 constructor(protected readonly value int) {}
 public final func get() int {return this.value}
}
public final class Item extends Base {
 constructor(public readonly id int, private label string = "demo") {parent(id+1)}
 public func name() string {return this.label}
}
class Box[T any] {constructor(public readonly data T) {}}
func main(){x:=new Item(4); b:=new Box[Item](x); fmt.Println(b.data.id,x.get(),x.name())}
`})
	if got != "4 5 demo\n" {
		t.Fatal(got)
	}
}
func TestInvalidObjectModifiers(t *testing.T) {
	for _, tt := range []struct{ body, want string }{
		{"final class A {}; class B extends A {}", "final class"},
		{"class A {public final func f(){}}; class B extends A {public override func f(){}}", "final method"},
		{"class A {public readonly id int}", "readonly field"},
		{"class A {constructor(public readonly id int){this.id=2}}", "readonly field"},
		{"class A {public readonly id int; constructor(b bool){if b {this.id=1};this.id=2}}", "readonly field"},
		{"class A {constructor(public readonly id int){};func change(){this.id++}}", "readonly field"},
		{"class A {constructor(public readonly id int){};func change(){this.id+=1}}", "readonly field"},
		{"class A {constructor(public readonly id int){f:=func(){this.id=3};f()}}", "readonly field"},
		{"class A {id int; constructor(public id int){}}", "duplicate member"},
		{"class A {constructor(public readonly id int){}}; class B extends A { constructor(){parent(1);this.id=3}}", "readonly field"},
	} {
		err := Check(context.Background(), Options{Dir: project(t, map[string]string{"main.ghi": "namespace main\n" + tt.body + "\nfunc main(){}"})})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want %s", tt.body, err, tt.want)
		}
	}
}
