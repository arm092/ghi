package quality

import "ghi/internal/compiler"

type Token = compiler.SyntaxToken

type Finding struct {
	Rule     string `json:"rule,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Start    int    `json:"start,omitempty"`
	End      int    `json:"end,omitempty"`
	Severity string `json:"severity,omitempty"`
	File     string `json:"file,omitempty"`
}

type Analysis struct {
	SchemaVersion int       `json:"schemaVersion"`
	Filename      string    `json:"filename"`
	Namespace     string    `json:"namespace"`
	SHA256        string    `json:"sha256"`
	Capabilities  []string  `json:"capabilities"`
	Tokens        []Token   `json:"tokens"`
	Diagnostics   []Finding `json:"diagnostics"`
}

type Runner interface {
	Analyze(name string, source []byte) (Analysis, error)
	Format(name string, source []byte) ([]byte, error)
}
