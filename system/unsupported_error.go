package system

// unsupportedError is an error with its own text that still matches a package
// sentinel with errors.Is. fmt.Errorf("%w") would append the sentinel's text,
// which is worded for another platform.
type unsupportedError struct {
	msg      string
	sentinel error
}

func (e *unsupportedError) Error() string { return e.msg }
func (e *unsupportedError) Unwrap() error { return e.sentinel }

// unsupportedErr returns an error whose text is exactly msg and which
// errors.Is sentinel.
func unsupportedErr(msg string, sentinel error) error {
	return &unsupportedError{msg: msg, sentinel: sentinel}
}
