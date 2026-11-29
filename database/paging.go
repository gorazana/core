package database

// PageTotal returns the number of matching rows for a page read with offset
// and limit that returned got rows, running count only when the page cannot
// tell (PERF-F9): a page that is not full ends the result, so the total is
// offset + got without a count(*). A full page, or an empty page past the
// first, still counts.
func PageTotal(offset, limit, got int, count func() (int64, error)) (int, error) {
	if limit > 0 && got < limit && (got > 0 || offset == 0) {
		return offset + got, nil
	}
	total, err := count()
	return int(total), err
}
