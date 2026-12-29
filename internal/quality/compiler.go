package quality

import "ghi/internal/compiler"

type CompilerRunner struct{}

func (CompilerRunner) Analyze(name string, source []byte) (Analysis, error) {
	a := compiler.AnalyzeSource(name, source)
	result := Analysis{SchemaVersion: a.SchemaVersion, Filename: a.Filename, Namespace: a.Namespace, SHA256: a.SHA256, Capabilities: a.Capabilities, Tokens: a.Tokens}
	for _, d := range a.Diagnostics {
		result.Diagnostics = append(result.Diagnostics, Finding{Kind: d.Kind, Message: d.Message})
	}
	return result, nil
}
func (CompilerRunner) Format(name string, source []byte) ([]byte, error) {
	return compiler.FormatSource(name, source)
}
