package module

// The approved lean core (catalogue plan, section 2). Kernel modules cannot be
// removed or purged: core boot and every tenant store depend on them. The
// other base modules ship with every product; their data is never purged by
// tooling.
var (
	kernelModules = map[string]bool{"access": true, "tenancy": true}
	baseModules   = map[string]bool{"access": true, "tenancy": true, "localisation": true, "settings": true, "jobs": true, "notifications": true, "files": true, "audit": true}
)

// Kernel reports whether key is a kernel module (access, tenancy).
func Kernel(key string) bool { return kernelModules[key] }

// Base reports whether key is one of the eight base modules, kernel included.
func Base(key string) bool { return baseModules[key] }
