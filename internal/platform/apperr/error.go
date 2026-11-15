package apperr

import "net/http"

// Error carries both the HTTP status and the stable business error code.
type Error struct {
	Status  int
	Code    int
	Message string
	Cause   error `json:"-"`
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error { return e.Cause }

func WithCause(value *Error, cause error) *Error {
	copy := *value
	copy.Cause = cause
	return &copy
}

func New(status int, code int, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, 1001, message)
}

func Unauthorized(message string) *Error {
	return New(http.StatusUnauthorized, 1002, message)
}

func Forbidden(message string) *Error {
	return New(http.StatusForbidden, 1003, message)
}

func NotFound(message string) *Error {
	return New(http.StatusNotFound, 1004, message)
}

func Conflict(message string) *Error {
	return New(http.StatusConflict, 1005, message)
}

func TooManyRequests(message string) *Error {
	return New(http.StatusTooManyRequests, 1006, message)
}

func Unprocessable(message string) *Error {
	return New(http.StatusUnprocessableEntity, 1007, message)
}

func InsufficientPoints(message string) *Error {
	return New(http.StatusPaymentRequired, 2001, message)
}

func ServiceUnavailable(message string) *Error {
	return New(503, 1503, message)
}

func CommitUnconfirmed() *Error {
	return New(http.StatusServiceUnavailable, 1504, "操作结果暂未确认，请先刷新查询当前状态，避免重复提交")
}

func Internal(message string) *Error {
	return New(http.StatusInternalServerError, 5000, message)
}
