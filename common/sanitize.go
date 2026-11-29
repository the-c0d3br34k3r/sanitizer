package common

//goland:noinspection GoUnsortedImport
import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/PaesslerAG/gval"
	"github.com/PaesslerAG/jsonpath"
	"github.com/hexops/gotextdiff" // Library is deprecated, it needs to be replaced.
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
	"github.com/tidwall/sjson"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// The language rules are written in: JSONPath, with all the gval operators (Eg: =~ for regular expressions, and ||)
// usable in filters, so that rules can match names case-insensitively.
var ruleLanguage = gval.NewLanguage(gval.Full(), jsonpath.Language())

// Returns the values matched by the JSON path, keyed by their full paths. Same as jsonpath.GetWithPaths, in ruleLanguage.
func getWithPaths(path string, value interface{}) (interface{}, error) {
	ctx := context.WithValue(context.Background(), jsonpath.CollectFullPathsContextKey{}, true)
	eval, err := ruleLanguage.NewEvaluableWithContext(ctx, path)
	if err != nil {
		return nil, err
	}
	return eval(ctx, value)
}

func convertJsonPathToKey(jsonPath string) string {
	jsonKey := strings.ReplaceAll(jsonPath, "\"][\"", ".")
	jsonKey = strings.ReplaceAll(jsonKey, "$", "")
	jsonKey = strings.ReplaceAll(jsonKey, "[", "")
	jsonKey = strings.ReplaceAll(jsonKey, "]", "")
	jsonKey = strings.ReplaceAll(jsonKey, "\"", "")
	return jsonKey
}

func getDiff(originalContent string, originalFileName string, modifiedContent string, modifiedFileName string) (string, bool) {
	edits := myers.ComputeEdits(span.URIFromPath(originalFileName), originalContent, modifiedContent)
	diff := fmt.Sprint(gotextdiff.ToUnified(originalFileName, modifiedFileName, originalContent, edits))
	isEmptyDiff := len(diff) == 0
	if isEmptyDiff {
		diff = "--- " + originalFileName + "\n+++ " + modifiedFileName + "\n"
	}
	return diff, isEmptyDiff
}

// Returns the patterns matching values that have already been sanitized, so that they aren't sanitized again.
// The patterns match the whole value, so a value that only contains a replacement is still sanitized.
func getSanitizedValuePatterns(config *Config) []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile("^" + regexp.QuoteMeta(config.SecretPrefix) + `_\w+$`),
		regexp.MustCompile("^" + regexp.QuoteMeta(config.RemovedSecretReplacement) + "$"),
	}
}

// Returns the replacement for a secret. It's deterministic (a hash of the secret), so identical secrets get the same
// replacement across rules, files and runs. Values that have already been sanitized are returned as is.
func getSecretReplacement(secret string, sanitizedValuePatterns []*regexp.Regexp, prefix string) string {
	for _, sanitizedValuePattern := range sanitizedValuePatterns {
		if sanitizedValuePattern.MatchString(secret) {
			return secret
		}
	}
	hash := sha256.Sum256([]byte(secret))
	return prefix + "_" + hex.EncodeToString(hash[:])
}

