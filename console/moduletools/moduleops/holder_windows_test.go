package moduleops

import (
	"strconv"
	"testing"
)

func TestWindowsJournalHolderIdentity(t *testing.T) {
	live := self()
	if live.Host == "" || live.Boot == "" || live.Start == "" || live.gone() {
		t.Fatalf("unrecognized live process: %+v", live)
	}
	ticks, err := strconv.ParseUint(live.Start, 10, 64)
	if err != nil || ticks <= 1 {
		t.Fatalf("invalid creation timestamp %q", live.Start)
	}
	earlier := live
	earlier.Start = strconv.FormatUint(ticks-1, 10)
	if !earlier.gone() {
		t.Fatal("reused PID retained an earlier process's lock")
	}
	for _, start := range []string{"", "invalid", "0"} {
		uncertain := live
		uncertain.Start = start
		if uncertain.gone() {
			t.Fatal("unreadable start identity was considered gone")
		}
	}
	foreign := earlier
	foreign.Boot = "different-boot"
	if foreign.gone() {
		t.Fatal("foreign boot identity was considered gone")
	}
}
