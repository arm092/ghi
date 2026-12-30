package compiler

import "testing"

func TestExceptionResultPaths(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
var change = divide
func divide(n int) int {
 if n == 0 { throw new Exception("zero", 42) }
 return 100 / n
}
func relay(n int, depth int) int {
 if depth == 0 {return divide(n)}
 return relay(n, depth-1)
}
func pure(n int) int { return n+1 }
func guarded(n int) int {
 try {return relay(n,3)} catch err Exception {
  fmt.Println(err.message,err.typeName)
  return err.code
 }
 return -1
}
func main() {
 fmt.Println(guarded(2),guarded(0))
 value:=0
 try {value=pure(3)} catch err Exception {value=-1}
 fmt.Println(value)
 try {value=change(0)} catch err Exception {value=err.code}
 fmt.Println(value)
 change=pure
 try {value=change(0)} catch err Exception {value=err.code}
 fmt.Println(value)
 try {value=relay(0,3)} catch err Exception {
  fmt.Println(err.stackTrace[0].functionName)
 }
 try {
  try {value=divide(0)} catch err Exception {throw err}
 } catch err Exception {fmt.Println(err.stackTrace[0].functionName)}
 try {value=divide(0)} catch err Exception {value=err.code} finally {value++}
 fmt.Println(value)
}
`})
	if got != "zero ghi.runtime.Exception\n50 42\n4\n42\n1\nmain.divide\nmain.divide\n43\n" {
		t.Fatal(got)
	}
}

func TestExceptionMethodsAndCustomTypes(t *testing.T) {
	got := runProgram(t, map[string]string{"main.ghi": `namespace main
import fmt "go:fmt"
class Missing extends Exception {
 constructor(message string,code int=404){parent(message,code)}
}
class Reader {
 public func read(n int) int {if n<0 {throw new Missing("missing")}; return n}
}
class Child extends Reader {
 public override func read(n int) int {if n<0 {throw new Missing("child",409)};return n+1}
}
class NoisyReader extends Reader {
 public override func read(n int) int {fmt.Print("fallback ");throw new Missing("noisy",410)}
}
class Nested extends Exception {
 constructor(){parent("nested");throw new Missing("constructor",411)}
}
func construct() int {throw new Nested()}
func execute(reader Reader,n int) int {
 try {return reader.read(n)} catch e Exception {return e.code}
 return 0
}
func main(){
 reader:=new Reader()
 fmt.Println(execute(reader,-1),execute(reader,2))
 reader=new Child()
 fmt.Println(execute(reader,-1),execute(reader,2))
 fmt.Println(execute(new NoisyReader(),-1))
 result:=0
 try {result=construct()} catch e Exception {result=e.code}
 fmt.Println(result)
 try {reader.read(-1)} catch e Missing {fmt.Println(e.message,len(e.stackTrace)>0)}
}
`})
	if got != "404 2\n409 3\nfallback 410\n411\nchild true\n" {
		t.Fatal(got)
	}
}
