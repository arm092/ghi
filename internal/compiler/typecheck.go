package compiler

import (
	"context"
	"encoding/json"
	"fmt"
	"ghi/internal/proctree"
	"go/ast"
	"go/importer"
	"go/types"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"ghi/internal/toolchain"
)

type exportLoader struct {
	ctx     context.Context
	goPath  string
	dir     string
	exports map[string]string
}

func functionSignature(typ types.Type) (*types.Signature, bool) {
	if typ == nil {
		return nil, false
	}
	signature, ok := typ.Underlying().(*types.Signature)
	return signature, ok
}

func (loader *exportLoader) open(path string) (io.ReadCloser, error) {
	if file := loader.exports[path]; file != "" {
		return os.Open(file)
	}
	if err := loader.load(path); err != nil {
		return nil, err
	}
	file := loader.exports[path]
	if file == "" {
		return nil, fmt.Errorf("Go package %s has no export data", path)
	}
	return os.Open(file)
}

func (loader *exportLoader) load(paths ...string) error {
	args := append([]string{"list", "-mod=readonly", "-deps", "-export", "-json"}, paths...)
	command := exec.Command(loader.goPath, args...)
	command.Dir = loader.dir
	command.Env = toolchain.Env()
	output, err := proctree.Output(loader.ctx, command)
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("load Go package %s: %s", strings.Join(paths, ", "), exit.Stderr)
		}
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(output)))
	for {
		var pkg struct{ ImportPath, Export string }
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if pkg.Export != "" {
			loader.exports[pkg.ImportPath] = pkg.Export
		}
	}
	return nil
}

// Resolve external exports together so go list visits the dependency graph
// once. This cache belongs to one compilation; Go still validates its cache.
func (loader *exportLoader) prefetch(p *program) error {
	seen := map[string]bool{}
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			for _, spec := range file.Tree.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err == nil && path != "unsafe" && path != generatedModule && !strings.HasPrefix(path, generatedModule+"/") {
					seen[path] = true
				}
			}
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) > 0 {
		// Failed batches fall back to per-import loading, preserving diagnostics
		// at the original import site. Cancellation is checked by the caller.
		return loader.load(paths...)
	}
	return nil
}

type packageChecker struct {
	program  *program
	external types.Importer
	packages map[string]*types.Package
	info     *types.Info
	first    error
}

func (checker *packageChecker) Import(path string) (*types.Package, error) {
	if pkg := checker.packages[path]; pkg != nil {
		return pkg, nil
	}
	for _, ns := range checker.program.Ordered {
		if namespacePath(ns) == path {
			return checker.check(ns), nil
		}
	}
	return checker.external.Import(path)
}
func namespacePath(ns *namespace) string {
	if ns.Name == "main" {
		return generatedModule
	}
	return generatedModule + "/" + strings.ReplaceAll(ns.Name, ".", "/")
}
func (checker *packageChecker) check(ns *namespace) *types.Package {
	path := namespacePath(ns)
	if pkg := checker.packages[path]; pkg != nil {
		return pkg
	}
	files := []*ast.File{}
	for _, file := range ns.Files {
		files = append(files, file.Tree)
	}
	reused := checker.program.reusedNamespace(ns)
	config := types.Config{Importer: checker, GoVersion: "go1.26", IgnoreFuncBodies: reused, DisableUnusedImportCheck: reused, Error: func(err error) {
		if checker.first == nil {
			checker.first = err
		}
	}}
	pkg, _ := config.Check(path, checker.program.Fset, files, checker.info)
	checker.packages[path] = pkg
	return pkg
}

func (p *program) lower(ctx context.Context, goPath, workspace string) error {
	if err := p.prepareClasses(); err != nil {
		return err
	}
	if err := p.validateConstruction(); err != nil {
		return err
	}
	if p.Coverage != nil {
		if err := p.instrumentCoverage(); err != nil {
			return err
		}
	}
	if err := p.lowerControl(); err != nil {
		return err
	}
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			for _, c := range file.Unit.Classes {
				if err := p.prepareConstructor(c); err != nil {
					return err
				}
			}
		}
	}
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			for _, c := range file.Unit.Classes {
				if err := p.emitClass(c); err != nil {
					return err
				}
			}
		}
	}
	if err := p.emitNamespaceExports(); err != nil {
		return err
	}
	p.reuseSemanticNamespaces()
	loader := &exportLoader{ctx: ctx, goPath: goPath, dir: workspace, exports: p.Exports}
	if loader.exports == nil {
		loader.exports = map[string]string{}
		_ = loader.prefetch(p)
	}
	external := importer.ForCompiler(p.Fset, "gc", loader.open)
	if _, err := p.lowerCoalesceAssignments(); err != nil {
		return err
	}
	if _, err := p.rewrite(nil); err != nil {
		return err
	}
	limit := 1
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			ast.Inspect(file.Tree, func(node ast.Node) bool {
				if node != nil {
					limit++
				}
				return true
			})
		}
	}
	for iteration := 0; iteration < limit; iteration++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		info := &types.Info{Scopes: map[ast.Node]*types.Scope{}, Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}}
		checker := &packageChecker{program: p, external: external, packages: map[string]*types.Package{}, info: info}
		for _, ns := range p.Ordered {
			checker.check(ns)
		}
		if p.AnalysisNarrow != nil {
			p.AnalysisPackages = checker.packages
			p.AnalysisInfo = info
		}
		if p.emitInferredNamespaceRefs(info) {
			continue
		}
		if p.lowerZeroResults(info) {
			continue
		}
		if p.lowerClassMaps(info) {
			continue
		}
		if p.narrowNullable(info) {
			continue
		}
		if p.boxNullable(info) {
			continue
		}
		changed, err := p.rewrite(info)
		if err != nil {
			return err
		}
		// Match result inference must see the final types of map/channel
		// reads and native error bridges, rather than their raw Go types.
		if p.lowerMatchResults(info) {
			continue
		}
		if !changed {
			if err := p.validateExhaustiveMatches(info); err != nil {
				return err
			}
		}
		if !changed {
			if err := p.unresolvedMatch(); err != nil {
				return err
			}
			if err := p.validateConstraintVisibility(info); err != nil {
				return err
			}
			if err := p.validateInterfaceVisibility(info); err != nil {
				return err
			}
			if checker.first != nil {
				return checker.first
			}
			if err := p.validateEnumValues(info); err != nil {
				return err
			}
			if err := p.validateNonNull(info); err != nil {
				return err
			}
			if err := p.validateSourceFiles(); err != nil {
				return err
			}
			if p.AnalyzeTypes {
				p.AnalysisInfo = info
			}
			if !p.Debug {
				p.optimizeExceptions(info)
				p.specializeInheritedReceivers(info)
				p.specializeTemporaryReceivers(info)
				p.specializeLeafReceivers(info)
			}
			return nil
		}
	}
	return fmt.Errorf("compiler lowering did not converge")
}
