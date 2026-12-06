// Package theme holds the color schemes tfx can be drawn in, each a palette
// whose colors are named by what they are, not where the screen uses them;
// the screen gives them their uses. Colors come from here alone, so a
// golden file's colors do not change with the terminal's settings.
package theme

import (
	"maps"
	"slices"
)

// Palette is a color scheme. Colors are written as #rrggbb.
type Palette struct {
	// Dark is true of a scheme for a dark terminal background.
	Dark bool

	Base, Surface0, Surface1          string
	Overlay, Subtext0, Subtext1, Text string
	Dim                               string

	Blue, Mauve, Green, Yellow, Peach, Red, Teal string

	// Pick is the background of a marked row, PickSel of a marked row
	// under the cursor. Fresh is that of a row that just came or changed.
	Pick, PickSel, Fresh string
}

// palettes are the schemes that can be chosen by name.
var palettes = map[string]Palette{
	// default is Catppuccin Mocha made lighter, so that the surfaces stand
	// out on a terminal.
	"default": {
		Dark: true,
		Base: "#1e1e2e", Surface0: "#3b3b52", Surface1: "#525270",
		Overlay: "#8888a4", Subtext0: "#b0b8d1", Subtext1: "#d0d6e8", Text: "#e0e4f0",
		Dim:  "#706f87",
		Blue: "#96bfff", Mauve: "#d4b0ff", Green: "#b5f0b0", Yellow: "#ffe5a0", Peach: "#ffc49a", Red: "#f5a3b5", Teal: "#94e2d5",
		Pick: "#3a3150", PickSel: "#4d4068", Fresh: "#2c3147",
	},
	// latte is Catppuccin Latte, for a light background.
	"latte": {
		Base: "#eff1f5", Surface0: "#ccd0da", Surface1: "#bcc0cc",
		Overlay: "#7c7f93", Subtext0: "#6c6f85", Subtext1: "#5c5f77", Text: "#4c4f69",
		Dim:  "#9ca0b0",
		Blue: "#1e66f5", Mauve: "#8839ef", Green: "#40a02b", Yellow: "#df8e1d", Peach: "#fe640b", Red: "#d20f39", Teal: "#179299",
		Pick: "#e6dcf7", PickSel: "#d6c6f2", Fresh: "#dee6f5",
	},
}

// The schemes used when the config file names none: one for a dark
// background and one for a light one.
const (
	DefaultDark  = "default"
	DefaultLight = "latte"
)

// Names are the names of the schemes, sorted.
func Names() []string { return slices.Sorted(maps.Keys(palettes)) }

// Get is the scheme named name, and whether there is one.
func Get(name string) (Palette, bool) {
	p, ok := palettes[name]
	return p, ok
}
