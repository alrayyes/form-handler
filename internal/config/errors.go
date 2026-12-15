// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"errors"
	"fmt"
)

// Sentinels for the environment-variable and origin validation errors below —
// named so a caller can tell one failure from another with errors.Is, rather
// than matching on a formatted sentence.
var (
	ErrRequiredWhenNoFormsFile        = errors.New("is required when FORMS_FILE is not set")
	ErrOriginsRequiredWhenNoFormsFile = errors.New("ALLOWED_ORIGINS is required when FORMS_FILE is not set")
	ErrRateLimitNotANumber            = errors.New("RATE_LIMIT_PER_HOUR must be a number")
	ErrNoFormsConfigured              = errors.New("at least one form must be configured")
	ErrAddrInvalid                    = errors.New("ADDR must be host:port")
	ErrDrainDelayInvalid              = errors.New("DRAIN_DELAY must be a duration such as 5s, and not negative")
	ErrLogLevelInvalid                = errors.New("LOG_LEVEL is not debug, info, warn or error")

	ErrOriginNotAURL   = errors.New("not a URL")
	ErrOriginBadScheme = errors.New("must start with http:// or https://")
	ErrOriginNoHost    = errors.New("has no host")
	ErrOriginHasExtra  = errors.New("must be scheme://host[:port] with nothing after it")
)

// FormError says which form was wrong and what about it.
//
// Typed rather than a formatted string because these are the errors a person
// reads at deploy time, and the three parts are worth keeping separate: the
// form so they know where to look, the field so they know what to change, and
// the reason so they know why it is not acceptable. It also lets the tests
// assert on the field rather than on the wording of a sentence.
type FormError struct {
	// Form is the form's id, or its position in the file when the id is what is
	// missing.
	Form   string
	Field  string
	Reason string
}

func (e *FormError) Error() string {
	return fmt.Sprintf("form %s: %s: %s", e.Form, e.Field, e.Reason)
}

// MissingSecretError is a named environment variable that turned out to be
// empty.
//
// Separate from FormError because it is the one configuration mistake that is
// not in the configuration file: the file is right, the deployment around it is
// not, and the fix is somewhere else entirely.
//
// The field is called Variable rather than anything with "password" in it. That
// is not squeamishness — it holds a variable name, never a secret, and naming
// it accurately keeps both readers and the taint analysers from concluding that
// a credential is being formatted into an error message.
type MissingSecretError struct {
	Form     string
	Variable string
}

func (e *MissingSecretError) Error() string {
	return fmt.Sprintf("form %s: %s is empty or unset", e.Form, e.Variable)
}
