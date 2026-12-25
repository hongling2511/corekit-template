// Package errcode declares the program's error codes: six digits, service
// (11 and up; 10 is corekit's), module and number. Declaring one twice
// stops the program at start-up. docs/errcodes.md is exported from here.
package errcode

import (
	"net/http"

	"github.com/hongling2511/corekit/errx"
)

//go:generate sh ../../scripts/gen-errcodes.sh ../../docs/errcodes.md

var (
	// ErrUserNotFound is the error of a user ID that names no user.
	ErrUserNotFound = errx.Register(110001, http.StatusNotFound, "user not found")
	// ErrSecretNotFound is the error of a secret ID that names no secret.
	ErrSecretNotFound = errx.Register(110002, http.StatusNotFound, "secret not found")
	// ErrAuthzRuleNotFound is the error of a rule ID that names no authorization rule.
	ErrAuthzRuleNotFound = errx.Register(110003, http.StatusNotFound, "authorization rule not found")
	// ErrUserNameTaken is the error of a user name another user has, ignoring case.
	ErrUserNameTaken = errx.Register(110004, http.StatusConflict, "user name already exists")
)
