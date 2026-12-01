package appui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// PublishPreparedApplication relocates installer-owned links and pnpm metadata
// before publishing a complete prepared application. The callback owns the
// destination guard and atomic source-to-destination move. On callback failure
// it must leave source in place, so the original entries can be restored.
func PublishPreparedApplication(source, destination string, publish func() error) (result error) {
	if publish == nil {
		return fmt.Errorf("prepared application publication requires a move callback")
	}
	plan, err := planPublicationLinks(destination, source, []string{"."}, nil)
	if err != nil {
		return err
	}
	if err := plan.planPnpmFiles(source, []string{"."}); err != nil {
		return err
	}
	canonicalSource, err := canonicalArtifactPath(source)
	if err != nil {
		return err
	}
	// Keep recovery outside the caller-owned staging parent, which the caller
	// may remove after a failed new-application transaction.
	backup, err := os.MkdirTemp(filepath.Dir(plan.root), ".gorazana-ui-recovery-")
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			_ = os.RemoveAll(backup)
		}
	}()
	operations := publicationOperations{rename: os.Rename, link: createPublicationLink, write: writeSource}
	if err := plan.prepare(backup, operations); err != nil {
		return err
	}
	plan.root = canonicalSource
	defer func() {
		if result != nil {
			if err := plan.restore(operations.rename); err != nil {
				keepBackup = true
				result = errors.Join(result, fmt.Errorf("prepared application recovery is incomplete; retained %s: %w", backup, err))
			}
		}
	}()
	if err := plan.apply(operations.rename); err != nil {
		return err
	}
	return publish()
}
