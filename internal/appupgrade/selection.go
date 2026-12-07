package appupgrade

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gorazana/core/internal/clioutput"
	gomodule "golang.org/x/mod/module"
)

// selection evaluates application-owned configuration only. Its build uses
// private Go module files, and the binary runs in an isolated directory with
// the application's dotenv/config inputs, never its live storage or providers.
func (e goEnvironment) selection(ctx context.Context, root, app string) (map[string]string, error) {
	if err := gomodule.CheckImportPath(app); err != nil {
		return nil, err
	}
	// Compiling the application's real configuration may require an entire
	// cold Go dependency graph. Like the other build stages, compilation is
	// cancellable through the operation context, not an arbitrary short wall
	// clock deadline. Only the already-built configuration evaluator has a
	// separate execution bound.
	work, err := os.MkdirTemp("", "gorazana-upgrade-selection-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	for _, name := range []string{"go.mod", "go.sum", ".env"} {
		file, err := read(root, name)
		if err != nil {
			return nil, err
		}
		if file.data != nil {
			if err := os.WriteFile(filepath.Join(work, name), file.data, 0600); err != nil {
				return nil, err
			}
		}
	}
	// Preserve config-owned data files for conventional path-based reads.
	if err := os.CopyFS(filepath.Join(work, "config"), os.DirFS(filepath.Join(root, "config"))); err != nil {
		return nil, fmt.Errorf("stage application configuration: %w", err)
	}
	source := fmt.Sprintf(`package main
import (
 "encoding/json"
 "fmt"
 "os"
 appconfig %q
 "github.com/goravel/framework/foundation"
)
func main(){
 appconfig.Boot()
 value:=foundation.App.MakeConfig().Get("core.capabilities",map[string]any{})
 switch value.(type){
 case map[string]string,map[string]any:
 default:fmt.Fprintln(os.Stderr,"invalid core.capabilities selection");os.Exit(1)
 }
 if err:=json.NewEncoder(os.Stdout).Encode(value);err!=nil{os.Exit(1)}
}
`, app+"/config")
	reader := filepath.Join(work, "selection.go")
	if err := os.WriteFile(reader, []byte(source), 0600); err != nil {
		return nil, err
	}
	executable := filepath.Join(work, "selection.exe")
	cmd := clioutput.CommandContext(ctx, "go", "build", "-mod=readonly", "-modfile="+filepath.Join(work, "go.mod"), "-o", executable, reader)
	cmd.Dir = root
	e.child(cmd)
	cmd.Env = append(cmd.Env, e.pinnedToolchain())
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("configuration-only build cancelled: %w", ctx.Err())
		}
		return nil, fmt.Errorf("read application capability selection (configuration-only build): %w", err)
	}
	evaluate, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd = clioutput.CommandContext(evaluate, executable)
	cmd.Dir = work
	output, err := cmd.Output()
	if err != nil {
		if evaluate.Err() != nil {
			return nil, fmt.Errorf("configuration evaluation: %w", evaluate.Err())
		}
		return nil, fmt.Errorf("read application capability selection (configuration only): %w", err)
	}
	var result map[string]string
	if err := json.Unmarshal(output, &result); err != nil || result == nil {
		return nil, fmt.Errorf("invalid application core.capabilities selection")
	}
	return result, nil
}
