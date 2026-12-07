// Package fonts holds the fonts built into the launcher (see NOTICE.md for
// their licences). The window version and the in-game overlay use them.
package fonts

import _ "embed"

//go:embed Lato-Semibold.ttf
var LatoSemibold []byte

//go:embed DejaVuSans-Bold.ttf
var DejaVuSansBold []byte

//go:embed DejaVuSansMono.ttf
var DejaVuSansMono []byte
