package moduleops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// An interrupted command (a crash, a killed process, a rollback that ran out
// of time) leaves its stage folder behind. The journal in it is everything
// needed to put the tree back: the owned files as they were, every content
// the command wrote to them, and every rename, created and removed folder.
// It is written before each change. Recovery runs only while holding the
// generator lock, and only after the lock's holder is known to be gone.

type journalFile struct {
	Data   []byte      `json:"data"`
	Mode   fs.FileMode `json:"mode"`
	Absent bool        `json:"absent"`
}

type journal struct {
	Holder  holder                 `json:"holder"`
	Files   map[string]journalFile `json:"files"`
	Written map[string][]string    `json:"written"`
	Renames [][2]string            `json:"renames"`
	Created []string               `json:"created"`
	Removed []string               `json:"removed"`
	// Purged lists modules whose data module:purge deleted in this run, and
	// Purging the one whose purge was running: a rollback restores their
	// code, not their data.
	Purged  []string `json:"purged"`
	Purging string   `json:"purging"`
	// Watched are module folders the command placed, with their file
	// hashes when it placed them (folder -> file -> hash).
	Watched map[string]map[string]string `json:"watched,omitempty"`
}

const generatorLock = ".starter-generator.lock"

// holder identifies the process that holds the generator lock: its host and
// boot (a PID means nothing on another host or container, or after a
// reboot), and its start time (a PID can be reused).
type holder struct {
	Host  string `json:"host"`
	Boot  string `json:"boot"`
	PID   int    `json:"pid"`
	Start string `json:"start"`
}

func self() holder {
	host, _ := os.Hostname()
	return holder{Host: host, Boot: bootID(), PID: os.Getpid(), Start: startTime(os.Getpid())}
}

func bootID() string {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// startTime is a process's start time in clock ticks since boot (Linux), or
// "" where it cannot be read.
func startTime(pid int) string {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return ""
	}
	text := string(raw)
	end := strings.LastIndexByte(text, ')')
	if end < 0 {
		return ""
	}
	fields := strings.Fields(text[end+1:])
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}

// gone reports whether the holder is provably not running: it ran on this
// host and boot, and its PID is free or now belongs to a later process.
// Anything else (another host or container, an unreadable identity) is
// treated as possibly running.
func (h holder) gone() bool {
	me := self()
	if h.PID <= 0 || h.Host == "" || h.Host != me.Host || h.Boot == "" || h.Boot != me.Boot {
		return false
	}
	process, err := os.FindProcess(h.PID)
	if err == nil {
		err = process.Signal(syscall.Signal(0))
	}
	if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return true
	}
	now := startTime(h.PID)
	return h.Start != "" && now != "" && now != h.Start
}

func (h holder) String() string {
	return fmt.Sprintf("process %d on %s", h.PID, h.Host)
}

// lockHolder reads the generator lock: ok is false when it is free, and the
// holder is empty when the lock names none (make:module and module:purge
// write none).
func lockHolder(root string) (holder, bool) {
	raw, err := os.ReadFile(filepath.Join(root, "modules", generatorLock))
	if err != nil {
		return holder{}, false
	}
	var h holder
	_ = json.Unmarshal(raw, &h)
	return h, true
}

// acquire takes the generator lock for this process. A lock left by a
// holder that is provably gone is taken over; with force, any lock is (the
// operator has checked that no module command is running).
func acquire(root string, force bool) error {
	guard := filepath.Join(root, "modules", generatorLock)
	encoded, err := json.Marshal(self())
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, writeErr := file.Write(encoded)
			if err := errors.Join(writeErr, file.Close()); err != nil {
				_ = os.Remove(guard)
				return err
			}
			return nil
		}
		if !errors.Is(err, os.ErrExist) || attempt > 0 {
			return fmt.Errorf("generator lock unavailable: %w", err)
		}
		current, _ := lockHolder(root)
		if !force && !current.gone() {
			who := "another generator (make:module or module:purge), or one that crashed"
			if current.PID > 0 {
				who = "a module command, " + current.String()
			}
			return fmt.Errorf("generator lock is held by %s. If nothing is running, run go run ./tools/modules module:recover --force", who)
		}
		if err := os.Remove(guard); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return errors.New("generator lock unavailable")
}

