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
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/urfave/cli/v3"
)

func describeJSONTo(writer io.Writer) error {
	cmd := &cli.Command{
		Name: "describe", Writer: writer, Flags: []cli.Flag{&cli.BoolFlag{Name: "json"}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return writeModuleDescription(goravelconsole.NewCliContext(ctx, cmd, nil), []manifest.Manifest{{Key: "alpha", Core: ">=1.0.0"}})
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

func TestModuleDescribeObservedReadsFinalizedRegistry(t *testing.T) {
	r := module.NewRegistry(module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"test"}`)))
	point := extension.Define("core.example", extension.Options[string]{Key: func(v string) string { return v }})
	point.Add(r.Registrar("core"), "core.z", "core.a")
	var out bytes.Buffer
	cmd := &cli.Command{Name: "describe", Writer: &out, Flags: []cli.Flag{&cli.BoolFlag{Name: "observed"}}, Action: func(ctx context.Context, c *cli.Command) error {
		return describeRegistry(goravelconsole.NewCliContext(ctx, c, nil), r)
	}}
	if err := cmd.Run(t.Context(), []string{"describe", "--observed"}); err == nil || out.Len() != 0 {
		t.Fatalf("unfinalized capture produced output: %s, %v", out.String(), err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Run(t.Context(), []string{"describe", "--observed"}); err != nil {
		t.Fatal(err)
	}
	var observations []module.Observation
	if err := json.Unmarshal(out.Bytes(), &observations); err != nil || len(observations) != 1 || observations[0].Module != "core" || strings.Join(observations[0].Points["core.example"], ",") != "core.z,core.a" {
		t.Fatalf("observed JSON = %s, %v", out.String(), err)
	}
}
