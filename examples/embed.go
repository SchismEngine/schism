// Package examples embeds the sample programs shipped with Schism.
package examples

import "embed"

//go:embed hello.*.asm peak.*.asm
var FS embed.FS

// Bourbon is The Third Bourbon, a windowed game for macOS and Windows.
//
//go:embed bourbon.*.asm *.raw
var Bourbon embed.FS
