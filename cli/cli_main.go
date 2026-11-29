//go:build !js

package main

// Standalone command line entry point. The default config and rule files are embedded in the binary,
// so it can run without the rest of the project.

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/padaiyal/sanitizer/common"
	"github.com/padaiyal/sanitizer/website"
	"gopkg.in/yaml.v3"
)

// Set at build time via -ldflags "-X main.version=<version>".
var version = "dev"

// Replaced in tests.
var exit = os.Exit

// Repeatable -rules flag. Each value is either `<path>` or `<extension>=<path>`.
type rulesFlag []string

func (r *rulesFlag) String() string { return strings.Join(*r, ",") }
func (r *rulesFlag) Set(value string) error {
	*r = append(*r, value)
	return nil
}

const usageHeader = `Identify and sanitize sensitive information.

Usage:
  sanitizer [flags] <file>...

Each input file is written to <name>_sanitized.<extension>, next to the input file
or in the -out-dir directory.

Flags:
`

const usageExamples = `
Examples:
  sanitizer session.har
  sanitizer -rules har=my_rules.yaml -out-dir sanitized/ a.har b.har
  sanitizer -no-default-rules -rules my_rules/har.yaml session.har
`

// A rule file to load, with the extension it applies to.
type ruleSource struct {
	extension string
	path      string // For error messages.
	content   []byte
}

// Merges a rule file into ruleSets[extension]. Rules with the same JSON path override existing ones.
func mergeRuleSet(ruleSets map[string]common.RuleSet, source ruleSource) error {
	ruleSet := common.RuleSet{}
	if err := yaml.Unmarshal(source.content, &ruleSet); err != nil {
		return fmt.Errorf("error parsing rule file %s: %w", source.path, err)
	}
	existing, isPresent := ruleSets[source.extension]
	if !isPresent {
		ruleSets[source.extension] = ruleSet
		return nil
	}
	if existing.Rules == nil {
		existing.Rules = map[string]common.RuleInfo{}
	}
	for jsonPath, ruleInfo := range ruleSet.Rules {
		existing.Rules[jsonPath] = ruleInfo
	}
	if existing.Description == "" {
		existing.Description = ruleSet.Description
	}
	if existing.Format == "" {
		existing.Format = ruleSet.Format
	}
	ruleSets[source.extension] = existing
	return nil
}

// Loads the config (the built-in one if configPath is empty), and the built-in rules (unless noDefaultRules) merged
// with the custom rule files.
func loadConfigAndRules(configPath string, ruleFiles []string, noDefaultRules bool) (common.Config, map[string]common.RuleSet, error) {
	config := common.Config{}
	ruleSets := map[string]common.RuleSet{}

	configBytes := website.Config
	if configPath != "" {
		var err error
		if configBytes, err = os.ReadFile(configPath); err != nil {
			return config, nil, fmt.Errorf("error reading config: %w", err)
		}
	}
	if err := json.Unmarshal(configBytes, &config); err != nil {
		return config, nil, fmt.Errorf("error parsing config: %w", err)
	}

	sources := []ruleSource{}
	if !noDefaultRules {
		for _, extension := range config.SupportedFileExtensions {
			path := common.GetRuleFilePath(extension)
			// Extensions without built-in rules can still have custom rules.
			if content, err := website.Rules.ReadFile(path); err == nil {
				sources = append(sources, ruleSource{extension, path, content})
			}
		}
	}
	for _, ruleFile := range ruleFiles {
		extension, path, hasExtension := strings.Cut(ruleFile, "=")
		if !hasExtension {
			path = ruleFile
			extension = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return config, nil, fmt.Errorf("error reading rule file: %w", err)
		}
		sources = append(sources, ruleSource{extension, path, content})
		if !slices.Contains(config.SupportedFileExtensions, extension) {
			config.SupportedFileExtensions = append(config.SupportedFileExtensions, extension)
		}
	}
	for _, source := range sources {
		if err := mergeRuleSet(ruleSets, source); err != nil {
			return config, nil, err
		}
	}
	return config, ruleSets, nil
}

func sanitizeFile(inputPath string, outDir string, showDiff bool, config common.Config, ruleSets map[string]common.RuleSet, stdout io.Writer) error {
	content, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	outputPath := common.GenerateSanitizedFileName(inputPath)
	if outDir != "" {
		outputPath = filepath.Join(outDir, filepath.Base(outputPath))
	}
	sanitizedContent, diffPatchText, isDiffEmpty, err := common.Sanitize(string(content), common.GetFileExtension(inputPath), inputPath, outputPath, ruleSets, config)
	if err != nil {
		return fmt.Errorf("%s: %w", inputPath, err)
	}
	if err = os.WriteFile(outputPath, []byte(sanitizedContent), 0o600); err != nil {
		return err
	}

	if isDiffEmpty {
		fmt.Fprintf(stdout, "%s -> %s (nothing to sanitize)\n", inputPath, outputPath)
		return nil
	}
	fmt.Fprintf(stdout, "%s -> %s\n", inputPath, outputPath)
	if showDiff {
		fmt.Fprintln(stdout, diffPatchText)
	}
	return nil
}

// Runs the CLI and returns the exit code.
func run(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("sanitizer", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var ruleFiles rulesFlag
	configPath := flags.String("config", "", "Path to a config file. Defaults to the built-in website/script/config.json.")
	flags.Var(&ruleFiles, "rules", "Additional rule file, as `[extension=]path`. Merged on top of the built-in rules, overriding rules with the same JSON path.\nThe extension defaults to the file name without .yaml (Eg: my_rules/har.yaml applies to .har files). Can be repeated.")
	noDefaultRules := flags.Bool("no-default-rules", false, "Don't load the built-in rules. Only rules passed with -rules are used.")
	outDir := flags.String("out-dir", "", "Directory to write sanitized files to. Defaults to each input file's directory.")
	showDiff := flags.Bool("diff", false, "Print the diff of the changes made to each file.")
	flags.BoolVar(&common.Verbose, "verbose", false, "Print debug logs to stderr. WARNING: These include the sensitive values being sanitized.")
	showVersion := flags.Bool("version", false, "Print the version and exit.")
	flags.Usage = func() {
		fmt.Fprint(stderr, usageHeader)
		flags.PrintDefaults()
		fmt.Fprint(stderr, usageExamples)
	}
	if err := flags.Parse(args); err != nil {
		// The flag package has already printed the error (if any) and the usage.
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	config, ruleSets, err := loadConfigAndRules(*configPath, ruleFiles, *noDefaultRules)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}

	exitCode := 0
	for _, inputPath := range flags.Args() {
		if err := sanitizeFile(inputPath, *outDir, *showDiff, config, ruleSets, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			exitCode = 1
		}
	}
	return exitCode
}

func main() {
	exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
