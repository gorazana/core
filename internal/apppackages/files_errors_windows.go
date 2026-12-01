package apppackages

import (
	"errors"
	"syscall"
)

func filesDirectoryNotEmpty(err error) bool {
	// os.Remove returns the Windows system error, not the portable ENOTEMPTY
	// value. Unrelated files created during an operation must survive rollback.
	return errors.Is(err, syscall.ERROR_DIR_NOT_EMPTY) || errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST)
}
