package quality

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type report struct {
	Diagnostics []Finding `json:"diagnostics"`
	Fixed       int       `json:"fixed"`
	WouldFix    int       `json:"wouldFix"`
	Remaining   int       `json:"remaining"`
	Diffs       []string  `json:"diffs,omitempty"`
}

type fileState struct {
	path      string
	original  []byte
	formatted []byte
	mode      fs.FileMode
	before    []Finding
}

func Run(args []string, stdout, stderr io.Writer) int {
	return RunWithRunner(args, stdout, stderr, CompilerRunner{})
}

func RunWithRunner(args []string, stdout, stderr io.Writer, runner Runner) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: ghi <lint|fix|quality> [options] [path]")
		return 2
	}
	command := args[0]
	if command != "lint" && command != "fix" && command != "format" && command != "quality" {
		fmt.Fprintf(stderr, "unknown command %q\n", command)
		return 2
	}
	flags := flag.NewFlagSet("ghi "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "print machine-readable JSON")
	dryRun := flags.Bool("dry-run", false, "preview safe fixes without writing")
	diff := flags.Bool("diff", false, "show source diff")
	check := flags.Bool("check", false, "check formatting without writing")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		fmt.Fprintln(stderr, "expected one path")
		return 2
	}
	if *check && command != "format" || *dryRun && command != "fix" && command != "quality" || *diff && command != "fix" && command != "quality" {
		fmt.Fprintln(stderr, "unsupported flag for this command")
		return 2
	}
	if command == "lint" && (*check || *dryRun || *diff) {
		fmt.Fprintln(stderr, "lint accepts only --json")
		return 2
	}
	target := "."
	if flags.NArg() == 1 {
		target = flags.Arg(0)
	}
	resolved, err := filepath.Abs(target)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	stat, err := os.Stat(resolved)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	linkInfo, err := os.Lstat(resolved)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(stderr, "symlink target is not supported")
		return 2
	}
	root := resolved
	if !stat.IsDir() {
		root = filepath.Dir(resolved)
	}
	config, err := loadConfig(root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	files, err := discover(root, resolved, stat.IsDir(), config)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	states := make([]fileState, 0, len(files))
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if generatedSource(file, content) {
			continue
		}
		info, err := os.Stat(file)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		states = append(states, fileState{path: file, original: content, mode: info.Mode()})
	}
	// A separate file can refer to a private parameter by name. With only
	// a single-file token view we cannot prove such a rename safe.
	parameterFixSafe := len(states) == 1
	if parameterFixSafe {
		siblings, e := os.ReadDir(filepath.Dir(states[0].path))
		if e != nil {
			parameterFixSafe = false
		}
		for _, s := range siblings {
			if strings.HasSuffix(s.Name(), ".ghi") && s.Name() != filepath.Base(states[0].path) {
				parameterFixSafe = false
				break
			}
		}
	}
	result := report{Diagnostics: []Finding{}}
	needAnalysis := command == "lint" || command == "fix" || command == "quality"
	if needAnalysis {
		for i := range states {
			findings, err := analyzeFile(runner, states[i].path, states[i].original, config)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			states[i].before = findings
		}
	}
	if command == "lint" {
		for _, state := range states {
			result.Diagnostics = append(result.Diagnostics, state.before...)
		}
		result.Remaining = len(result.Diagnostics)
		writeReport(stdout, result, *jsonOutput)
		if hasErrors(result.Diagnostics) {
			return 1
		}
		return 0
	}
	// Stage and validate all safe edits and canonical formatting before writes.
	for i := range states {
		candidate := states[i].original
		if command == "fix" || command == "quality" {
			analysis, err := runner.Analyze(states[i].path, candidate)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			if parameterFixSafe && config.Rules["unused_parameter"].Severity != "off" {
				candidate, err = safeParameterFix(candidate, analysis.Tokens)
			}
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			if _, err := analyzeFile(runner, states[i].path, candidate, config); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
		formatted, err := runner.Format(states[i].path, candidate)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		states[i].formatted = formatted
		if !bytes.Equal(formatted, states[i].original) {
			result.WouldFix++
			if *diff || *dryRun {
				result.Diffs = append(result.Diffs, wholeFileDiff(states[i].path, states[i].original, formatted))
			}
		}
	}
	if command == "format" && *check {
		for _, state := range states {
			if !bytes.Equal(state.original, state.formatted) {
				fmt.Fprintln(stdout, state.path)
			}
		}
		if result.WouldFix > 0 {
			return 1
		}
		return 0
	}
	if *dryRun {
		if command == "quality" || command == "fix" {
			for _, state := range states {
				findings, err := analyzeFile(runner, state.path, state.formatted, config)
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
				result.Diagnostics = append(result.Diagnostics, findings...)
			}
		} else {
			for _, state := range states {
				result.Diagnostics = append(result.Diagnostics, state.before...)
			}
		}
		result.Remaining = len(result.Diagnostics)
		writeReport(stdout, result, *jsonOutput)
		if hasErrors(result.Diagnostics) {
			return 1
		}
		return 0
	}
	for _, state := range states {
		if bytes.Equal(state.original, state.formatted) {
			continue
		}
		if err := atomicReplace(state.path, state.original, state.formatted, state.mode); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if command == "quality" || command == "fix" {
			if _, err := analyzeFile(runner, state.path, state.formatted, config); err != nil {
				if rollbackErr := atomicReplace(state.path, state.formatted, state.original, state.mode); rollbackErr != nil {
					fmt.Fprintln(stderr, "rollback failed:", rollbackErr)
				}
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
		result.Fixed++
	}
	if command == "quality" || command == "fix" {
		for _, state := range states {
			content, err := os.ReadFile(state.path)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			findings, err := analyzeFile(runner, state.path, content, config)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			result.Diagnostics = append(result.Diagnostics, findings...)
		}
	}
	result.Remaining = len(result.Diagnostics)
	writeReport(stdout, result, *jsonOutput)
	if command == "quality" && hasErrors(result.Diagnostics) {
		return 1
	}
	return 0
}

func discover(root, target string, directory bool, config Config) ([]string, error) {
	if !directory {
		if filepath.Ext(target) != ".ghi" {
			return nil, fmt.Errorf("target is not a .ghi source file")
		}
		return []string{target}, nil
	}
	var files []string
	err := filepath.WalkDir(target, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel != "." && (config.excluded(rel) || strings.HasPrefix(entry.Name(), ".") || entry.IsDir() && (entry.Name() == "vendor" || entry.Name() == "node_modules" || entry.Name() == "bin")) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 && filepath.Ext(path) == ".ghi" {
			return fmt.Errorf("symlink source is not supported: %s", path)
		}
		if !entry.IsDir() && filepath.Ext(path) == ".ghi" {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func analyzeFile(runner Runner, path string, source []byte, config Config) ([]Finding, error) {
	analysis, err := runner.Analyze(path, source)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if analysis.SchemaVersion != 1 {
		return nil, fmt.Errorf("%s: unsupported analyzer schema %d", path, analysis.SchemaVersion)
	}
	if analysis.Filename != path {
		return nil, fmt.Errorf("%s: analyzer filename mismatch", path)
	}
	if analysis.SHA256 == "" {
		return nil, fmt.Errorf("%s: analyzer digest missing", path)
	}
	sum := sha256.Sum256(source)
	if !strings.EqualFold(analysis.SHA256, hex.EncodeToString(sum[:])) {
		return nil, fmt.Errorf("%s: analyzer digest mismatch", path)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Kind == "syntax" {
			return nil, fmt.Errorf("%s", diagnostic.Message)
		}
	}
	if !hasCapability(analysis.Capabilities, "syntax") || !hasCapability(analysis.Capabilities, "tokens") || !hasCapability(analysis.Capabilities, "delimiterPairs") {
		return nil, fmt.Errorf("%s: analyzer lacks required syntax capabilities", path)
	}
	findings := append([]Finding(nil), analysis.Diagnostics...)
	findings = append(findings, lintTokens(analysis.Tokens, config.Rules["naming"].Style)...)
	findings = append(findings, conventionFindings(path, analysis.Tokens)...)
	result := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		rule, ok := config.Rules[finding.Rule]
		if !ok || rule.Severity == "off" {
			continue
		}
		finding.Severity = rule.Severity
		finding.File = path
		result = append(result, finding)
	}
	return result, nil
}

func hasCapability(capabilities []string, wanted string) bool {
	for _, capability := range capabilities {
		if capability == wanted {
			return true
		}
	}
	return false
}

func hasErrors(findings []Finding) bool {
	for _, finding := range findings {
		if finding.Severity == "error" {
			return true
		}
	}
	return false
}

func writeReport(out io.Writer, result report, asJSON bool) {
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(result)
		return
	}
	for _, finding := range result.Diagnostics {
		fmt.Fprintf(out, "%s:%d:%d: %s [%s] %s\n", finding.File, finding.Line, finding.Column, finding.Severity, finding.Rule, finding.Message)
	}
	for _, diff := range result.Diffs {
		fmt.Fprint(out, diff)
	}
	fmt.Fprintf(out, "fixed: %d, would fix: %d, remaining: %d\n", result.Fixed, result.WouldFix, result.Remaining)
}

func wholeFileDiff(name string, before, after []byte) string {
	oldLines := strings.Split(strings.TrimSuffix(string(before), "\n"), "\n")
	newLines := strings.Split(strings.TrimSuffix(string(after), "\n"), "\n")
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n@@ -1,%d +1,%d @@\n", name, name, len(oldLines), len(newLines))
	for _, line := range oldLines {
		fmt.Fprintln(&out, "-"+line)
	}
	for _, line := range newLines {
		fmt.Fprintln(&out, "+"+line)
	}
	return out.String()
}

func atomicReplace(name string, original, replacement []byte, mode fs.FileMode) error {
	linkInfo, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s became a symlink; refusing to overwrite", name)
	}
	current, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, original) {
		return fmt.Errorf("%s changed during analysis; refusing to overwrite", name)
	}
	temp, err := os.CreateTemp(filepath.Dir(name), ".ghi-quality-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(mode.Perm()); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(replacement); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, name); err != nil {
		return err
	}
	return nil
}
