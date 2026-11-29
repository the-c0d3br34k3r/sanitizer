# Usage

This guide covers the release artifacts, running the website locally, using the command line tool, using custom rules, and embedding the sanitizer WASM in another web app.

## Release artifacts
Every merge to `main` creates a [release](https://github.com/the-c0d3br34k3r/sanitizer/releases), versioned as `YYYY.MM.DD.N` (see [Versioning](../README.md#versioning)). Each release has:

| File | Contents |
| --- | --- |
| `sanitizer_<version>_<os>_<arch>` | The [command line tool](#command-line-tool), for `linux`, `darwin` (macOS) and `windows` (`.exe`), on `amd64` and `arm64`. |
| `sanitizer_<version>_website.zip` | The complete website, ready to be hosted. It's what's deployed to GitHub Pages. |
| `sanitizer_<version>.wasm` | The website's WASM, for [embedding in another web app](#embedding-in-another-web-app). |
| `sanitizer_<version>_wasm_exec.js` | The Go WASM support script the WASM needs. It must be from the same release as the WASM. |
| `checksums.txt` | The SHA-256 checksums of all the files above. |

### Verifying the downloads
Download `checksums.txt` into the same directory as the files, and run:
```
shasum -a 256 --check --ignore-missing checksums.txt   # macOS
sha256sum --check --ignore-missing checksums.txt       # Linux
```
On Windows, compare the output of `Get-FileHash <file>` in PowerShell with the file's line in `checksums.txt`.

### Using the command line tool
```
# Linux and macOS. Pick the file for your OS and CPU (amd64 for Intel/AMD, arm64 for ARM, Eg: Apple Silicon).
mv sanitizer_<version>_darwin_arm64 sanitizer
chmod +x sanitizer
./sanitizer -version
./sanitizer session.har
```
- On macOS, a downloaded binary is blocked by Gatekeeper the first time it runs, as it isn't signed. Allow it in *System Settings > Privacy & Security*, or run `xattr -d com.apple.quarantine sanitizer`.
- On Windows, run `sanitizer_<version>_windows_amd64.exe session.har` (or rename it to `sanitizer.exe`).
- Move it to a directory in your `PATH` (Eg: `/usr/local/bin`) to run it as `sanitizer` from anywhere.

For the flags, see [Running](#running).

### Hosting the website
```
unzip sanitizer_<version>_website.zip    # Extracts to website/
python3 -m http.server 8000 --directory website
```
Then open http://localhost:8000. Any static file server works (Eg: nginx, Apache, GitHub Pages, S3), as long as the files are served over HTTP, not opened from disk.

To customize the hosted website, edit the extracted files:
- The rules are in `website/rules/` (see [Custom rules](#on-the-website)).
- The config, branding and limits are in `website/script/config.json` (see [Configuration](../README.md#configuration)).

No rebuild is needed, as the WASM loads them when the page loads.

### Embedding the WASM
Copy the release's WASM and support script into your web app as `script/main.wasm` and `script/wasm_exec.js`, next to `script/config.json` and the `rules/` directory (which you can take from the website zip):
```
cp sanitizer_<version>.wasm         my-app/script/main.wasm
cp sanitizer_<version>_wasm_exec.js my-app/script/wasm_exec.js
```
Then follow [Embedding in another web app](#embedding-in-another-web-app).

## Running the website locally
```
make serve
```
This builds the website in `bin/website` and serves it at http://localhost:8000. Open it in a [supported browser](../README.md#support).

Any other HTTP server works too: run `make website` and serve `bin/website`. The `website` directory itself can't be served as is, as it doesn't contain the WASM. Opening `index.html` directly from disk (`file://`) won't work, as the WASM fetches `script/config.json` and the rule files over HTTP.

## Command line tool
The `sanitizer` binary sanitizes files without a browser. The default config ([`website/script/config.json`](../website/script/config.json)) and rules ([`website/rules`](../website/rules)) are built into it, so it doesn't need the rest of the project.

### Installing
- Download the binary for your platform from the [releases](https://github.com/the-c0d3br34k3r/sanitizer/releases). See [Using the command line tool](#using-the-command-line-tool) for setting it up.
- Or build it from source with `make build`, which writes it to `bin/sanitizer`.

### Running
```
sanitizer [flags] <file>...
```
Each input file is written to `<name>_sanitized.<extension>`, next to the input file or in the `-out-dir` directory. The exit code is `0` on success, `1` if any file couldn't be sanitized, and `2` for invalid arguments.

| Flag | Description |
| --- | --- |
| `-rules [extension=]path` | Additional rule file. See [Custom rules](#with-the-command-line-tool). Can be repeated. |
| `-no-default-rules` | Don't load the built-in rules. Only rules passed with `-rules` are used. |
| `-config path` | Config file to use instead of the built-in one. |
| `-out-dir path` | Directory to write the sanitized files to. It's created if it doesn't exist. |
| `-diff` | Print the diff of the changes made to each file. |
| `-verbose` | Print debug logs to stderr. **These include the sensitive values being sanitized.** |
| `-version` | Print the version. |

Examples:
```
sanitizer session.har
sanitizer -diff -out-dir sanitized/ a.har b.har
sanitizer -rules har=my_rules.yaml session.har
```

## Custom rules
Rule files are YAML files with one or more rules. For the format, refer to [website/rules/README.md](../website/rules/README.md).

### With the command line tool
Pass your rule files with `-rules`. They're merged on top of the built-in rules, so both are applied. A custom rule with the same JSON path as a built-in rule overrides it.
```
sanitizer -rules har=my_rules.yaml -rules har=team_rules.yaml session.har
```
- `har=` sets the file extension the rules apply to. Without it, the extension is the rule file's name without `.yaml` (Eg: `my_rules/har.yaml` applies to `.har` files).
- Rules for a new extension (Eg: `-rules json=my_json_rules.yaml`) let the tool sanitize files with that extension. The files must contain JSON.
- To use only your rules, add `-no-default-rules`.

### On the website
The website loads one rule file per file extension, `website/rules/<extension>.yaml`, and doesn't merge multiple rule files.
- **Adding rules for an existing file type:** add them as more entries under `rules:` in the existing file (Eg: `website/rules/har.yaml`). If you maintain a fork, keep your rules in a clearly marked block at the end of the file, so they're easier to keep when rebasing on the latest changes.
- **Adding a new file type:**
    1. Add a rule file named `website/rules/<extension>.yaml`.
    2. Add the extension to `SupportedFileExtensions` in [`website/script/config.json`](../website/script/config.json).

    Only JSON content is supported, so the new file type must be JSON-based.

Rule files edited in `website/rules` are also built into the command line tool the next time it's built.

## Embedding in another web app
There's no standalone JavaScript API yet. The WASM is built for this project's own page, so the host page must provide the following.

### Files at fixed paths
The WASM fetches these paths relative to the page, and parses them based on their extension:
- `script/config.json`
- `rules/<extension>.yaml`, for each extension in `SupportedFileExtensions`

The simplest setup is to start from a copy of the website (the release's `sanitizer_<version>_website.zip`, or `bin/website` built by `make website`) and replace `index.html` with your page.

### Loading the WASM
Include `script/wasm_exec.js` and load `script/main.wasm` (both in a [release](#embedding-the-wasm), or added to `bin/website/script` by `make website`; `wasm_exec.js` comes from the Go installation and must match the Go version the WASM was built with), as done in [`website/index.html`](../website/index.html):
```html
<script src="script/wasm_exec.js"></script>
<script>
    const go = new Go();
    WebAssembly.instantiateStreaming(
        fetch("script/main.wasm"),
        go.importObject
    ).then((result) => {
        go.run(result.instance);
    });
</script>
```

### Upload input
The page must contain a file input with the ID `upload_button`:
```html
<input type="file" id="upload_button" multiple>
```
Sanitization starts when files are picked from it. The WASM sets its accepted file types from `SupportedFileExtensions`.

### Global JavaScript functions
The WASM calls these global functions. Define them to show the results in your own UI. The default versions are in [`website/script/script.js`](../website/script/script.js) and [`website/script/html_utils.js`](../website/script/html_utils.js).

| Function | Called when |
| --- | --- |
| `clearOutputs()` | A new set of files is about to be sanitized. |
| `showElement(id, display)` | An element should be shown. The WASM calls it with `display_panel` and `overlay-spinner`. |
| `addOutput(unsanitized_file_name, unsanitized_content, sanitized_file_name, sanitized_content, diffPatchText, isDiffEmpty, ruleFilePath)` | A file has been sanitized. It's called once per file. `diffPatchText` is a unified diff of the changes, and `isDiffEmpty` is `true` if nothing was changed. |
| `resetPageAfterAlert(alertText)` | An error occurred (Eg: the config or rules couldn't be loaded, too many files were picked, a file is too large or unsupported, or a file can't be parsed). |

### Alternative: iframe
If you don't need a custom UI, embedding the hosted page in an `<iframe>` is simpler.
