package application

import "errors"

var (
	ErrActivityAlreadyExists = errors.New("activity already exists")
	ErrActivityNotFound      = errors.New("activity not found")
	ErrNoActivitiesToProcess = errors.New("no activities to process")
)
