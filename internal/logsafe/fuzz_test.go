// SPDX-License-Identifier: GPL-3.0-or-later

package logsafe_test

import (
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/alrayyes/form-handler/internal/logsafe"
)

// Whatever arrives in a header, the value that reaches the log is one line of
// valid text, no longer than the bound plus the marker.
func FuzzString(f *testing.F) {
	f.Add("https://www.example.com")
	f.Add("https://evil.example\n{\"level\":\"error\"}")
	f.Add("a\r\nb\x00c\x7f\u0085d")
	f.Add("\xff\xfe not utf-8")
	f.Add(string(make([]byte, 1000)))

	f.Fuzz(func(t *testing.T, v string) {
		got := logsafe.String(v)

		if !utf8.ValidString(got) {
			t.Fatalf("invalid UTF-8 in %q", got)
		}
		if n := utf8.RuneCountInString(got); n > logsafe.Max+1 {
			t.Fatalf("%d runes, more than the bound allows", n)
		}
		for _, r := range got {
			if unicode.IsControl(r) || r == utf8.RuneError {
				t.Fatalf("%U survived in %q", r, got)
			}
		}
	})
}
