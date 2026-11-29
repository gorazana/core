package filesystem

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfilesystem "github.com/goravel/framework/filesystem"
)

// RequireDefault stops the start when the default disk cannot be built
// (FILESYSTEM_DISK names an unknown disk, or one whose configuration is
// incomplete). Goravel only logs that error: the Storage facade is then nil
// for every disk, and the first consumer fails later with a nil pointer
// error that names neither the variable nor the cause.
func RequireDefault(app foundation.Application) {
	if app.MakeStorage() != nil {
		return
	}
	config := app.MakeConfig()
	disk := config.GetString("filesystems.default")
	_, err := frameworkfilesystem.NewDriver(config, disk)
	if err == nil {
		err = errors.New("the storage service is not available")
	}
	panic(fmt.Sprintf("FILESYSTEM_DISK=%s: the default filesystem disk cannot be built: %v", disk, err))
}