// save writes the session's journal through a rename.
func (s *session) save() error {
	j := journal{Holder: self(), Files: map[string]journalFile{}, Written: map[string][]string{}, Renames: [][2]string{}, Created: []string{}, Removed: []string{},
		Purged: slices.Clone(s.purged), Purging: s.purging}
	for name, backup := range s.backups {
		j.Files[name] = journalFile{Data: backup.data, Mode: backup.mode, Absent: backup.absent}
	}
	for name, hashes := range s.written {
		j.Written[name] = slices.Clone(hashes)
	}
	for _, item := range s.renames {
		j.Renames = append(j.Renames, [2]string{relSlash(s.root, item.from), relSlash(s.root, item.to)})
	}
	for _, dir := range s.created {
		j.Created = append(j.Created, relSlash(s.root, dir))
	}
	for _, dir := range s.removed {
		j.Removed = append(j.Removed, relSlash(s.root, dir))
	}
	for dir, hashes := range s.watched {
		if j.Watched == nil {
			j.Watched = map[string]map[string]string{}
		}
		j.Watched[relSlash(s.root, dir)] = hashes
	}
	encoded, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.stage, catalogue.InterruptedJournal), encoded, 0o600)
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Recover finishes the rollback of every interrupted module command in root.
// It takes the generator lock first: a lock held by a command that may still
// be running (here or on another host) refuses, unless force. With force and
// no journal it only clears a stale lock. The returned lines say what was
// restored.
func Recover(root string, force bool) ([]string, error) {
	journals, err := catalogue.PendingJournals(root)
	if err != nil || len(journals) == 0 && !force {
		return nil, err
	}
	if err := acquire(root, force); err != nil {
		return nil, err
	}
	notes, err := recoverHeld(root, force)
	return notes, errors.Join(err, os.Remove(filepath.Join(root, "modules", generatorLock)))
}

// recoverHeld rolls back each journal while the caller holds the lock. It
// refuses (keeping everything) when an owned file holds content that is
// neither its state before the interrupted command nor something that
// command wrote: someone changed it since, and restoring would lose that.
func recoverHeld(root string, force bool) ([]string, error) {
	journals, err := catalogue.PendingJournals(root)
	if err != nil {
		return nil, err
	}
	var notes []string
	for _, file := range journals {
		raw, err := os.ReadFile(file)
		if err != nil {
			return notes, err
		}
		var j journal
		if err := json.Unmarshal(raw, &j); err != nil {
			return notes, fmt.Errorf("%s is not a readable journal: restore the tree by hand from it: %w", relSlash(root, file), err)
		}
		s := &session{root: root, stage: filepath.Dir(file), backups: map[string]fileBackup{}}
		var edited []string
		for name, f := range j.Files {
			s.backups[name] = fileBackup{data: f.Data, mode: f.Mode, absent: f.Absent}
			current, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			switch {
			case errors.Is(err, os.ErrNotExist):
				if !f.Absent {
					edited = append(edited, name)
				}
			case err != nil:
				return notes, err
			case !f.Absent && string(current) == string(f.Data):
			case slices.Contains(j.Written[name], contentHash(current)):
			default:
				edited = append(edited, name)
			}
		}
		if len(edited) > 0 && !force {
			slices.Sort(edited)
			return notes, fmt.Errorf("an interrupted module command left %s, but %s changed since; restoring would lose that. Check them, then run go run ./tools/modules module:recover --force",
				relSlash(root, filepath.Dir(file)), strings.Join(edited, ", "))
		}
		for _, item := range j.Renames {
			s.renames = append(s.renames, rename{filepath.Join(root, filepath.FromSlash(item[0])), filepath.Join(root, filepath.FromSlash(item[1]))})
		}
		for _, dir := range j.Created {
			s.created = append(s.created, filepath.Join(root, filepath.FromSlash(dir)))
		}
		for dir, hashes := range j.Watched {
			if s.watched == nil {
				s.watched = map[string]map[string]string{}
			}
			s.watched[filepath.Join(root, filepath.FromSlash(dir))] = hashes
		}
		for _, dir := range j.Removed {
			s.removed = append(s.removed, filepath.Join(root, filepath.FromSlash(dir)))
		}
		if err := s.undo(nil); err != nil {
			return notes, fmt.Errorf("finishing the rollback of an interrupted module command: %w", err)
		}
		if err := os.RemoveAll(s.stage); err != nil {
			return notes, err
		}
		note := "An interrupted module command was rolled back: the module folders and " + strings.Join(slices.Sorted(maps.Keys(j.Files)), ", ") + " are as they were before it."
		for _, kept := range s.kept {
			note += " " + kept + "."
		}
		if len(j.Purged) > 0 {
			note += " The data of " + strings.Join(j.Purged, ", ") + " was already purged and stays deleted: run migrate and tenant:migrate --all to recreate their empty tables, or remove them again."
		}
		if j.Purging != "" {
			note += " The purge of " + j.Purging + " was running: its data may be partly deleted. Run module:purge " + j.Purging + " --apply again to finish it, or restore it from the snapshot the purge took."
		}
		notes = append(notes, note)
	}
	return notes, nil
}

// recoverFirst rolls back an interrupted earlier command before a new one
// plans (with --apply), so the plan is made from the restored tree. A plan
// alone changes nothing and only says that a rollback is pending.
func recoverFirst(root string, apply bool, report *Report) error {
	if !apply {
		if journals, _ := catalogue.PendingJournals(root); len(journals) > 0 {
			report.warn("an interrupted module command is not rolled back yet; it will be first (or run module:recover)")
		}
		return nil
	}
	notes, err := Recover(root, false)
	for _, note := range notes {
		report.warn("%s", note)
	}
	return err
}
