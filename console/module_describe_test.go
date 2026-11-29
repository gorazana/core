package console

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	goravelconsole "github.com/goravel/framework/console"
	"github.com/urfave/cli/v3"
	"github.com/gorazana/core/console/moduletools/catalogue"
)

func describeJSONTo(writer io.Writer) error {
	cmd := &cli.Command{
		Name: "describe", Writer: writer, Flags: []cli.Flag{&cli.BoolFlag{Name: "json"}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return writeModuleDescription(goravelconsole.NewCliContext(ctx, cmd, nil), []catalogue.Manifest{{Key: "alpha", Starter: ">=1.0.0"}})
		},
	}
	return cmd.Run(context.Background(), []string{"describe", "--json"})
}

func TestModuleDescribeJSONUsesPlainCommandWriter(t *testing.T) {
	var out bytes.Buffer
	if err := describeJSONTo(&out); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(out.Bytes()) || bytes.ContainsRune(out.Bytes(), '\x1b') {
		t.Fatalf("--json must write plain JSON to the command writer, got %q", out.String())
	}
	if !strings.Contains(out.String(), `">=1.0.0"`) {
		t.Fatal("release constraint should remain readable JSON text")
	}
}

type failedDescriptionWriter struct{ err error }

func (w failedDescriptionWriter) Write([]byte) (int, error) { return 0, w.err }

func TestModuleDescribeJSONReportsOutputFailure(t *testing.T) {
	want := errors.New("description writer failed")
	if err := describeJSONTo(failedDescriptionWriter{err: want}); !errors.Is(err, want) {
		t.Fatalf("output failure = %v, want %v", err, want)
	}
}
