// SPDX-License-Identifier: GPL-3.0-or-later

package contact_test

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alrayyes/form-handler/internal/contact"
	"github.com/alrayyes/form-handler/internal/contact/mailertest"
)

// Validate takes three strings a stranger typed. It either hands back a
// message that satisfies every promise the delivery code relies on, or it
// rejects, and it never does both or neither.
func FuzzValidate(f *testing.F) {
	f.Add("Ada", "ada@example.com", "A message long enough to pass.", "")
	f.Add("  ", "ada@example.com", "A message long enough to pass.", "")
	f.Add("Ada", "Ada <ada@example.com>", "A message long enough to pass.", "")
	f.Add("Ada", "ada@example.com", "short", "")
	f.Add("Ada", "ada@example.com", "A message long enough to pass.", "http://spam.example")
	f.Add("A\r\nBcc: x@example.com", "ada@example.com", "A message long enough to pass.", "")

	f.Fuzz(func(t *testing.T, name, email, message, website string) {
		msg, rejected := contact.Validate(contact.Submission{
			Name: name, Email: email, Message: message, Website: website,
		})

		if rejected != nil {
			if msg != (contact.Message{}) {
				t.Fatalf("a rejection came with a message: %+v", msg)
			}

			return
		}

		if msg.Name == "" || strings.TrimSpace(msg.Name) != msg.Name ||
			utf8.RuneCountInString(msg.Name) > contact.MaxNameLen {
			t.Fatalf("name out of bounds: %q", msg.Name)
		}
		if n := utf8.RuneCountInString(msg.Body); n < contact.MinMessageLen || n > contact.MaxMessageLen {
			t.Fatalf("body is %d runes", n)
		}
		addr, err := mail.ParseAddress(msg.Email)
		if err != nil || addr.Address != msg.Email || len(msg.Email) > contact.MaxEmailLen {
			t.Fatalf("email %q is not a bare, bounded address", msg.Email)
		}
	})
}

// Whatever bytes arrive at the endpoint, the answer is one of the statuses the
// contract documents, as JSON. A 500 or a panic here is a way to knock the
// service over from the public internet.
func FuzzSubmissionBody(f *testing.F) {
	f.Add(goodBody)
	f.Add(`{}`)
	f.Add(`[]`)
	f.Add(`null`)
	f.Add(`{"name":"Ada","email":"ada@example.com","message":"A message long enough to pass.","extra":1}`)
	f.Add(`{"name":"Ada","email":"ada@example.com","message":"A message long enough to pass."} trailing`)
	f.Add(`{"name":`)
	f.Add("\xff\xfe\x00")
	f.Add(`{"name":"\ud800","email":"a@b.c","message":"A message long enough to pass."}`)

	f.Fuzz(func(t *testing.T, body string) {
		h := newHandler(t, mailertest.NewFake(), 1000000)

		res := post(t, h, body, origin)

		switch res.Code {
		case http.StatusAccepted, http.StatusBadRequest, http.StatusUnprocessableEntity:
		default:
			t.Fatalf("status %d for %q", res.Code, body)
		}
		if !json.Valid(res.Body.Bytes()) {
			t.Fatalf("the answer is not JSON: %q", res.Body.String())
		}
	})
}
