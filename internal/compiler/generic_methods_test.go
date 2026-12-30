package compiler

import (
	"context"
	"strings"
	"testing"
)

func TestGenericMethodCollection(t *testing.T) {
	files := map[string]string{"collections/box.ghi": `namespace collections
public class Box[T any] {
 constructor(public readonly items []T){}
 public func map[R any](transform func(T) R) []R {
 out:=[]R{}
 for _,item:=range this.items {out=append(out,transform(item))}
 return out
 }
 public static func same[R comparable](a R,b R) bool{return a==b}
}
`, "numbers.ghi": `namespace main
import collections.Box
class Numbers extends Box[int] {
 constructor(){parent([]int{1,2})}
}
`, "main.ghi": `namespace main
import fmt "go:fmt"
import collections.Box
func main(){
 n:=new Numbers()
 fmt.Println(n.map[string]((i int) string => {return fmt.Sprint(i+1)}))
 fmt.Println(n.map((i int) int => {return i*2}))
 fmt.Println(new Box[string]([]string{"abc"}).map[int]((s string) int=>{return len(s)}))
 fmt.Println(Box[int].same[string]("a","a"))
}
`}
	for path, s := range files {
		out, err := FormatSource(path, []byte(s))
		if err != nil {
			t.Fatalf("%s %v", path, err)
		}
		files[path] = string(out)
	}
	got := runProgram(t, files)
	if got != "[2 3]\n[2 4]\n[3]\ntrue\n" {
		t.Fatal(got)
	}
}
func TestRejectGenericMethodConstraint(t *testing.T) {
	err := Check(context.Background(), Options{Dir: project(t, map[string]string{"main.ghi": `namespace main
class Box {public func same[R comparable](a R,b R) bool {return a==b}}
func main(){new Box().same[[]int]([]int{},[]int{})}
`})})
	if err == nil || !strings.Contains(err.Error(), "comparable") {
		t.Fatal(err)
	}
}

func TestTemporaryGenericReceiver(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
class Wrapper[T any]{
 constructor(public readonly item T){}
 public func apply[R any](f func(T)R)R{return f(this.item)}
 public func self[R any](ignored R) Wrapper[T]{return this}
}
class Logged {
 constructor(public readonly id int){fmt.Print("constructed ")}
 public func apply[R any](f func(int)R)R{return f(this.id)}
}
func main(){
 double:=(x int) int=>{return x*2}
 fmt.Println(new Wrapper[int](5).apply(double))
 fmt.Println(new Wrapper[int](3).self(true).item)
 fmt.Println(new Logged(7).apply(double))
}
`})
	if got != "10\n3\nconstructed 14\n" {
		t.Fatal(got)
	}
}
