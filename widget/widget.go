// Package widget embeds the script customers paste into their sites.
package widget

import _ "embed"

//go:embed embed.js
var Script []byte
