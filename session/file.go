package session

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{40}$`)

// ValidID accepts only the native random session identifier alphabet and size.
func ValidID(id string) bool { return sessionIDPattern.MatchString(id) }

// File confines session operations to a private directory. Atomic replacement
// never follows a pre-existing session symlink; Root also confines reads.
//
// Operations on one session ID are serialised by a striped lock (PERF-F13,
// PA-17): IDs map to one of fileLockStripes mutexes, so requests of different
// sessions no longer wait for each other's file I/O. Two concurrent requests
// of the same session still each write what they read (last write wins), as
// with every Goravel session driver.
type File struct {
	path     string
	lifetime time.Duration
	stripes  [fileLockStripes]sync.Mutex
}

// fileLockStripes is the number of session lock stripes.
const fileLockStripes = 64

// lock takes the stripe of a session ID (FNV-1a) and returns its unlock.
func (f *File) lock(id string) func() {
	hash := uint32(2166136261)
	for i := 0; i < len(id); i++ {
		hash ^= uint32(id[i])
		hash *= 16777619
	}
	stripe := &f.stripes[hash%fileLockStripes]
	stripe.Lock()
	return stripe.Unlock
}

func NewFile(path string, lifetime time.Duration) (*File, error) {
	if lifetime <= 0 {
		return nil, errors.New("session lifetime must be positive")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("session directory must be a real directory")
	}
	if err := os.Chmod(path, 0700); err != nil {
		return nil, err
	}
	return &File{path: path, lifetime: lifetime}, nil
}
func (*File) Close() error              { return nil }
func (*File) Open(string, string) error { return nil }
func (f *File) root(id string) (*os.Root, error) {
	if !ValidID(id) {
		return nil, errors.New("invalid session ID")
	}
	return os.OpenRoot(f.path)
}
func (f *File) Read(id string) (string, error) {
	defer f.lock(id)()
	root, err := f.root(id)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(id)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("session is not a regular file")
	}
	if time.Since(info.ModTime()) >= f.lifetime {
		return "", nil
	}
	data, err := root.ReadFile(id)
	return string(data), err
}
func (f *File) Write(id, data string) error {
	defer f.lock(id)()
	root, err := f.root(id)
	if err != nil {
		return err
	}
	defer root.Close()
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temp := ".session-" + hex.EncodeToString(random[:])
	defer root.Remove(temp)
	file, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return root.Rename(temp, id)
}
func (f *File) Destroy(id string) error {
	defer f.lock(id)()
	root, err := f.root(id)
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.Remove(id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
func (f *File) Gc(maxLifetime int) error {
	// Scan without the session locks: reads and writes are atomic
	// replacements, so a long walk must not stall every request. Each removal
	// takes its session's stripe briefly and re-checks the age, so a session
	// refreshed meanwhile survives.
	root, err := os.OpenRoot(f.path)
	if err != nil {
		return err
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return err
	}
	lifetime := time.Duration(maxLifetime) * time.Second
	for _, entry := range entries {
		if !ValidID(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if time.Since(info.ModTime()) < lifetime {
			continue
		}
		if err := f.removeIfExpired(root, entry.Name(), lifetime); err != nil {
			return err
		}
	}
	return nil
}

func (f *File) removeIfExpired(root *os.Root, name string, lifetime time.Duration) error {
	defer f.lock(name)()
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || time.Since(info.ModTime()) < lifetime {
		return nil
	}
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// CookieName returns the session cookie name. Secure (HTTPS-only) cookies use
// the __Host- prefix, which browsers accept only without a Domain attribute
// and with Path=/, so a sibling subdomain cannot toss in a session cookie.
func CookieName(base string, secure bool) string {
	if base == "" {
		base = "app_session"
	}
	if secure && !strings.HasPrefix(base, "__Host-") {
		return "__Host-" + base
	}
	return base
}
