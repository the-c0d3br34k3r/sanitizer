package common

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
)

const hars = "../tests/e2e/resources/hars"

func TestMain(m *testing.M) {
	// The debug logs are noisy and include the sensitive values.
	Verbose = false
	os.Exit(m.Run())
}

// Loads the website's config and HAR rules.
func loadDefaults(t *testing.T) (Config, map[string]RuleSet) {
	t.Helper()
	config := Config{}
	if err := json.Unmarshal([]byte(readFile(t, "../website/script/config.json")), &config); err != nil {
		t.Fatalf("parsing config: %v", err)
	}
	ruleSet := RuleSet{}
	if err := yaml.Unmarshal([]byte(readFile(t, "../website/"+GetRuleFilePath("har"))), &ruleSet); err != nil {
		t.Fatalf("parsing rules: %v", err)
	}
	return config, map[string]RuleSet{"har": ruleSet}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func assertSameJson(t *testing.T, got string, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("parsing result: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("parsing expected: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("sanitized content doesn't match expected:\n%s", got)
	}
}

// Runs a single rule against the content and returns the replacements.
func runRule(t *testing.T, content string, ruleJsonPath string, action string, config Config) map[string]string {
	t.Helper()
	var parsedContent any
	if err := json.Unmarshal([]byte(content), &parsedContent); err != nil {
		t.Fatal(err)
	}
	channel := make(chan map[string]string, 1)
	waitGroup := sync.WaitGroup{}
	waitGroup.Add(1)
	runRuleDetectionTask(ruleDetectionTaskInput{
		Content:      parsedContent,
		RuleJsonPath: ruleJsonPath,
		RuleInfo:     RuleInfo{Action: action},
		Config:       &config,
	}, &channel, &waitGroup)
	waitGroup.Wait()
	return <-channel
}

func TestLogDebug(t *testing.T) {
	// Only checks that it doesn't fail, in both modes.
	LogDebug("not printed")
	Verbose = true
	defer func() { Verbose = false }()
	LogDebug("printed")
}

func TestRunTasks(t *testing.T) {
	inputs := []int{1, 2, 3}
	outputs := runTasks(func(input int, channel *chan int, waitGroup *sync.WaitGroup) {
		*channel <- input * 10
		waitGroup.Done()
	}, &inputs)
	sum := 0
	for _, output := range *outputs {
		sum += output
	}
	if len(*outputs) != 3 || sum != 60 {
		t.Errorf("got %v, want the 3 outputs 10, 20 and 30", *outputs)
	}
}

func TestFileNames(t *testing.T) {
	cases := map[string][2]string{
		// path: {sanitized path, extension}
		"dir/a.b.har":    {"dir/a.b_sanitized.har", "har"},
		"dir.v1/session": {"dir.v1/session_sanitized", ""},
	}
	for path, want := range cases {
		if got := GenerateSanitizedFileName(path); got != want[0] {
			t.Errorf("GenerateSanitizedFileName(%q) = %q, want %q", path, got, want[0])
		}
		if got := GetFileExtension(path); got != want[1] {
			t.Errorf("GetFileExtension(%q) = %q, want %q", path, got, want[1])
		}
	}
	if got := GetRuleFilePath("har"); got != "rules/har.yaml" {
		t.Errorf("GetRuleFilePath = %q", got)
	}
}

func TestConvertJsonPathToKey(t *testing.T) {
	// Array indices are quoted in the paths returned by jsonpath.GetWithPaths.
	got := convertJsonPathToKey(`$["log"]["entries"]["0"]["request"]["headers"]["3"]["value"]`)
	want := "log.entries.0.request.headers.3.value"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGetSecretReplacement(t *testing.T) {
	config, _ := loadDefaults(t)
	patterns := getSanitizedValuePatterns(&config)

	first := getSecretReplacement("topsecret", patterns, "secret")
	if !strings.HasPrefix(first, "secret_") {
		t.Errorf("replacement %q doesn't have the secret prefix", first)
	}
	if again := getSecretReplacement("topsecret", patterns, "secret"); again != first {
		t.Errorf("replacement isn't deterministic: %q != %q", first, again)
	}
	if other := getSecretReplacement("othersecret", patterns, "secret"); other == first {
		t.Errorf("different secrets have the same replacement")
	}

	// Already sanitized values are kept.
	for _, value := range []string{first, "<REMOVED>"} {
		if got := getSecretReplacement(value, patterns, "secret"); got != value {
			t.Errorf("already sanitized value %q was replaced with %q", value, got)
		}
	}
	// Values that only contain a replacement are still sanitized.
	for _, value := range []string{"a=" + first + "; b=topsecret", "<REMOVED> topsecret"} {
		if got := getSecretReplacement(value, patterns, "secret"); got == value {
			t.Errorf("partially sanitized value %q wasn't sanitized", value)
		}
	}
}

func TestRunRuleDetectionTask(t *testing.T) {
	config, _ := loadDefaults(t)
	content := `{"a": "topsecret", "b": 1, "c": "<REMOVED>"}`

	t.Run("contextual replacement", func(t *testing.T) {
		got := runRule(t, content, `$["a"]`, "contextual_replacement", config)
		if !strings.HasPrefix(got[`$["a"]`], "secret_") || len(got) != 1 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("remove", func(t *testing.T) {
		got := runRule(t, content, `$["a"]`, "remove", config)
		if got[`$["a"]`] != "<REMOVED>" || len(got) != 1 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("already sanitized values are skipped", func(t *testing.T) {
		if got := runRule(t, content, `$["c"]`, "remove", config); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("non string values are skipped", func(t *testing.T) {
		if got := runRule(t, content, `$["b"]`, "remove", config); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("invalid JSON path", func(t *testing.T) {
		if got := runRule(t, content, `$[`, "remove", config); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("unsupported action", func(t *testing.T) {
		if got := runRule(t, content, `$["a"]`, "encrypt", config); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("supported but unimplemented action", func(t *testing.T) {
		withEncrypt := config
		withEncrypt.SupportedActions = append([]string{"encrypt"}, config.SupportedActions...)
		if got := runRule(t, content, `$["a"]`, "encrypt", withEncrypt); len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
}

func TestSanitizeMatchesExpected(t *testing.T) {
	config, ruleSets := loadDefaults(t)
	for _, name := range []string{"remove_and_contextual_replacement", "contextual_replacement", "github.com"} {
		t.Run(name, func(t *testing.T) {
			input := filepath.Join(hars, name+".har")
			expected := filepath.Join(hars, "expected_sanitized_files", name+"_sanitized.har")
			sanitized, diff, isDiffEmpty, err := Sanitize(readFile(t, input), "har", input, "out.har", ruleSets, config)
			if err != nil {
				t.Fatal(err)
			}
			if isDiffEmpty || !strings.Contains(diff, "+++ out.har") {
				t.Errorf("expected changes, got diff:\n%s", diff)
			}
			assertSameJson(t, sanitized, readFile(t, expected))
		})
	}
}

// The e2e tests expect these files to have nothing to sanitize. 1.har is also copied to 2.har - 8.har by the e2e tests.
func TestSanitizeIsIdempotent(t *testing.T) {
	config, ruleSets := loadDefaults(t)
	for _, name := range []string{"already_sanitized.har", "1.har"} {
		t.Run(name, func(t *testing.T) {
			input := filepath.Join(hars, name)
			content := readFile(t, input)
			sanitized, diff, isDiffEmpty, err := Sanitize(content, "har", input, "out.har", ruleSets, config)
			if err != nil {
				t.Fatal(err)
			}
			if !isDiffEmpty || diff != "--- "+input+"\n+++ out.har\n" {
				t.Errorf("file with nothing to sanitize was changed:\n%s", diff)
			}
			assertSameJson(t, sanitized, content)
		})
	}
}

func TestSanitizeErrors(t *testing.T) {
	config, ruleSets := loadDefaults(t)
	withJson := config
	withJson.SupportedFileExtensions = append([]string{"json"}, config.SupportedFileExtensions...)
	rootRule := map[string]RuleSet{"har": {Rules: map[string]RuleInfo{"$": {Action: "remove"}}}}

	cases := []struct {
		name      string
		content   string
		extension string
		ruleSets  map[string]RuleSet
		config    Config
		wantError string
	}{
		{"unsupported extension", `{}`, "txt", ruleSets, config, "unsupported file extension"},
		{"missing rule set", `{}`, "json", ruleSets, withJson, "rule set not found"},
		{"invalid JSON", `{`, "har", ruleSets, config, "error parsing"},
		// A rule matching the whole content can't be replaced.
		{"replacement error", `"topsecret"`, "har", rootRule, config, "error replacing value"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, _, err := Sanitize(c.content, c.extension, "in", "out", c.ruleSets, c.config)
			if err == nil || !strings.Contains(err.Error(), c.wantError) {
				t.Errorf("got error %v, want %q", err, c.wantError)
			}
		})
	}
}

// Checks that each built-in HAR rule matches the values it's meant to, case-insensitively, and nothing else.
func TestHarRules(t *testing.T) {
	config, ruleSets := loadDefaults(t)
	header := func(name string, value string) map[string]string {
		return map[string]string{"name": name, "value": value}
	}
	sensitiveHeaders := []map[string]string{
		header("cookie", "a=1"), header("Set-Cookie", "b=2; Path=/"),
		header("authorization", "Bearer abc"), header("Proxy-Authorization", "Basic dXNlcjpwYXNz"),
		header("WWW-Authenticate", "Bearer realm=x"),
		header("x-api-key", "key1"), header("X-Goog-Api-Key", "key2"), header("Ocp-Apim-Subscription-Key", "key3"),
		header("x-auth-token", "t1"), header("X-Amz-Security-Token", "t2"), header("x-client-data", "t3"),
		header("X-CSRF-Token", "c1"), header("x-xsrf-token", "c2"),
		header("X-Forwarded-For", "203.0.113.7"), header("cf-connecting-ip", "203.0.113.8"), header("Forwarded", "for=203.0.113.9"),
	}
	safeHeaders := []map[string]string{header("Content-Type", "application/json"), header("x-cookie-consent", "yes"), header("accept", "*/*")}
	removedParams := []map[string]string{header("Password", "hunter2"), header("client_secret", "s1"), header("OTP", "123456")}
	replacedParams := []map[string]string{
		header("access_token", "q1"), header("Key", "q2"), header("code", "q3"), header("X-Amz-Signature", "q4"),
		header("SAMLResponse", "PHNhbWw+"), header("authenticity_token", "q5"),
	}
	safeParams := []map[string]string{header("page", "2"), header("username", "alice")}

	entry := map[string]any{
		"serverIPAddress": "198.51.100.1",
		"request": map[string]any{
			"headers":     append(append([]map[string]string{}, sensitiveHeaders...), safeHeaders...),
			"cookies":     []map[string]string{header("OTZ", "o1"), header("session", "s1")},
			"queryString": append(append(append([]map[string]string{}, removedParams...), replacedParams...), safeParams...),
			"postData":    map[string]any{"params": append(append(append([]map[string]string{}, removedParams...), replacedParams...), safeParams...)},
		},
		"response": map[string]any{"headers": safeHeaders, "cookies": []map[string]string{header("theme", "dark")}},
	}
	content, _ := json.Marshal(map[string]any{"log": map[string]any{"entries": []any{entry}}})
	sanitized, _, _, err := Sanitize(string(content), "har", "in.har", "out.har", ruleSets, config)
	if err != nil {
		t.Fatal(err)
	}

	var result struct {
		Log struct {
			Entries []struct {
				ServerIPAddress string `json:"serverIPAddress"`
				Request         struct {
					Headers     []map[string]string `json:"headers"`
					Cookies     []map[string]string `json:"cookies"`
					QueryString []map[string]string `json:"queryString"`
					PostData    struct {
						Params []map[string]string `json:"params"`
					} `json:"postData"`
				} `json:"request"`
				Response struct {
					Headers []map[string]string `json:"headers"`
					Cookies []map[string]string `json:"cookies"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	if err = json.Unmarshal([]byte(sanitized), &result); err != nil {
		t.Fatal(err)
	}
	got := result.Log.Entries[0]

	isReplaced := func(value string) bool { return strings.HasPrefix(value, config.SecretPrefix+"_") }
	isRemoved := func(value string) bool { return value == config.RemovedSecretReplacement }
	check := func(kind string, values []map[string]string, want func(string) bool, wantDescription string) {
		t.Helper()
		for _, value := range values {
			if !want(value["value"]) {
				t.Errorf("%s %q: got %q, want %s", kind, value["name"], value["value"], wantDescription)
			}
		}
	}
	isUnchanged := func(value string) bool { return !isReplaced(value) && !isRemoved(value) }

	n := len(sensitiveHeaders)
	check("header", got.Request.Headers[:n], isReplaced, "a contextual replacement")
	check("header", got.Request.Headers[n:], isUnchanged, "it unchanged")
	check("response header", got.Response.Headers, isUnchanged, "it unchanged")
	for kind, params := range map[string][]map[string]string{"query string parameter": got.Request.QueryString, "form parameter": got.Request.PostData.Params} {
		check(kind, params[:len(removedParams)], isRemoved, "it removed")
		check(kind, params[len(removedParams):len(removedParams)+len(replacedParams)], isReplaced, "a contextual replacement")
		check(kind, params[len(removedParams)+len(replacedParams):], isUnchanged, "it unchanged")
	}
	// The OTZ cookie is removed, as remove wins over the contextual replacement of all cookies.
	check("cookie", got.Request.Cookies[:1], isRemoved, "it removed")
	check("cookie", got.Request.Cookies[1:], isReplaced, "a contextual replacement")
	check("response cookie", got.Response.Cookies, isReplaced, "a contextual replacement")
	if !isReplaced(got.ServerIPAddress) {
		t.Errorf("serverIPAddress: got %q, want a contextual replacement", got.ServerIPAddress)
	}
}
