// Package lang embeds core's translation catalogue: <locale>.json files of
// key → text, addressed as "core.<key>".
package lang

import "embed"

//go:embed *.json
var Files embed.FS
