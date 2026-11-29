// Package website embeds the website's config and rule files, so they can be built into the command line tool.
package website

import "embed"

// Config is the content of script/config.json.
//
//go:embed script/config.json
var Config []byte

// Rules contains the rule files, at rules/<extension>.yaml.
//
//go:embed rules/*.yaml
var Rules embed.FS
