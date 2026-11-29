package filesystem

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	contractsfilesystem "github.com/goravel/framework/contracts/filesystem"
)

// lazyStorage builds disks on first use in an unguarded map, as Goravel's
// Storage does.
type lazyStorage struct {
	contractsfilesystem.Storage
	disks map[string]contractsfilesystem.Driver
	built int
}

func (s *lazyStorage) Disk(name string) contractsfilesystem.Driver {
	if disk, ok := s.disks[name]; ok {
		return disk
	}
	s.built++
	s.disks[name] = &memoryDisk{}
	return s.disks[name]
}

// Run with -race: without the lock in From this is a reported data race,
// and in production a "concurrent map read and map write" that stops the
// process.
func TestDiskResolutionIsSerialised(t *testing.T) {
	storage := &lazyStorage{disks: map[string]contractsfilesystem.Driver{}}
	names := []string{"s3", "r2", "public", "local"}
	var callers sync.WaitGroup
	for i := range 256 {
		callers.Go(func() {
			if From(storage, names[i%len(names)]) == nil {
				t.Error("no disk")
			}
		})
	}
	callers.Wait()
	if storage.built != len(names) {
		t.Fatalf("built %d disks, want each of the %d built once", storage.built, len(names))
	}
}

// statusError is shaped like the SDK's response errors.
type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("https response error StatusCode: %d", int(e))
}
func (e statusError) HTTPStatusCode() int { return int(e) }

// memoryDisk stands in for goravel/s3: Delete answers nil whatever happened,
// as the driver does for a per-key refusal.
type memoryDisk struct {
	contractsfilesystem.Driver
	objects    map[string]string
	refuse     map[string]bool  // keys the service keeps
	headErrors map[string]error // keys whose lookup fails
	deleteErr  error
	batches    []int
	copies     [][2]string
	bound      context.Context
	unbindable bool
}

func (d *memoryDisk) Delete(files ...string) error {
	d.batches = append(d.batches, len(files))
	if d.deleteErr != nil {
		return d.deleteErr
	}
	for _, file := range files {
		if !d.refuse[file] {
			delete(d.objects, file)
		}
	}
	return nil
}

func (d *memoryDisk) MimeType(file string) (string, error) {
	if err := d.headErrors[file]; err != nil {
		return "", err
	}
	if _, ok := d.objects[file]; !ok {
		return "", fmt.Errorf("operation error S3: HeadObject, %w", statusError(404))
	}
	return "application/octet-stream", nil
}

func (d *memoryDisk) Copy(origin, target string) error {
	d.copies = append(d.copies, [2]string{origin, target})
	return nil
}

func (d *memoryDisk) WithContext(ctx context.Context) contractsfilesystem.Driver {
	if d.unbindable {
		return nil
	}
	return &memoryDisk{objects: d.objects, refuse: d.refuse, bound: ctx}
}

func TestObjectDiskDeleteConfirmsEveryKey(t *testing.T) {
	inner := &memoryDisk{objects: map[string]string{"a": "1", "kept": "2", "hidden": "3"}, refuse: map[string]bool{"kept": true},
		headErrors: map[string]error{"hidden": statusError(403)}}
	disk := objectDisk{Driver: inner, name: "r2"}

	// Gone, and never there: both are deleted.
	if err := disk.Delete("a", "never-there"); err != nil {
		t.Fatalf("deleting a present and an absent key: %v", err)
	}
	// The service kept one key and the lookup of another is refused.
	err := disk.Delete("kept", "hidden")
	if err == nil {
		t.Fatal("a refused delete was reported as success")
	}
	for _, want := range []string{`r2 disk: "kept" was not deleted`, `r2 disk: cannot confirm that "hidden" was deleted`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if !errors.Is(err, statusError(403)) {
		t.Errorf("the lookup error is not kept in %v", err)
	}
	// The driver's own error is returned as it is.
	inner.deleteErr = errors.New("network down")
	if err := disk.Delete("a"); !errors.Is(err, inner.deleteErr) {
		t.Errorf("driver error = %v", err)
	}
	if err := disk.Delete(); err != nil {
		t.Errorf("deleting nothing: %v", err)
	}
}

func TestObjectDiskDeleteBatchesByTheServiceLimit(t *testing.T) {
	inner := &memoryDisk{objects: map[string]string{}}
	keys := make([]string, 2*deleteBatch+1)
	for i := range keys {
		keys[i] = fmt.Sprintf("files/tenant-1/%d", i)
	}
	if err := (objectDisk{Driver: inner, name: "s3"}).Delete(keys...); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(inner.batches) != "[1000 1000 1]" {
		t.Fatalf("batches = %v", inner.batches)
	}
}

func TestObjectDiskEncodesTheCopySourceAndMoves(t *testing.T) {
	inner := &memoryDisk{objects: map[string]string{"in/a+b 50% é.csv": "x"}}
	disk := objectDisk{Driver: inner, name: "s3"}
	if err := disk.Move("in/a+b 50% é.csv", "in/processed/a+b 50% é.csv"); err != nil {
		t.Fatal(err)
	}
	want := [2]string{"in/a%2Bb%2050%25%20%C3%A9.csv", "in/processed/a+b 50% é.csv"}
	if len(inner.copies) != 1 || inner.copies[0] != want {
		t.Fatalf("copies = %q, want %q", inner.copies, want)
	}
	if _, still := inner.objects["in/a+b 50% é.csv"]; still {
		t.Fatal("the moved object was not deleted")
	}
	// A plain key is sent unchanged.
	if got := encodeCopySource("files/tenant-7/Ab-9_.~x"); got != "files/tenant-7/Ab-9_.~x" {
		t.Fatalf("plain key encoded as %q", got)
	}
	// A move whose source the service keeps is an error, not a success.
	inner.objects["kept"], inner.refuse = "x", map[string]bool{"kept": true}
	if err := disk.Move("kept", "elsewhere"); err == nil {
		t.Fatal("a move that left its source behind was reported as success")
	}
}

func TestObjectDiskRefusesDeleteDirectoryAndKeepsItsCorrectionsWithAContext(t *testing.T) {
	inner := &memoryDisk{objects: map[string]string{"dir/a": "1"}, refuse: map[string]bool{"dir/a": true}}
	disk := objectDisk{Driver: inner, name: "s3"}
	if err := disk.DeleteDirectory("dir"); err == nil || len(inner.batches) != 0 {
		t.Fatalf("DeleteDirectory = %v after %d driver deletes; want a refusal before any call", err, len(inner.batches))
	}
	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "request")
	bound, ok := disk.WithContext(ctx).(objectDisk)
	if !ok || bound.name != "s3" || bound.Driver.(*memoryDisk).bound != ctx {
		t.Fatalf("WithContext returned %#v", disk.WithContext(ctx))
	}
	if err := bound.Delete("dir/a"); err == nil {
		t.Fatal("the context-bound disk lost the delete confirmation")
	}
	if err := bound.DeleteDirectory("dir"); err == nil {
		t.Fatal("the context-bound disk lost the DeleteDirectory refusal")
	}
	// goravel/s3 returns nil when it cannot rebuild itself for a context.
	inner.unbindable = true
	if got, ok := disk.WithContext(ctx).(objectDisk); !ok || got.Driver != inner {
		t.Fatalf("an unbindable driver gave %#v, want the disk itself", disk.WithContext(ctx))
	}
}
