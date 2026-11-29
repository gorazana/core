//go:build unix

package setup

import (
	"fmt"
	"os"
	"syscall"
)

// fileIdentity is a file's device and inode: a file deleted and created
// again under the same name is another database.
func fileIdentity(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("ino:%d:%d", st.Dev, st.Ino)
	}
	return ""
}
