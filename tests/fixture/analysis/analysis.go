// Package analysis checks each strict source file in a concise test document.
// Whitespace masks retain document offsets; production compiler APIs are used
// unchanged for every actual file and accessibility check.
package analysis

import (
	"context"
	"ghi/internal/compiler"
	"ghi/tests/fixture"
	"path/filepath"
	"sort"
)

func Types(ctx context.Context, root, filename string, source []byte) compiler.SyntaxAnalysis {
	parts := fixture.Split(map[string]string{filepath.Base(filename): string(source)})
	if len(parts) == 1 {
		if data, ok := parts[filepath.Base(filename)]; ok && data == string(source) {
			return compiler.AnalyzeExpressionTypes(ctx, root, filename, source)
		}
	}
	result := compiler.AnalyzeSource(filename, source)
	if len(result.Diagnostics) > 0 {
		return result
	}
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		checked := compiler.AnalyzeExpressionTypes(ctx, root, filepath.Join(filepath.Dir(filename), name), []byte(parts[name]))
		if len(checked.Diagnostics) > 0 {
			return checked
		}
		result.ExpressionTypes = append(result.ExpressionTypes, checked.ExpressionTypes...)
	}
	sort.Slice(result.ExpressionTypes, func(i, j int) bool {
		a, b := result.ExpressionTypes[i], result.ExpressionTypes[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return a.End < b.End
	})
	result.Capabilities = append(result.Capabilities, "expressionTypes")
	return result
}
