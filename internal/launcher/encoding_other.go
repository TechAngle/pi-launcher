//go:build !windows

package launcher

import "strings"

// fixEncoding replaces invalid UTF-8 (other systems use UTF-8 for Java output).
func fixEncoding(s string) string { return strings.ToValidUTF8(s, "�") }
