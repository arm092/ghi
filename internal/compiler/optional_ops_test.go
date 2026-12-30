package compiler

import (
	"strings"
	"testing"
)

func TestOptionalOperators(t *testing.T) {
	files := map[string]string{"user.ghi": `namespace main
class User {
 constructor(public name string, public age ?int = nil,public parentUser ?User = nil){}
 public func greet(prefix string) string {return prefix + this.name}
}
`, "main.ghi": `namespace main
import fmt "go:fmt"
func age(x ?int) int {if x!=nil{return x+1};return -1}
func fallback() string {fmt.Print("fallback ");return "none"}
func probe(v ?User) ?User {fmt.Print("read ");return v}
func key() string {fmt.Print("key ");return "k"}
func main(){
 named:=new User(age:4,name:"Ada")
 fmt.Println(named.age ?? 0)
 var u ?User=nil
 fmt.Println(u?.greet(fallback()) ?? "Guest")
 u ??= new User("Ada",0,new User("Bob"))
 fmt.Println(u?.parentUser?.name ?? fallback(),u?.age ?? 7,age(0))
 var flag ?bool=false
 flag ??= true
 var text ?string=""
 fmt.Println(flag ?? true,text ?? "absent",text=="")
 var m=map[string]?int{}
 m[key()] ??= 10
 m[key()] ??= 99
 fmt.Println(probe(u)?.name ?? fallback())
 var a ?int = nil
 var b ?int = 0
 fmt.Println(a ?? b ?? 3)
 var n ?int=1
 var other ?int=1
 left:=1
 right:=1
 fmt.Println(n==other,&left==&right)
 if u!=nil {u.age ??= 10}
 fmt.Println(m["k"] ?? 0)
}
`}
	for path, src := range files {
		first, e := FormatSource(path, []byte(src))
		if e != nil {
			t.Fatal(e)
		}
		second, e := FormatSource(path, first)
		if e != nil || string(first) != string(second) {
			t.Fatalf("%v %s", e, first)
		}
		files[path] = string(first)
	}
	got := runProgram(t, files)
	if strings.TrimSpace(got) != "4\nGuest\nBob 0 1\nfalse  true\nkey key read Ada\n0\ntrue false\n10" {
		t.Fatal(got)
	}
}
