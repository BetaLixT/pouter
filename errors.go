package pouter

import (
	"fmt"
	"net/http"
)

type StatusError interface {
	error
	StatusCode() int
}

type HeadersError interface {
	error
	Headers() http.Header
}

type httpError struct {
	status  int
	message string
	headers http.Header
}

func (e *httpError) Error() string {
	return e.message
}

func (e *httpError) StatusCode() int {
	return e.status
}

func (e *httpError) Headers() http.Header {
	return e.headers
}

func NewError(status int, message string) error {
	return &httpError{
		status:  status,
		message: message,
	}
}

func ErrorWithHeaders(err error, headers http.Header) error {
	status := http.StatusInternalServerError
	if se, ok := err.(StatusError); ok {
		status = se.StatusCode()
	}

	// Merge headers if error already has headers
	if he, ok := err.(HeadersError); ok {
		existing := he.Headers()
		for k, v := range headers {
			existing[k] = append(existing[k], v...)
		}
		headers = existing
	}

	return &httpError{
		status:  status,
		message: err.Error(),
		headers: headers,
	}
}

func Error400BadRequest(message string, args ...any) error {
	return &httpError{status: http.StatusBadRequest, message: fmt.Sprintf(message, args...)}
}

func Error401Unauthorized(message string, args ...any) error {
	return &httpError{status: http.StatusUnauthorized, message: fmt.Sprintf(message, args...)}
}

func Error403Forbidden(message string, args ...any) error {
	return &httpError{status: http.StatusForbidden, message: fmt.Sprintf(message, args...)}
}

func Error404NotFound(message string, args ...any) error {
	return &httpError{status: http.StatusNotFound, message: fmt.Sprintf(message, args...)}
}

func Error405MethodNotAllowed(message string, args ...any) error {
	return &httpError{status: http.StatusMethodNotAllowed, message: fmt.Sprintf(message, args...)}
}

func Error409Conflict(message string, args ...any) error {
	return &httpError{status: http.StatusConflict, message: fmt.Sprintf(message, args...)}
}

func Error410Gone(message string, args ...any) error {
	return &httpError{status: http.StatusGone, message: fmt.Sprintf(message, args...)}
}

func Error422UnprocessableEntity(message string, args ...any) error {
	return &httpError{status: http.StatusUnprocessableEntity, message: fmt.Sprintf(message, args...)}
}

func Error429TooManyRequests(message string, args ...any) error {
	return &httpError{status: http.StatusTooManyRequests, message: fmt.Sprintf(message, args...)}
}

func Error500InternalServerError(message string, args ...any) error {
	return &httpError{status: http.StatusInternalServerError, message: fmt.Sprintf(message, args...)}
}

func Error501NotImplemented(message string, args ...any) error {
	return &httpError{status: http.StatusNotImplemented, message: fmt.Sprintf(message, args...)}
}

func Error502BadGateway(message string, args ...any) error {
	return &httpError{status: http.StatusBadGateway, message: fmt.Sprintf(message, args...)}
}

func Error503ServiceUnavailable(message string, args ...any) error {
	return &httpError{status: http.StatusServiceUnavailable, message: fmt.Sprintf(message, args...)}
}

func Error504GatewayTimeout(message string, args ...any) error {
	return &httpError{status: http.StatusGatewayTimeout, message: fmt.Sprintf(message, args...)}
}

type ErrorResponseBody struct {
	Status int           `json:"status" description:"HTTP status code"`
	Title  string        `json:"title" description:"Short description of the error"`
	Detail string        `json:"detail,omitempty" description:"Detailed error message"`
	Errors []ErrorDetail `json:"errors,omitempty" description:"List of specific errors"`
}

type ErrorDetail struct {
	Location string `json:"location,omitempty" description:"Where the error occurred (e.g., path.id, query.limit)"`
	Message  string `json:"message" description:"Error message"`
	Value    any    `json:"value,omitempty" description:"The invalid value"`
}

func statusText(code int) string {
	return http.StatusText(code)
}
