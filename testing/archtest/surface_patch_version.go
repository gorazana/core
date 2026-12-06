package archtest

import (
	"fmt"
	"go/constant"
	"go/types"

	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

// ADR-22 R14 makes CoreVersion release metadata. Advancing only its patch
// number within the same minor does not change the API contract. Match the
// actual typed declaration and its exact value-change diagnostic; removal,
// type changes, other constants and every other API change remain subject to
// the ordinary release and upgrade-rule checks.
func corePatchVersionChange(old, current []*packages.Package, oldPath, currentPath string) string {
	const corePath = "github.com/gorazana/core"
	if oldPath != corePath || currentPath != corePath {
		return ""
	}
	value := func(pkgs []*packages.Package) string {
		for _, pkg := range publicPackages(pkgs) {
			if pkg.PkgPath != corePath+"/module" {
				continue
			}
			version, ok := pkg.Types.Scope().Lookup("CoreVersion").(*types.Const)
			if !ok || version.Type() != types.Typ[types.UntypedString] {
				return ""
			}
			return constant.StringVal(version.Val())
		}
		return ""
	}
	before, after := value(old), value(current)
	oldVersion, newVersion := "v"+before, "v"+after
	if !fullCoreReleaseTag.MatchString(oldVersion) || !fullCoreReleaseTag.MatchString(newVersion) ||
		semver.MajorMinor(oldVersion) != semver.MajorMinor(newVersion) || semver.Compare(newVersion, oldVersion) <= 0 {
		return ""
	}
	return fmt.Sprintf("./module.CoreVersion: value changed from %q to %q", before, after)
}
