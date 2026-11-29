# sanitizer
[![Go WASM - Build, Test & Deploy](https://github.com/the-c0d3br34k3r/sanitizer/actions/workflows/go_wasm_build_test_deploy.yml/badge.svg?branch=main)](https://github.com/the-c0d3br34k3r/sanitizer/actions/workflows/go_wasm_build_test_deploy.yml)
<br>

Identify and sanitize sensitive information.

## Support
The sanitizer can be used through the [website](#demo) or the [command line tool](#command-line-tool).

The following browsers are supported:
- Google Chrome
- Firefox

Multiple files can be sanitized at the same time.<br>

### Limitations
- Maximum of 10 files can be sanitized at a time through the website.
- Each file cannot exceed 500 MB through the website.
- Only HAR files are supported at the moment.

The website's file count and size limits can be changed in [`website/script/config.json`](website/script/config.json) (see [Configuration](#configuration)).

## Project layout
| Path | Contents |
| --- | --- |
| `website/` | The website's source: `index.html`, CSS, images, JavaScript, the config (`script/config.json`) and the rules (`rules/`). `make website` builds the servable website from it. |
| `common/` | The sanitizer, shared by the website and the command line tool. |
| `wasm/` | The website's entry point, compiled to WASM (`bin/main.wasm`). |
| `bin/` | Build outputs (not committed): the command line tool, the WASM, and the servable website in `bin/website`. |
| `cli/` | The command line tool's entry point, compiled to a standalone binary. |
| `tests/e2e/` | End-to-end browser tests. |
| `doc/` | Documentation. |

## Command line tool
The standalone `sanitizer` binary has the default config and rules built in, so it doesn't need the rest of the project.
```
sanitizer session.har                                  # Writes session_sanitized.har
sanitizer -rules har=my_rules.yaml -out-dir out/ *.har # Adds custom rules to the built-in ones
sanitizer -h                                           # Lists all the options
```
Download it for your platform from the [releases](https://github.com/the-c0d3br34k3r/sanitizer/releases) (see [how to use the release artifacts](doc/USAGE.md#release-artifacts)), or build it with `make build`. For more details, refer to [doc/USAGE.md](doc/USAGE.md#command-line-tool).

## Development
All build and test actions are run with `make`, both locally and in the [CI workflow](.github/workflows/go_wasm_build_test_deploy.yml). Run `make help` to list the targets.

| Command | Description |
| --- | --- |
| `make build-wasm` | Build the website's WASM to `bin/main.wasm`. |
| `make website` | Build the servable website in `bin/website`: a copy of `website/` with the WASM and the matching `wasm_exec.js` added. |
| `make serve` | Build the website and serve it at http://localhost:8000. |
| `make build` | Build the command line tool for your platform to `bin/sanitizer`. |
| `make dist VERSION=<version>` | Build the release artifacts to `dist/`: the command line tool for all release platforms, the WASM, the website zip, and their checksums. |
| `make test` | Run the unit tests. Fails if the coverage is below 100%. |
| `make test-race` | Run the unit tests with the race detector (requires cgo). |
| `make test-e2e` | Build the website and run the end-to-end browser tests against it. See the [prerequisites](#end-to-end-test-prerequisites). |
| `make fmt` | Format the Go code. |
| `make lint` | Check the formatting, and run `go vet` and [staticcheck](https://staticcheck.dev). |
| `make all` | Lint, run the unit tests, and build the command line tool and the website. |
| `make clean` | Remove the build outputs. |

Opening `index.html` directly from disk (`file://`) won't work, as the WASM fetches the config and rule files over HTTP. Use `make serve`, or serve `bin/website` with any other HTTP server. `website/` itself can't be served as is, as it doesn't contain the WASM.

*NOTE: The Makefile ignores the untracked `vendor` directory (`GOFLAGS=-mod=mod`), so an out of date `vendor` directory doesn't break the build.*

#### End-to-end test prerequisites
The e2e tests drive Chrome and Firefox through Selenium and need:
- The WebDriver binaries from the [`padaiyal/depot`](https://github.com/padaiyal/depot) repository's `webdriver` directory, checked out to `depot/webdriver` at the project root. Drivers are looked up as `chromedriver_<os>_<CHROME_DRIVER_VERSION>` and `geckodriver_<os>_<GECKO_DRIVER_VERSION>`.
- The following environment variables:
    - `CHROME_DRIVER_VERSION`, `GECKO_DRIVER_VERSION` - WebDriver versions to use.
    - `CHROME_BROWSER_PATH`, `FIREFOX_BROWSER_PATH` - Paths to the browser binaries.

Refer to the [CI workflow](.github/workflows/go_wasm_build_test_deploy.yml) for the versions currently tested.

### Continuous integration
On every pull request and push to `main`, the CI workflow lints, runs the unit tests (on Linux, macOS and Windows) and runs the end-to-end tests.

On every merge (push) to `main`, it also:
- Builds the website (`make website`) and deploys `bin/website` to GitHub Pages. This requires the repository's *Settings > Pages > Source* to be set to *GitHub Actions*.
- Tags the commit with a version and creates a [release](https://github.com/the-c0d3br34k3r/sanitizer/releases) with the command line tool binaries for Linux, macOS and Windows (amd64 and arm64), the WASM, a zip of the website, and their SHA-256 checksums. For how to use them, refer to [doc/USAGE.md](doc/USAGE.md#release-artifacts).

#### Versioning
Versions are formatted as `YYYY.MM.DD.N`, using the UTC date of the merge. `N` starts at `0` for the first merge of the day and is incremented for every merge after it on the same day (Eg: `2026.11.28.0`, `2026.11.28.1`, then `2026.11.29.0`).

The version of a binary is shown by `sanitizer -version`.

## Usage
After building the website with `make website`, you can host `bin/website` as static content on any HTTP server.

For running locally, using the command line tool, using custom rules, and embedding the sanitizer in another web app, refer to [doc/USAGE.md](doc/USAGE.md).

### Host custom version

#### Conditions
- Do not modify or remove the following:
    - `padaiyal` organization footer.
    - [`LICENSE`](LICENSE) file.
- Follow the terms and conditions of the [`LICENSE`](LICENSE).

<br>
You can host a custom version of this project with your own set of rules by:
#### Forking this repository
You can fork this repository to maintain you own version of this project.<br>
Be sure to rebase on the latest changes periodically to pull in new bugfixes and features.

#### Adding/Updating the rules.
- The rule files can be found in the `website/rules` directory.<br>
- There are separate rule files for each file format (Eg: `har.yaml`)<br>
- For more info on writing rules refer to [website/rules/README.md](website/rules/README.md).<br>

*NOTE: If the rules you'd be adding/updating would benefit a wider audience, please consider adding it to the original project via an issue & pull request.*

#### Custom branding
Please ensure you follow the [terms and conditions](#conditions).
##### Title
To set a custom title:
 - In `website/script/config.json`, set the `WebsiteTitle` value to the desired title text (Eg: `ABC Sanitizer Tool`).
 - The recommended title text length is less than 30 characters.
 - The title text is displayed as the tab title and in the navbar.
##### Logo
To use a custom logo for the tab and navbar:
- In `website/script/config.json`, set the `WebsiteIconPath` value to the path of your image, relative to the `website` directory (Eg: `img/icon.png` for `website/img/icon.png`).
- The recommended minimum image resolution is 240x240.
- Supported file formats: JPEG, PNG.

#### Configuration
Other settings in `website/script/config.json`. They're also built into the command line tool, which can use a different config with `-config`:

| Key | Description |
| --- | --- |
| `MaximumInputFilesThroughWebsite` | Maximum number of files that can be sanitized at a time through the website. |
| `MaximumInputFileSizeThroughWebsiteInMB` | Maximum size of each input file through the website, in MB. |
| `RemovedSecretReplacement` | Value that replaces secrets matched by `remove` rules (default `<REMOVED>`). |
| `SecretPrefix` | Prefix of values generated by `contextual_replacement` rules (default `secret`). |
| `SupportedFileExtensions` | File extensions accepted for sanitization. Each needs a matching `website/rules/<extension>.yaml`. |
| `SupportedActions` | Rule actions that are allowed. |
| `Diff2HtmlConfiguration` | Options passed to [diff2html](https://github.com/rtfpessoa/diff2html) for rendering the diff of sanitized files. |

#### Hosting
You can host the website built in `bin/website` on any web server, or use GitHub Pages to host it directly from your fork (see [Continuous integration](#continuous-integration)).

## Demo
The tool can be accessed [here](https://the-c0d3br34k3r.github.io/sanitizer/).
