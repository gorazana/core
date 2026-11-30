package appinit

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/gorazana/core/internal/clioutput"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func captureCreate(t *testing.T, failAt string) (string, error) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "creation-output")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	old, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = file, file
	defer func() { os.Stdout, os.Stderr = old, oldErr }()
	app := filepath.Join(t.TempDir(), "myapp")
	var calls []string
	fake := fakeTools(t, app, &calls, failAt)
	err = create(Options{Dir: app, Version: "main"}, func(cmd *exec.Cmd) error {
		label := strings.Join(cmd.Args, " ")
		if strings.Contains(label, "artisan key:generate") {
			fmt.Fprintln(cmd.Stdout, "APP_KEY=private-generated-key")
			fmt.Fprintln(cmd.Stderr, "private-generated-key")
		} else {
			fmt.Fprintln(cmd.Stdout, "child stdout details: "+label)
			fmt.Fprintln(cmd.Stderr, "child stderr details: missing dependency")
		}
		return fake(cmd)
	})
	if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
		t.Fatal(seekErr)
	}
	output, readErr := io.ReadAll(file)
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(output), err
}

func TestCreateShowsProgressWithoutSubprocessNoise(t *testing.T) {
	output, err := captureCreate(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "child stdout") || strings.Contains(output, "child stderr") {
		t.Fatalf("successful setup exposed subprocess logs: %s", output)
	}
	if strings.Contains(output, "private-generated-key") {
		t.Fatalf("setup exposed the generated key: %s", output)
	}
	if !strings.Contains(strings.ToLower(output), "core") || !strings.Contains(strings.ToLower(output), "frontend") || strings.Count(output, "\n") > 12 {
		t.Fatalf("setup has no concise progress: %q", output)
	}
}

func TestCreateFailureIncludesCapturedDiagnostics(t *testing.T) {
	output, err := captureCreate(t, "npm run build")
	if err == nil || !strings.Contains(err.Error(), "npm run build") || !strings.Contains(err.Error(), "missing dependency") {
		t.Fatalf("setup failure has no actionable command diagnostics: %v", err)
	}
	if strings.Contains(output, "child stdout") || strings.Contains(output, "child stderr") {
		t.Fatalf("failure duplicated subprocess logs on progress output: %s", output)
	}
	if strings.Contains(output+err.Error(), "private-generated-key") {
		t.Fatal("a later failure exposed earlier key output")
	}
}

func TestCreateKeyFailureNeverExposesKeyOutput(t *testing.T) {
	output, err := captureCreate(t, "go run . artisan key:generate")
	if err == nil || !strings.Contains(err.Error(), "application key") {
		t.Fatalf("lost key generation failure: %v", err)
	}
	if strings.Contains(output+err.Error(), "private-generated-key") {
		t.Fatal("key failure exposed key output")
	}
}

func TestSetupStripsControlsFromLiveAndCapturedFailure(t *testing.T) {
	defer clioutput.Configure(nil)
	for _, level := range []int{0, 1} {
		var live bytes.Buffer
		clioutput.Configure(&clioutput.Settings{Out: &live, Err: &live, NoColor: true, Verbosity: level})
		err := runSetup(func(cmd *exec.Cmd) error {
			for _, part := range []string{"\x1b[3", "1mdependency", " unavailable\x1b[0", "m\n"} {
				fmt.Fprint(cmd.Stdout, part)
			}
			return errors.New("fixture")
		}, "Resolving", "", "go", "version")
		if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), "dependency unavailable") {
			t.Fatalf("%d error %v", level, err)
		}
		if strings.Contains(live.String(), "\x1b") || strings.Contains(live.String(), "dependency unavailable") != (level > 0) {
			t.Fatalf("%d live %q", level, live.String())
		}
	}
}
