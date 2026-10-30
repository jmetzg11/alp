package models

import "errors"

var (
	ErrInvalidCredentials = errors.New("models: invalid credentials")
	ErrNoRecord           = errors.New("models: no matching record found")
	ErrAccountTaken       = errors.New("models: account belongs to another company")
	ErrDuplicateName      = errors.New("models: name already taken")
)
