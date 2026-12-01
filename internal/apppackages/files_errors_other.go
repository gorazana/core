//go:build !windows

package apppackages

import (
	"errors"
	"syscall"
)

func filesDirectoryNotEmpty(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST)
}
