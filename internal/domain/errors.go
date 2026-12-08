package domain

import "errors"

var (
ErrNotFound            = errors.New("resource not found")
ErrDuplicateEvent      = errors.New("event with this idempotency key already exists")
ErrInvalidInput        = errors.New("invalid input data")
ErrInvalidReplayStatus = errors.New("only failed or dead-letter deliveries can be replayed")
)