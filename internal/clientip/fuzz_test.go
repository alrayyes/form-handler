// SPDX-License-Identifier: GPL-3.0-or-later

package clientip_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/alrayyes/form-handler/internal/clientip"
)

// The address and the header are both the sender's to choose, and the trusted
// list is an operator's typing. None of them may panic the resolver, and what
// comes out is either an address or the documented placeholder.
func FuzzResolver(f *testing.F) {
	f.Add("10.0.0.0/8,192.0.2.1", "10.0.0.5:4000", "203.0.113.7, 10.0.0.9")
	f.Add("2001:db8::/32", "[2001:db8::1]:443", "2001:db8:ffff::1")
	f.Add("10.0.0.5", "10.0.0.5", ",,, ,")
	f.Add("", "", "")
	f.Add("::ffff:10.0.0.1/104", "[::ffff:10.0.0.1]:80", "::ffff:203.0.113.7")
	f.Add("not-an-address", "garbage", "garbage, more garbage")

	f.Fuzz(func(t *testing.T, trusted, remote, xff string) {
		resolver, err := clientip.NewResolver(strings.Split(trusted, ","))
		if err != nil {
			return
		}

		req := httptest.NewRequest(http.MethodPost, "/contact", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", xff)

		got := resolver.From(req)
		if got == clientip.Unknown {
			return
		}
		if _, err := netip.ParseAddr(got); err != nil {
			t.Fatalf("%q is neither an address nor the placeholder", got)
		}
	})
}
