// Package notimpl provides the error used by every stubbed code path.
//
// Each stub names the task in docs/TASKS.md that will replace it, so a
// failing conformance case or benchmark points straight at the work that
// is still missing.
package notimpl

import (
	"errors"
	"fmt"
)

// Error reports a feature that has not been built yet.
type Error struct {
	Task string // task identifier, for example "T-504"
	What string // short description of the missing feature
}

func (e *Error) Error() string {
	return fmt.Sprintf("not implemented: %s (task %s)", e.What, e.Task)
}

// New returns a not-implemented error for the given task.
func New(task, what string) error {
	return &Error{Task: task, What: what}
}

// Is reports whether err (or anything it wraps) is a not-implemented error.
func Is(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// TaskOf returns the task identifier carried by err, or "" if there is none.
func TaskOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Task
	}
	return ""
}
