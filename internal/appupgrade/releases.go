package appupgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/gorazana/core/internal/clioutput"
	gomodule "golang.org/x/mod/module"
)

// List releases outside the application: no installed graph, replacements,
// or Go workspace can change the candidate search or write the app's go.sum.
func (e goEnvironment) versions(ctx context.Context, modulePath string) ([]string, error) {
	if err := gomodule.CheckPath(modulePath); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "gorazana-release-list-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cmd := clioutput.CommandContext(ctx, "go", "list", "-m", "-versions", "-json", modulePath)
	cmd.Dir = dir
	e.child(cmd)
	cmd.Env = append(cmd.Env, "GO111MODULE=on", "GIT_TERMINAL_PROMPT=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("read release versions for %s: %w", modulePath, err)
	}
	var result struct {
		Path     string
		Versions []string
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Path != modulePath {
		return nil, fmt.Errorf("release lookup returned invalid identity for %s", modulePath)
	}
	return result.Versions, nil
}
