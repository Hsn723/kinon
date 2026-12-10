package kinon

import (
	"errors"
	"fmt"
	"strings"
)

// FieldError reports which kintone field causes an error.
type FieldError struct {
	Path string
	Err  error
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("kinon: %s: %v", e.Path, e.Err)
}

func (e *FieldError) Unwrap() error { return e.Err }

func wrapField(path string, err error) error {
	var fe *FieldError
	if errors.As(err, &fe) {
		sep := "."
		if strings.HasPrefix(fe.Path, "[") {
			sep = ""
		}
		return &FieldError{
			Path: path + sep + fe.Path,
			Err:  fe.Err,
		}
	}
	return &FieldError{Path: path, Err: err}
}
