package archtest

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractArchiveReleasesProducer(t *testing.T) {
	for _, test := range []struct {
		name    string
		path    string
		wantErr bool
	}{
		{name: "valid archive with trailing record padding", path: "nested/value.txt"},
		{name: "rejected path with unread archive data", path: "../escape.txt", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "revision")
			reader, completed := archiveProducer(t, paddedArchive(t, test.path))
			err := extractArchive(reader, dir)
			if test.wantErr {
				if err == nil || !strings.Contains(err.Error(), "unsafe archive path") {
					t.Fatalf("unsafe archive path was not rejected: %v", err)
				}
				if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); !os.IsNotExist(err) {
					t.Fatalf("rejected archive wrote outside the revision: %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				content, err := os.ReadFile(filepath.Join(dir, "nested", "value.txt"))
				if err != nil || string(content) != "historical source\n" {
					t.Fatalf("extracted content = %q, error = %v", content, err)
				}
			}
			select {
			case err := <-completed:
				if err != nil {
					t.Fatalf("archive producer could not finish writing: %v", err)
				}
			default:
				t.Fatal("extraction returned with the archive producer still blocked on unread output")
			}
		})
	}
}

func TestExtractArchiveReportsTrailerReadError(t *testing.T) {
	want := errors.New("archive transport failed after the tar terminator")
	reader := io.MultiReader(bytes.NewReader(paddedArchive(t, "value.txt")), archiveReadError{want})
	if err := extractArchive(reader, t.TempDir()); !errors.Is(err, want) {
		t.Fatalf("archive transport error = %v, want %v", err, want)
	}
}

func TestExtractArchivePreservesExtractionError(t *testing.T) {
	trailerErr := errors.New("archive transport failed after the rejected entry")
	reader := io.MultiReader(bytes.NewReader(paddedArchive(t, "../escape.txt")), archiveReadError{trailerErr})
	err := extractArchive(reader, filepath.Join(t.TempDir(), "revision"))
	if err == nil || !strings.Contains(err.Error(), "unsafe archive path") || errors.Is(err, trailerErr) {
		t.Fatalf("extraction error was lost: %v", err)
	}
}

func paddedArchive(t *testing.T, name string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	const content = "historical source\n"
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(writer, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	// Git pads its archive record beyond the two blocks marking tar EOF.
	return append(buffer.Bytes(), make([]byte, 8192)...)
}

func archiveProducer(t *testing.T, payload []byte) (io.Reader, <-chan error) {
	t.Helper()
	reader, writer := io.Pipe()
	completed := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_, err := writer.Write(payload)
		// Publish completion before closing the reader's source: observing EOF
		// must imply this result is ready, without a scheduling-dependent wait.
		completed <- err
		_ = writer.CloseWithError(err)
	}()
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
		<-exited
	})
	return reader, completed
}

type archiveReadError struct{ err error }

func (reader archiveReadError) Read([]byte) (int, error) { return 0, reader.err }
