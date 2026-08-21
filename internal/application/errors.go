package application

import "errors"

var (
	ErrActivityAlreadyExists = errors.New("activity already exists")
	ErrActivityNotFound      = errors.New("activity not found")
)
