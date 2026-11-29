package filesystem

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	contractsfilesystem "github.com/goravel/framework/contracts/filesystem"
	s3facades "github.com/goravel/s3/facades"

	"github.com/gorazana/core/facades"
)

// deleteBatch is the most keys S3 accepts in one batch delete.
const deleteBatch = 1000

// ObjectDisk builds an object-storage disk of config/filesystems.go ("s3",
// "r2"): the goravel/s3 driver behind the corrections of objectDisk. It is
// the disk's `via` callback, so it runs when the disk is first named.
//
// The driver refuses a disk without key, secret, region, bucket and url.
// endpointRequired adds the endpoint to that list: without one the SDK
// addresses an amazonaws.com host name, which is never right for a service
// that is not Amazon S3.
func ObjectDisk(name string, endpointRequired bool) (contractsfilesystem.Driver, error) {
	if endpointRequired && facades.Config().GetString("filesystems.disks."+name+".endpoint") == "" {
		return nil, fmt.Errorf("please set %s configuration first: its endpoint is empty", name)
	}
	driver, err := s3facades.S3(name)
	if err != nil {
		return nil, err
	}
	return objectDisk{Driver: driver, name: name}, nil
}

// objectDisk corrects four behaviours of goravel/s3 v1.18.0 (read from its
// source; docs/object-storage.md lists them). Every other call goes to the
// driver unchanged.
type objectDisk struct {
	contractsfilesystem.Driver
	name string
}

// WithContext keeps the corrections on the context-bound driver. The driver
// returns nil when it cannot rebuild itself; the disk then stays as it is.
func (d objectDisk) WithContext(ctx context.Context) contractsfilesystem.Driver {
	bound := d.Driver.WithContext(ctx)
	if bound == nil {
		return d
	}
	return objectDisk{Driver: bound, name: d.name}
}

// Delete reports a key the service did not delete. The driver sends a quiet
// batch delete and discards the answer, and S3 answers 200 even when it
// refused a key, so the driver returns nil while the object is still there.
// Each key is therefore looked up afterwards: not found means gone, found
// or unreadable is an error that names the key.
func (d objectDisk) Delete(files ...string) error {
	var failed []error
	for start := 0; start < len(files); start += deleteBatch {
		batch := files[start:min(start+deleteBatch, len(files))]
		if err := d.Driver.Delete(batch...); err != nil {
			return err
		}
		for _, file := range batch {
			// MimeType is a plain HeadObject that returns its error.
			switch _, err := d.Driver.MimeType(file); {
			case err == nil:
				failed = append(failed, fmt.Errorf("%s disk: %q was not deleted: the object is still there", d.name, file))
			case !notFound(err):
				failed = append(failed, fmt.Errorf("%s disk: cannot confirm that %q was deleted: %w", d.name, file, err))
			}
		}
	}
	return errors.Join(failed...)
}

// Copy URL-encodes the source key. The driver sends it as written, and S3
// decodes the copy source, so a key with '+', '%', a space or a non-ASCII
// letter would name another object or none.
func (d objectDisk) Copy(originFile, targetFile string) error {
	return d.Driver.Copy(encodeCopySource(originFile), targetFile)
}

// Move is the driver's copy-then-delete with both corrections.
func (d objectDisk) Move(oldFile, newFile string) error {
	if err := d.Copy(oldFile, newFile); err != nil {
		return err
	}
	return d.Delete(oldFile)
}

// DeleteDirectory is refused. The driver asks for the second page of a
// listing without the directory prefix, so on a directory with more than
// 1000 objects it deletes objects outside that directory, bucket-wide.
func (d objectDisk) DeleteDirectory(directory string) error {
	return fmt.Errorf("%s disk: deleting the directory %q is not supported: list its keys and delete those", d.name, directory)
}

// notFound reports an HTTP 404 answer anywhere in the error chain. The SDK's
// response errors expose their status; no SDK package is imported for it.
func notFound(err error) bool {
	var response interface{ HTTPStatusCode() int }
	return errors.As(err, &response) && response.HTTPStatusCode() == 404
}

// encodeCopySource percent-encodes every character of a key outside the
// unreserved set, keeping the "/" between its parts.
func encodeCopySource(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(url.QueryEscape(part), "+", "%20")
	}
	return strings.Join(parts, "/")
}