// Finds the values matched by a rule and returns a map of their JSON paths to their replacement values.
func runRuleDetectionTask(ruleDetectionTaskInput ruleDetectionTaskInput, channel *chan map[string]string, waitGroup *sync.WaitGroup) {
	replacementMap := map[string]string{}
	defer func() {
		*channel <- replacementMap
		waitGroup.Done()
	}()

	ruleJsonPath := ruleDetectionTaskInput.RuleJsonPath
	ruleInfo := ruleDetectionTaskInput.RuleInfo
	config := ruleDetectionTaskInput.Config
	LogDebug("ruleJsonPath = ", ruleJsonPath, ", Description = ", ruleInfo.Description, ", Action = ", ruleInfo.Action)

	if !slices.Contains(config.SupportedActions, ruleInfo.Action) {
		LogError(fmt.Errorf("unsupported action (%s) in rule %s", ruleInfo.Action, ruleJsonPath))
		return
	}
	values, err := getWithPaths(ruleJsonPath, ruleDetectionTaskInput.Content)
	if err != nil {
		LogError(fmt.Errorf("error running rule %s: %w", ruleJsonPath, err))
		return
	}

	sanitizedValuePatterns := getSanitizedValuePatterns(config)
	// getWithPaths always returns a map when there's no error.
	for jsonPath, value := range values.(map[string]interface{}) {
		valueStr, isString := value.(string)
		if !isString {
			LogError(fmt.Errorf("rule %s matched a non string value at %s, skipping it", ruleJsonPath, jsonPath))
			continue
		}
		var replacementValue string
		switch ruleInfo.Action {
		case "contextual_replacement":
			replacementValue = getSecretReplacement(valueStr, sanitizedValuePatterns, config.SecretPrefix)
		case "remove":
			replacementValue = config.RemovedSecretReplacement
		default:
			LogError(fmt.Errorf("action (%s) in rule %s isn't implemented", ruleInfo.Action, ruleJsonPath))
			return
		}
		if replacementValue == valueStr {
			LogDebug("\tSkipping as it has already been sanitized. jsonPath=", jsonPath)
			continue
		}
		replacementMap[jsonPath] = replacementValue
	}
}

// Sanitizes JSON content using the rule set for the file extension. Returns the sanitized (pretty printed) content,
// the diff of the changes, and whether the diff is empty.
func Sanitize(content string, fileExtension string, inputFileName string, outputFileName string, ruleSets map[string]RuleSet, config Config) (string, string, bool, error) {
	if !slices.Contains(config.SupportedFileExtensions, fileExtension) {
		return "", "", true, fmt.Errorf("unsupported file extension (%s), supported file extensions are %s", fileExtension, strings.Join(config.SupportedFileExtensions, ","))
	}
	ruleSet, isPresent := ruleSets[fileExtension]
	if !isPresent {
		return "", "", true, fmt.Errorf("rule set not found for file extension: %s", fileExtension)
	}
	prettyContent, err := ToPrettyJson([]byte(content))
	if err != nil {
		return "", "", true, fmt.Errorf("error parsing %s: %w", inputFileName, err)
	}
	content = string(prettyContent)
	var parsedContent interface{}
	// Can't fail, as the content was just validated by ToPrettyJson.
	_ = json.Unmarshal(prettyContent, &parsedContent)

	LogDebug("Format = ", ruleSet.Format, ", Description = ", ruleSet.Description, ", RulesCount = ", len(ruleSet.Rules))
	ruleDetectionTaskInputs := make([]ruleDetectionTaskInput, 0, len(ruleSet.Rules))
	for ruleJsonPath, ruleInfo := range ruleSet.Rules {
		ruleDetectionTaskInputs = append(ruleDetectionTaskInputs, ruleDetectionTaskInput{
			Content:      parsedContent,
			RuleJsonPath: ruleJsonPath,
			RuleInfo:     ruleInfo,
			Config:       &config,
		})
	}
	ruleDetectionTaskOutputs := runTasks(runRuleDetectionTask, &ruleDetectionTaskInputs)

	// When multiple rules match the same value, remove wins, so the result doesn't depend on the order the rules
	// finish in. Other replacements of the same value are identical, as they're a hash of the value.
	replacements := map[string]string{}
	for _, replacementMap := range *ruleDetectionTaskOutputs {
		for jsonPath, replacementValue := range replacementMap {
			if replacements[jsonPath] != config.RemovedSecretReplacement {
				replacements[jsonPath] = replacementValue
			}
		}
	}

	// sjson only replaces the values, so the content stays pretty printed.
	sanitizedContent := content
	for jsonPath, replacementValue := range replacements {
		jsonKey := convertJsonPathToKey(jsonPath)
		sanitizedContent, err = sjson.Set(sanitizedContent, jsonKey, replacementValue)
		if err != nil {
			return "", "", true, fmt.Errorf("error replacing value at %s: %w", jsonPath, err)
		}
	}
	diffPatchText, isDiffEmpty := getDiff(content, inputFileName, sanitizedContent, outputFileName)
	return sanitizedContent, diffPatchText, isDiffEmpty, nil
}
