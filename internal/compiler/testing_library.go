package compiler

import (
	_ "embed"
	"fmt"
	"go/parser"
	"path/filepath"
	"strconv"
)

const testNamespace = "ghi.test"

//go:embed testing.go.txt
var testingSource string

// Only materialize the test library when a suite requests it.
func (p *program) addTesting() error {
	if p.Namespaces[testNamespace] != nil {
		return fmt.Errorf("namespace %s is reserved", testNamespace)
	}
	needed := false
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			for _, imp := range file.Unit.TypeImports {
				if imp.Namespace == "ghi" && imp.Name == "test" || imp.Namespace == testNamespace {
					if !file.Test {
						return fmt.Errorf("%s:%d: ghi.test is available only under tests/", file.Path, imp.Line)
					}
					needed = true
				}
			}
		}
	}
	if !needed {
		return nil
	}
	path := filepath.Join(p.Root, ".ghi-testing.go")
	tree, err := parser.ParseFile(p.Fset, path, testingSource, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, spec := range tree.Imports {
		name, _ := strconv.Unquote(spec.Path.Value)
		spec.Path.Value = strconv.Quote("go:" + name)
	}
	u := unit{Native: true}
	recordNamespaceDeclarations(p.Fset, tree, &u, nil)
	ns := &namespace{Name: testNamespace, GoName: "test", Dir: filepath.Dir(path), Files: []*sourceFile{{Path: path, Tree: tree, Unit: &u}}}
	p.TestNamespaces[testNamespace] = true
	p.Namespaces[testNamespace] = ns
	p.Ordered = append(p.Ordered, ns)
	return nil
}
