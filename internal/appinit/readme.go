package appinit

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed app_readme.md.stub
var appReadme string

// writeReadme replaces the cloned Goravel skeleton README with the Gorazana
// application guide. The README is application-owned afterwards: it is not a
// Core publication, so installs and upgrades never rewrite it.
func writeReadme(app, manager string) error {
	readme := strings.NewReplacer("@@APP@@", filepath.Base(app), "@@MANAGER@@", manager).Replace(appReadme)
	return os.WriteFile(filepath.Join(app, "README.md"), []byte(readme), 0644)
}
