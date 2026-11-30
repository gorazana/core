package appupgrade

import (
	"encoding/json"
	"fmt"
)

const conflictRecord = ".gorazana/core-upgrade-conflicts.json"

// A .rej removed from a recorded conflict is the operator's explicit acceptance
// of the current app copy, including a locally deleted file.
type conflictSet struct {
	Target string          `json:"target"`
	Files  map[string]bool `json:"files"`
}

func readConflicts(root, target string) (appFile, conflictSet, error) {
	before, err := read(root, conflictRecord)
	record := conflictSet{target, map[string]bool{}}
	if err != nil || before.data == nil {
		return before, record, err
	}
	if err = json.Unmarshal(before.data, &record); err != nil {
		return before, record, err
	}
	if record.Target != target || record.Files == nil {
		return before, record, fmt.Errorf("pending conflicts in %s: finish gorazana upgrade --to %s before changing target", conflictRecord, record.Target)
	}
	return before, record, nil
}
