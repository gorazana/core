package appupgrade

import (
	"fmt"
	"io"

	"github.com/gorazana/core/internal/appui"
)

// Shared bootstrap, Vite and resource files may be recorded by both Core and
// the UI installer. Publish their new UI ownership hashes with the source
// merge, so dependency rollback and later verification resume see one state.
func reconcileUIOwnership(root string, p *plan, out io.Writer) error {
	if len(p.edits) == 0 {
		return nil
	}
	before, err := read(root, appui.LockName)
	if err != nil || before.data == nil {
		return err
	}
	changes := make(map[string][]byte, len(p.edits))
	for _, e := range p.edits {
		changes[e.name] = e.after.data
	}
	raw, unclaimed, err := appui.ReconcileOwnership(root, changes)
	if err != nil {
		return err
	}
	for _, name := range unclaimed {
		fmt.Fprintf(out, "UI ownership needs manual reconciliation for %s; its recorded UI hash stays unchanged while the app edit is merged.\n", name)
	}
	if raw != nil {
		p.edits = append(p.edits, edit{appui.LockName, before, appFile{raw, before.mode}})
	}
	return nil
}
