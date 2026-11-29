//go:build !js

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/padaiyal/sanitizer/common"
)

const customRules = `description: Custom rules.
format: json
rules:
  "$[\"log\"][\"entries\"]..[\"headers\"][?(@[\"name\"] == \"X-Custom\")][\"value\"]":
    description: Remove the X-Custom header.
    action: remove
`

const customHar = `{"log":{"entries":[{"request":{"headers":[{"name":"X-Custom","value":"hunter2"}]}}]}}`

func TestMain(m *testing.M) {
	// The debug logs are noisy and include the sensitive values.
	common.Verbose = false
	os.Exit(m.Run())
}

func loadDefaults(t *testing.T) (common.Config, map[string]common.RuleSet) {
	t.Helper()
	config, ruleSets, err := loadConfigAndRules("", nil, false)
	if err != nil {
		t.Fatalf("loading config and rules: %v", err)
	}
	return config, ruleSets
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func writeFile(t *testing.T, dir string, name string, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCli(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	exitCode := run(args, &stdout, &stderr)
	return exitCode, stdout.String(), stderr.String()
}

func TestRulesFlag(t *testing.T) {
	var r rulesFlag
	_ = r.Set("a.yaml")
	_ = r.Set("har=b.yaml")
	if r.String() != "a.yaml,har=b.yaml" {
		t.Errorf("got %q", r.String())
	}
}

func TestLoadConfigAndRules(t *testing.T) {
	dir := t.TempDir()
	builtInConfig, builtInRuleSets := loadDefaults(t)
	builtInCount := len(builtInRuleSets["har"].Rules)
	customRulesPath := writeFile(t, dir, "custom.yaml", customRules)

	t.Run("custom rules are merged with the built-in rules", func(t *testing.T) {
		_, ruleSets, err := loadConfigAndRules("", []string{"har=" + customRulesPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(ruleSets["har"].Rules); got != builtInCount+1 {
			t.Errorf("got %d rules, want %d built-in + 1 custom", got, builtInCount)
		}
		if ruleSets["har"].Description != builtInRuleSets["har"].Description {
			t.Errorf("built-in description was overridden")
		}
	})
	t.Run("extension defaults to the rule file name", func(t *testing.T) {
		config, ruleSets, err := loadConfigAndRules("", []string{customRulesPath}, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, isPresent := ruleSets["custom"]; !isPresent {
			t.Errorf("rules weren't loaded for the custom extension")
		}
		if config.SupportedFileExtensions[len(config.SupportedFileExtensions)-1] != "custom" {
			t.Errorf("custom extension wasn't added to the supported extensions: %v", config.SupportedFileExtensions)
		}
	})
	t.Run("no default rules", func(t *testing.T) {
		_, ruleSets, err := loadConfigAndRules("", nil, true)
		if err != nil || len(ruleSets) != 0 {
			t.Errorf("got %d rule sets, err %v", len(ruleSets), err)
		}
	})
	t.Run("empty rule files are filled in by later ones", func(t *testing.T) {
		empty := writeFile(t, dir, "empty.yaml", "{}")
		_, ruleSets, err := loadConfigAndRules("", []string{"x=" + empty, "x=" + customRulesPath}, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := ruleSets["x"]; len(got.Rules) != 1 || got.Description != "Custom rules." || got.Format != "json" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("custom config", func(t *testing.T) {
		// An extension without built-in rules is skipped.
		configPath := writeFile(t, dir, "config.json", `{"SupportedFileExtensions": ["har", "json"], "SecretPrefix": "s"}`)
		config, ruleSets, err := loadConfigAndRules(configPath, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if config.SecretPrefix != "s" || len(ruleSets) != 1 || builtInConfig.SecretPrefix == "s" {
			t.Errorf("got config %+v, %d rule sets", config, len(ruleSets))
		}
	})

	invalidYaml := writeFile(t, dir, "invalid.yaml", "rules: [")
	invalidJson := writeFile(t, dir, "invalid.json", "{")
	errorCases := map[string]struct {
		configPath string
		ruleFiles  []string
		wantError  string
	}{
		"missing config":    {filepath.Join(dir, "missing.json"), nil, "error reading config"},
		"invalid config":    {invalidJson, nil, "error parsing config"},
		"missing rule file": {"", []string{filepath.Join(dir, "missing.yaml")}, "error reading rule file"},
		"invalid rule file": {"", []string{"har=" + invalidYaml}, "error parsing rule file"},
	}
	for name, c := range errorCases {
		t.Run(name, func(t *testing.T) {
			_, _, err := loadConfigAndRules(c.configPath, c.ruleFiles, false)
			if err == nil || !strings.Contains(err.Error(), c.wantError) {
				t.Errorf("got error %v, want %q", err, c.wantError)
			}
		})
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	har := writeFile(t, dir, "session.har", customHar)
	customRulesPath := writeFile(t, dir, "custom.yaml", customRules)

	t.Run("sanitizes with custom rules and prints the diff", func(t *testing.T) {
		outDir := filepath.Join(dir, "out")
		exitCode, stdout, stderr := runCli("-rules", "har="+customRulesPath, "-out-dir", outDir, "-diff", har)
		if exitCode != 0 {
			t.Fatalf("exit code %d, stderr: %s", exitCode, stderr)
		}
		sanitized := readFile(t, filepath.Join(outDir, "session_sanitized.har"))
		if strings.Contains(sanitized, "hunter2") || !strings.Contains(sanitized, "<REMOVED>") {
			t.Errorf("custom rule wasn't applied: %s", sanitized)
		}
		if !strings.Contains(stdout, "-> "+filepath.Join(outDir, "session_sanitized.har")) || !strings.Contains(stdout, "+++ ") {
			t.Errorf("unexpected output: %s", stdout)
		}
	})
	t.Run("writes next to the input and reports when there's nothing to sanitize", func(t *testing.T) {
		exitCode, stdout, _ := runCli(har)
		if exitCode != 0 || !strings.Contains(stdout, "(nothing to sanitize)") {
			t.Errorf("exit code %d, output: %s", exitCode, stdout)
		}
		if _, err := os.Stat(filepath.Join(dir, "session_sanitized.har")); err != nil {
			t.Error(err)
		}
	})
	t.Run("changes without -diff", func(t *testing.T) {
		exitCode, stdout, _ := runCli("-rules", "har="+customRulesPath, har)
		if exitCode != 0 || strings.Contains(stdout, "+++ ") {
			t.Errorf("exit code %d, output: %s", exitCode, stdout)
		}
	})
	t.Run("version", func(t *testing.T) {
		exitCode, stdout, _ := runCli("-version")
		if exitCode != 0 || stdout != "dev\n" {
			t.Errorf("exit code %d, output: %q", exitCode, stdout)
		}
	})
	t.Run("help", func(t *testing.T) {
		exitCode, _, stderr := runCli("-h")
		if exitCode != 0 || !strings.Contains(stderr, "Usage:") || !strings.Contains(stderr, "Examples:") {
			t.Errorf("exit code %d, output: %s", exitCode, stderr)
		}
	})

	failureCases := map[string]struct {
		args         []string
		wantExitCode int
		wantError    string
	}{
		"no files":                {nil, 2, "Usage:"},
		"unknown flag":            {[]string{"-unknown"}, 2, "flag provided but not defined"},
		"invalid config":          {[]string{"-config", filepath.Join(dir, "missing.json"), har}, 1, "error reading config"},
		"out dir is a file":       {[]string{"-out-dir", har, har}, 1, "session.har"},
		"missing input":           {[]string{filepath.Join(dir, "missing.har")}, 1, "missing.har"},
		"unsupported file":        {[]string{writeFile(t, dir, "notes.txt", "{}")}, 1, "unsupported file extension"},
		"output can't be written": {[]string{"-out-dir", dir, writeFile(t, dir, "locked.har", "{}")}, 1, "locked_sanitized.har"},
	}
	// Makes the output path of locked.har a directory. The errors are matched on the file names, as the messages differ by OS.
	if err := os.Mkdir(filepath.Join(dir, "locked_sanitized.har"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, c := range failureCases {
		t.Run(name, func(t *testing.T) {
			exitCode, _, stderr := runCli(c.args...)
			if exitCode != c.wantExitCode || !strings.Contains(stderr, c.wantError) {
				t.Errorf("exit code %d (want %d), stderr: %s (want %q)", exitCode, c.wantExitCode, stderr, c.wantError)
			}
		})
	}
}

func TestMainExitsWithRunExitCode(t *testing.T) {
	exitCode := -1
	exit = func(code int) { exitCode = code }
	originalArgs := os.Args
	defer func() {
		exit = os.Exit
		os.Args = originalArgs
	}()
	os.Args = []string{"sanitizer", "-version"}
	// Prints the version to stdout.
	main()
	if exitCode != 0 {
		t.Errorf("got exit code %d", exitCode)
	}
}
