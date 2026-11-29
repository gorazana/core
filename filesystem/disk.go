// Package filesystem holds the starter's additions to Goravel's Storage:
// serialised disk resolution, the adapter that corrects the goravel/s3
// driver for the "s3" and "r2" disks, and the start-up refusal of a default
// disk that cannot be built. See README.md.
package filesystem

import (
	"sync"

	contractsfilesystem "github.com/goravel/framework/contracts/filesystem"

	"github.com/gorazana/core/facades"
)

var resolving sync.Mutex

// Disk returns the named disk of the Storage facade. Goravel's Storage keeps
// its disks in a map without a lock and builds every disk but the default on
// first use, so two requests that name a disk at the same time can stop the
// process ("concurrent map read and map write"). Every caller in core/ and
// modules/ therefore resolves disks here, one at a time.
func Disk(name string) contractsfilesystem.Driver {
	return From(facades.Storage(), name)
}

// From is Disk for a Storage the caller already holds (a provider's
// application instance). It takes the same lock.
func From(storage contractsfilesystem.Storage, name string) contractsfilesystem.Driver {
	resolving.Lock()
	defer resolving.Unlock()
	return storage.Disk(name)
}
