// Package styles embeds the generated design tokens for server-side use
// (the tenant theme stylesheet and contrast checks).
package styles

import _ "embed"

//go:embed tokens.json
var Tokens []byte
