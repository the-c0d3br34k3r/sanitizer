package main

// Types and helpers shared by the WASM (wasm_main.go) and CLI (cli_main.go) entry points.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Set at build time via -ldflags "-X main.version=<version>".
var version = "dev"

// Controls whether logDebug output is printed. Enabled by default for WASM (browser console),
// and only with -verbose for the CLI, as the debug output includes the sensitive values.
var verbose = true

type RuleDetectionTaskInput struct {
	Content      interface{} // Parsed JSON content. It's only read, so it's shared between the tasks.
	RuleJsonPath string
	RuleInfo     RuleInfo
	Config       *Config
}

type Config struct {
	MaximumInputFileSizeThroughWebsiteInMB int      `json:"MaximumInputFileSizeThroughWebsiteInMB"`
	MaximumInputFilesThroughWebsite        int      `json:"MaximumInputFilesThroughWebsite"`
	RemovedSecretReplacement               string   `json:"RemovedSecretReplacement"`
	SecretPrefix                           string   `json:"SecretPrefix"`
	SupportedFileExtensions                []string `json:"SupportedFileExtensions"`
	SupportedActions                       []string `json:"SupportedActions"`
}

type RuleInfo struct {
	Description string `yaml:"description"`
	Action      string `yaml:"action"`
}

type RuleSet struct {
	Description string              `yaml:"description"`
	Format      string              `yaml:"format"`
	Rules       map[string]RuleInfo `yaml:"rules"`
}

func logDebug(args ...any) {
	if verbose {
		fmt.Fprintln(os.Stderr, args...)
	}
}

// Generic method to run tasks in parallel.
func runTasks[I any, O any](task func(I, *chan O, *sync.WaitGroup), taskInputs *[]I) *[]O {
	tasksCount := len(*taskInputs)
	waitGroup := sync.WaitGroup{}
	taskOutputs := make([]O, 0, tasksCount)
	channel := make(chan O, tasksCount)
	for _, taskInput := range *taskInputs {
		// We add 1 to the wait group. Each worker will decrease it by 1 once it's done.
		waitGroup.Add(1)

		// Spawn a goroutine
		go task(taskInput, &channel, &waitGroup)
	}
	// Now we wait for all tasks to finish.
	waitGroup.Wait()

	// Close the channel or the following loop will get stuck.
	close(channel)

	for taskOutput := range channel {
		taskOutputs = append(taskOutputs, taskOutput)
	}
	return &taskOutputs
}

func logError(err error) {
	fmt.Fprintln(os.Stderr, "error:", err.Error())
}

func getRuleFilePath(fileExtension string) string {
	return "rules/" + fileExtension + ".yaml"
}

func toPrettyJson(b []byte) ([]byte, error) {
	var out bytes.Buffer
	err := json.Indent(&out, b, "", "  ")
	return out.Bytes(), err
}

// Returns the path of the sanitized file, Eg: dir/a.har => dir/a_sanitized.har.
func generateSanitizedFileName(filePath string) string {
	fileExtension := filepath.Ext(filePath)
	return strings.TrimSuffix(filePath, fileExtension) + "_sanitized" + fileExtension
}

// Returns the extension of a file without the leading dot, or "" if it has none.
func getFileExtension(filePath string) string {
	return strings.TrimPrefix(filepath.Ext(filePath), ".")
}
