package main

import (
	"benchmark/base"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

type Counter struct{ value int }

func (c *Counter) add(n int) int { c.value += n; return c.value }

type Base struct{ value int }

func (c *Base) add(n int) int { c.value += n; return c.value }

type Derived struct{ Base }

func (c *Derived) add(n int) int { c.value += n * 2; return c.value }

type Adder interface{ add(int) int }
type Inherited struct{ Base }
type CrossInherited struct{ base.Base }
type ConcreteInherited struct{ base.GenericBase[int] }
type GenericInherited[T ~int] struct{ base.GenericBase[T] }

func genericConcrete(b *testing.B) {
	c := &ConcreteInherited{}
	for i := 0; i < b.N; i++ {
		sink = c.Add(i)
	}
}
func genericOpen(b *testing.B) {
	c := &GenericInherited[int]{}
	for i := 0; i < b.N; i++ {
		sink = c.Add(i)
	}
}

func crossInherited(b *testing.B) {
	c := &CrossInherited{}
	for i := 0; i < b.N; i++ {
		sink = c.Add(i)
	}
}

func inherited(b *testing.B) {
	c := &Inherited{}
	for i := 0; i < b.N; i++ {
		sink = c.add(i)
	}
}

var escaped = &Counter{}

func fields(b *testing.B) {
	c := &Counter{}
	for i := 0; i < b.N; i++ {
		c.value += i
	}
	sink = c.value
}
func method(b *testing.B) {
	c := &Counter{}
	for i := 0; i < b.N; i++ {
		sink = c.add(i)
	}
}
func virtual(b *testing.B) {
	objects := []Adder{&Base{}, &Derived{}}
	for i := 0; i < b.N; i++ {
		sink = objects[i&1].add(i)
	}
}
func create(b *testing.B) {
	for i := 0; i < b.N; i++ {
		escaped = &Counter{value: i}
	}
	sink = escaped.value
}
func optional(value int) *int {
	if value&1 == 0 {
		return nil
	}
	return &value
}
func nullable(b *testing.B) {
	for i := 0; i < b.N; i++ {
		value := optional(i)
		if value != nil {
			sink = *value
		}
	}
}
func maybeFail(value int) (int, error) {
	if value < 0 {
		return 0, errors.New("failure")
	}
	return value, nil
}

var operation = maybeFail

func success(b *testing.B) {
	for i := 0; i < b.N; i++ {
		value, err := operation(i)
		if err != nil {
			sink = 7
		} else {
			sink = value
		}
	}
}
func failure(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if value, err := operation(-1); err != nil {
			sink = 7
		} else {
			sink = value
		}
	}
}

type Handler struct{}

func deepFailure(depth int) (int, error) {
	if depth == 0 {
		return operation(-1)
	}
	return deepFailure(depth - 1)
}
func failureDeep(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if value, err := deepFailure(96); err != nil {
			sink = 7
		} else {
			sink = value
		}
	}
}

func failureVeryDeep(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if value, err := deepFailure(300); err != nil {
			sink = 7
		} else {
			sink = value
		}
	}
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }
func httpHandler(b *testing.B) {
	handler := &Handler{}
	request := httptest.NewRequest("GET", "/", nil)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		response := httptest.NewRecorder()
		handler.serve(response, request)
		sink = response.Code
	}
}

var dynamicOperation = maybeFail

func indirectFailure(f func(int) (int, error)) int {
	value, err := f(-1)
	if err != nil {
		return 7
	}
	return value
}
func dynamicFailure(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = indirectFailure(dynamicOperation)
	}
}

// Native full-trace baseline includes PC capture and frame resolution.
func traceDepth(depth int) []uintptr {
	if depth > 0 {
		return traceDepth(depth - 1)
	}
	pcs := make([]uintptr, 512)
	return pcs[:runtime.Callers(1, pcs)]
}
func traceFailure(b *testing.B, depth int) {
	for i := 0; i < b.N; i++ {
		frames := runtime.CallersFrames(traceDepth(depth))
		count := 0
		for {
			_, more := frames.Next()
			count++
			if !more {
				break
			}
		}
		sink = count
	}
}
func traceShort(b *testing.B)    { traceFailure(b, 0) }
func traceDeep(b *testing.B)     { traceFailure(b, 96) }
func traceVeryDeep(b *testing.B) { traceFailure(b, 300) }

type Missing struct {
	message string
	code    int
}

func (e *Missing) Error() string { return e.message }

type Reader interface{ read(int) (int, error) }
type ChildReader struct{}

func (r *ChildReader) read(n int) (int, error) {
	if n < 0 {
		return 0, &Missing{"child", 409}
	}
	return n + 1, nil
}

var reader Reader = &ChildReader{}

func readValue(r Reader, n int) int {
	value, err := r.read(n)
	if err != nil {
		return err.(*Missing).code
	}
	return value
}
func methodFailure(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = readValue(reader, -1)
	}
}
func methodSuccess(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink = readValue(reader, 2)
	}
}
