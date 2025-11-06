package elevenlabs

import (
	"fmt"
	"strings"
)

// APIError represents an error response from the API.
//
// At this stage, any error that is not a ValidationError is returned in this format.
type APIError struct {
	Detail APIErrorDetail `json:"detail"`
}

// APIErrorDetail contains detailed information about an APIError.
type APIErrorDetail struct {
	Status         string `json:"status"`
	Message        string `json:"message"`
	AdditionalInfo string `json:"additional_info,omitempty"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api error - %s", e.Detail.Message)
}

// IsPermanent returns true, indicating this is a permanent error.
// API errors (bad requests, unauthorized, etc.) should not be retried
// as they indicate a problem with the request itself.
func (e *APIError) IsPermanent() bool {
	return true
}

// ValidationError represents a request validation error response from the API.
type ValidationError struct {
	Detail *[]ValidationErrorDetailItem `json:"detail"`
}

type ValidationErrorDetailItem struct {
	Loc  []ValidationErrorDetailLocItem `json:"loc"`
	Msg  string                         `json:"msg"`
	Type string                         `json:"type"`
}

type ValidationErrorDetailLocItem string

func (i *ValidationErrorDetailLocItem) UnmarshalJSON(b []byte) error {
	*i = ValidationErrorDetailLocItem(strings.Trim(string(b), "\""))
	return nil
}

func (e *ValidationError) Error() string {
	if (*e).Detail != nil && len(*e.Detail) > 0 {
		return fmt.Sprintf("validation error - %s", (*e.Detail)[0].Msg)
	}
	return "validation error"
}

// IsPermanent returns true, indicating this is a permanent error.
// Validation errors indicate problems with the request format/content
// and should not be retried as retrying will produce the same error.
func (e *ValidationError) IsPermanent() bool {
	return true
}

// PermanentErr is an interface for errors that should not be retried.
// Errors implementing this interface indicate a permanent failure condition
// that will not be resolved by retrying the operation.
type PermanentErr interface {
	error
	IsPermanent() bool
}

// permanentError wraps an error to mark it as permanent.
type permanentError struct {
	err error
}

// Error returns the error message.
func (e *permanentError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return "permanent error"
}

// Unwrap returns the underlying error.
func (e *permanentError) Unwrap() error {
	return e.err
}

// IsPermanent returns true, indicating this is a permanent error.
func (e *permanentError) IsPermanent() bool {
	return true
}

// NewPermanentError wraps the given error as a permanent error.
// Permanent errors should not be retried and indicate a failure condition
// that will not be resolved by retrying the operation.
func NewPermanentError(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}
