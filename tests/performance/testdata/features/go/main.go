package main

import (
	"flag"
	"fmt"
	"testing"
)

var result []int

type User struct {
	id   int
	code *int
}

func (u *User) key() int {
	if u.code != nil {
		return *u.code
	}
	return u.id
}

type Batch[T any] struct{ items []T }

func transform[T, R any](b *Batch[T], f func(T) R) []R {
	out := make([]R, 0, len(b.items))
	for _, v := range b.items {
		out = append(out, f(v))
	}
	return out
}

func main() {
	testing.Init()
	flag.Parse()
	report := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			u := &User{code: nil, id: i}
			if u.code == nil {
				zero := 0
				u.code = &zero
			}
			result = transform(&Batch[*User]{[]*User{u, nil, {id: 7}, u}}, func(x *User) int {
				if x == nil {
					return -1
				}
				return x.key()
			})
		}
	})
	if len(result) != 4 || result[0] != 0 || result[1] != -1 || result[2] != 7 || result[3] != 0 {
		panic("bad result")
	}
	fmt.Println(report.String(), report.MemString())
}
