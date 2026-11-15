// Package fonts embeds the DejaVu fonts used in the PDF (see LICENSE in this folder).
// DejaVu has the △ ♭ ♯ − glyphs that the chord symbols need.
package fonts

import _ "embed"

var (
	//go:embed DejaVuSans.ttf
	Sans []byte
	//go:embed DejaVuSans-Bold.ttf
	SansBold []byte
	//go:embed DejaVuSans-Oblique.ttf
	SansOblique []byte
	//go:embed DejaVuSansMono.ttf
	Mono []byte
)
