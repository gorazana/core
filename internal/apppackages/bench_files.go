package apppackages

import "errors"

// WatchBenchFiles journals host-owned inputs and generated outputs using the
// same recovery copies as application package installation. Checkout links
// are managed separately by the bench and must never be traversed.
func WatchBenchFiles(root string, paths ...string) (func(commit bool) error, error) {
	tx, err := newTransaction(root)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		if err := tx.Watch(path); err != nil {
			return nil, errors.Join(err, tx.Close())
		}
	}
	return func(commit bool) error {
		var restore error
		if !commit {
			restore = tx.Rollback()
		}
		return errors.Join(restore, tx.Close())
	}, nil
}
