//go:build windows

package launcher

import (
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// fixEncoding turns a line that isn't valid UTF-8 into UTF-8, assuming it was
// written in the system ANSI code page (e.g. cp1251 on Russian Windows). Older
// Java versions ignore -Dstdout.encoding and print in that code page, which
// otherwise shows up as "?" or broken characters.
func fixEncoding(s string) string {
	if utf8.ValidString(s) || s == "" {
		return s
	}
	b := []byte(s)
	n, err := windows.MultiByteToWideChar(windows.GetACP(), 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return s
	}
	w := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(windows.GetACP(), 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return s
	}
	return string(utf16.Decode(w))
}
