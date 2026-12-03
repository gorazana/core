package module

import "fmt"

// Each breaking source cohort updates this version together with its upgrade
// rules. It describes the compiled core, independently of host module metadata.
const compiledCoreVersion = "0.8.0"

func (r *Registry) validateCoreVersions() {
	version, err := ParseVersion(compiledCoreVersion)
	if err != nil {
		r.boot.problems = append(r.boot.problems, bootProblem("core.module.invalid_core_version", "compiled core version is invalid", err))
		return
	}
	for _, owner := range r.boot.keys {
		required := r.boot.manifests[owner].Core
		if !versionInRange(version, required, false) {
			r.boot.problems = append(r.boot.problems, bootProblem("core.module.incompatible_core", fmt.Sprintf("module %q requires core %q; compiled core is %s", owner, required, compiledCoreVersion), nil))
		}
	}
}
