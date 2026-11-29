//go:build js && wasm

package main

//goland:noinspection
import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/padaiyal/sanitizer/common"
	"gopkg.in/yaml.v3"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"syscall/js"
	"time"
)

var jsGlobal = js.Global()
var jsCall = jsGlobal.Call

var document = jsGlobal.Get("document")

var config = common.Config{}
var ruleSets = map[string]common.RuleSet{}

// Shows an error to the user and resets the page.
func alertError(message string) {
	common.LogError(errors.New(message))
	jsCall("resetPageAfterAlert", message)
}

// Makes an HTTP GET request to the URL and unmarshals the response body into responseStruct,
// as JSON or YAML based on the URL's extension.
func getResponse[T interface{}](url string, responseStruct *T) error {
	common.LogDebug("url = ", url)
	response, err := http.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned status %d", url, response.StatusCode)
	}
	bodyBytes, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	switch filepath.Ext(url) {
	case ".json":
		return json.Unmarshal(bodyBytes, responseStruct)
	case ".yaml", ".yml":
		return yaml.Unmarshal(bodyBytes, responseStruct)
	default:
		return fmt.Errorf("unsupported file type: %s", url)
	}
}

func sanitizeFile(file js.Value) {
	filePath := file.Get("name").String()
	fileExtension := common.GetFileExtension(filePath)
	var onLoaded, onError js.Func
	release := func() {
		onLoaded.Release()
		onError.Release()
	}
	onLoaded = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer release()
		data := jsGlobal.Get("Uint8Array").New(args[0])
		content := make([]byte, data.Get("length").Int())
		js.CopyBytesToGo(content, data)

		unsanitizedContent, err := common.ToPrettyJson(content)
		if err != nil {
			alertError("Error parsing '" + filePath + "' : " + err.Error())
			return nil
		}
		sanitizedFileName := common.GenerateSanitizedFileName(filePath)
		sanitizedContent, diffPatchText, isDiffEmpty, err := common.Sanitize(string(content), fileExtension, filePath, sanitizedFileName, ruleSets, config)
		if err != nil {
			alertError("Error sanitizing '" + filePath + "': " + err.Error())
			return nil
		}
		common.LogDebug("Showing output. filePath=", filePath, ", time=", time.Now().Unix())
		jsCall(
			"addOutput",
			filePath,
			string(unsanitizedContent),
			sanitizedFileName,
			sanitizedContent,
			diffPatchText,
			isDiffEmpty,
			common.GetRuleFilePath(fileExtension),
		)
		return nil
	})
	onError = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer release()
		alertError("Error reading '" + filePath + "': " + args[0].Call("toString").String())
		return nil
	})
	file.Call("arrayBuffer").Call("then", onLoaded, onError)
}

func sanitizeCallbackFromJS(_ js.Value, _ []js.Value) any {
	/**
	Callback when an input file is selected to be sanitized.
	*/
	uploadButton := document.Call("getElementById", "upload_button")
	filesElement := uploadButton.Get("files")
	filesCount := filesElement.Get("length").Int()
	if filesCount <= 0 {
		return nil
	}
	if filesCount > config.MaximumInputFilesThroughWebsite {
		alertError("Cannot sanitize more than " + strconv.Itoa(config.MaximumInputFilesThroughWebsite) + " files at a time.\nSelect a lesser number of files.")
		return nil
	}
	files := make([]js.Value, 0, filesCount)
	filesIterated := map[string]bool{}
	for index := 0; index < filesCount; index++ {
		file := filesElement.Call("item", index)
		fileSizeInMB := file.Get("size").Int() / (1024 * 1024)
		filePath := file.Get("name").String()
		if fileSizeInMB > config.MaximumInputFileSizeThroughWebsiteInMB {
			alertError("Size of file " + filePath + " (" + strconv.Itoa(fileSizeInMB) + " MB) exceeds maximum supported file size of " + strconv.Itoa(config.MaximumInputFileSizeThroughWebsiteInMB) + " MB.")
			return nil
		}
		if _, isRuleSetPresent := ruleSets[common.GetFileExtension(filePath)]; !isRuleSetPresent {
			alertError("Unsupported file '" + filePath + "'. Supported file extensions are: " + strings.Join(config.SupportedFileExtensions, ", ") + ".")
			return nil
		}
		if filesIterated[filePath] {
			alertError("Multiple files with the same name (" + filePath + ") isn't supported. Please choose files with different names.")
			return nil
		}
		filesIterated[filePath] = true
		files = append(files, file)
	}
	jsCall("clearOutputs")
	jsCall("showElement", "display_panel")
	jsCall("showElement", "overlay-spinner", "flex")
	// Files are read asynchronously, and each is sanitized in its own callback.
	for _, file := range files {
		sanitizeFile(file)
	}
	return nil
}

// Start of execution.
func main() {
	// Load config.
	if err := getResponse("script/config.json", &config); err != nil {
		// The page can't work without the config.
		alertError("Error loading the config: " + err.Error())
		return
	}

	common.LogDebug("SupportedFileExtensions = ", strings.Join(config.SupportedFileExtensions, ","))

	// Load rule sets.
	allowedFileFormats := make([]string, 0, len(config.SupportedFileExtensions))
	for _, supportedFileExtension := range config.SupportedFileExtensions {
		common.LogDebug("Loading rule set for " + supportedFileExtension + " files.")
		ruleSet := common.RuleSet{}
		if err := getResponse(common.GetRuleFilePath(supportedFileExtension), &ruleSet); err != nil {
			alertError("Error loading the rules for ." + supportedFileExtension + " files: " + err.Error())
			continue
		}
		ruleSets[supportedFileExtension] = ruleSet
		allowedFileFormats = append(allowedFileFormats, "."+supportedFileExtension)
	}
	common.LogDebug("Allowed file formats: ", strings.Join(allowedFileFormats, ","))
	uploadButton := document.Call("getElementById", "upload_button")
	// Set the callback to invoke when a file is selected. It's used for the lifetime of the page, so it's never released.
	uploadButton.Set("oninput", js.FuncOf(sanitizeCallbackFromJS))
	// Restricts the file types that can be loaded based on rule set availability.
	uploadButton.Call("setAttribute", "accept", strings.Join(allowedFileFormats, ","))

	// Keep the script running for callbacks to be processed.
	select {}
}
