package cli

import "fmt"

// exitError is a run that should stop with a specific process status.
type exitError struct {
	Code int
	Msg  string
}

func (e *exitError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	return fmt.Sprintf("exit %d", e.Code)
}

func exitErr(code int, err error) error {
	if err == nil {
		return &exitError{Code: code}
	}
	return &exitError{Code: code, Msg: err.Error()}
}
