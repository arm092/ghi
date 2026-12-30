package compiler

import (
	"context"
	"strings"
	"testing"
)

func TestNamedCalls(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
class Point {
 constructor(public readonly x int,public readonly y int=0){}
 public func add(a int,b int=2,c int=3) int {return this.x+a+b+c}
}
func choose[T any](a T,b T)T{return b}
func next(v int) int {fmt.Print(v);return v}
func digits(a int,b int=2,c int=3) int {return a*100+b*10+c}
func main(){
 p:=new Point(y:next(1),x:next(2))
 fmt.Println(p.x,p.y)
 fmt.Println(digits(c:next(3),a:next(4)))
 fmt.Println(p.add(1,c:4),choose[int](b:2,a:1))
}
`})
	if got != "122 1\n34423\n9 2\n" {
		t.Fatal(got)
	}
}
func TestNamedParentCalls(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
import points.Point
class Child extends Point {
 constructor(){parent(y:3,x:4)}
 public override func val(a int,b int=0)int {return parent.val(b:b,a:a)}
}
func main(){
 c:=new Child()
 fmt.Println(c.val(b:2,a:1),Point.create(y:3,x:2).x)
}
`, "points/point.ghi": `namespace points
public class Point{
 constructor(public readonly x int,public readonly y int){}
 public func val(a int,b int=0)int {return this.x*a+this.y*b}
 public static func create(x int,y int) Point {return new Point(x,y)}
}
`})
	if got != "10 2\n" {
		t.Fatal(got)
	}
}
func TestInvalidNamedCalls(t *testing.T) {
	for args, want := range map[string]string{"z:1": "unknown named", "a:1,a:2": "duplicate argument", "1,a:2": "duplicate argument", "b:1": "missing required", "a:1,2": "positional"} {
		err := Check(context.Background(), Options{Dir: project(t, map[string]string{"main.ghi": "namespace main\nfunc f(a int,b int=2){}\nfunc main(){f(" + args + ")}"})})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", args, err, want)
		}
	}
}
