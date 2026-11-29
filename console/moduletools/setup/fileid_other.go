//go:build !unix

package setup

// fileIdentity has no portable inode here; the record then matches on the
// file path and the landlord migrations table only.
func fileIdentity(string) string { return "" }
