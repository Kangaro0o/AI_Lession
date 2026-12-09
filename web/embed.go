// Package web embeds the classroom's HTML, JavaScript and course assets so a
// single executable can be copied to a Windows or macOS machine.
package web

import "embed"

// FS contains the pages and the assets/ subtree.
//
//go:embed *.html assets
var FS embed.FS
