package moduleops

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// Toolchain runs the repository's own generation and verification commands.
// Tests inject a fake; the commands use Exec.
type Toolchain interface {
	Observe(ctx context.Context, root string) (map[string]catalogue.Registrations, error)
	// Types regenerates discovery, generated types and routes (npm run
	// types, which runs modules:sync first) and the glyph stylesheet from
	// the remaining artwork (npm run glyphs).
	Types(ctx context.Context, root string) error
	// Verify checks the changed tree; packages are extra Go package patterns
	// to vet (the module that was added or moved).
	Verify(ctx context.Context, root string, packages []string) error
	// Artisan runs "go run . artisan <args>" with the terminal's output, for
	// module:purge, migrate, tenant:migrate and db:seed. It compiles the
	// current tree, not the binary that started the command.
	Artisan(ctx context.Context, root string, args ...string) error
}

// Verification levels. Full is the plan's list (section 5); quick is for
// repeated local runs and is never what release CI uses.
const (
	VerifyFull  = "full"
	VerifyQuick = "quick"
)

// Exec is the real toolchain.
type Exec struct {
	Level    string    // VerifyFull (default) or VerifyQuick
	Progress io.Writer // step names; may be nil
	Stdin    io.Reader // the terminal, for Artisan
	Stdout   io.Writer
	Stderr   io.Writer
}

func (e Exec) step(ctx context.Context, root, name string, args ...string) error {
	if e.Progress != nil {
		fmt.Fprintf(e.Progress, "  … %s\n", strings.Join(append([]string{name}, args...), " "))
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = root
	ownGroup(cmd)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s failed: %w\n%s", name, strings.Join(args, " "), err, tail(output.String(), 60))
	}
	return nil
}

// tail keeps the last lines of a tool's output for the error message.
func tail(text string, lines int) string {
	parts := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(parts) > lines {
		parts = append([]string{"…"}, parts[len(parts)-lines:]...)
	}
	return strings.Join(parts, "\n")
}

func (Exec) Observe(ctx context.Context, root string) (map[string]catalogue.Registrations, error) {
	return catalogue.ObserveLive(ctx, root, nil)
}

func (e Exec) Types(ctx context.Context, root string) error {
	if err := e.step(ctx, root, "npm", "run", "types"); err != nil {
		return err
	}
	return e.step(ctx, root, "npm", "run", "glyphs")
}

func (e Exec) Verify(ctx context.Context, root string, packages []string) error {
	steps := [][]string{
		{"go", "build", "./..."},
		append([]string{"go", "vet", "./bootstrap/..."}, packages...),
	}
	if e.Level == VerifyQuick {
		steps = append(steps, []string{"npm", "run", "typecheck"})
	} else {
		// npm run build runs the TypeScript check itself; it is not run twice.
		steps = append(steps,
			[]string{"go", "test", "-count=1", "./tests/architecture/...", "./bootstrap/...", "./core/module/..."},
			[]string{"npm", "run", "lint"},
			[]string{"npm", "run", "build"},
		)
	}
	for _, step := range steps {
		if err := e.step(ctx, root, step[0], step[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func (e Exec) Artisan(ctx context.Context, root string, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", append([]string{"run", ".", "artisan"}, args...)...)
	cmd.Dir = root
	ownGroup(cmd)
	// Children never prompt (module:remove confirms in the parent and passes
	// --confirm): in their own process group a terminal read would stop
	// them, so standard input is empty unless a caller supplies one.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.Stdin, e.Stdout, e.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("artisan %s: %w", strings.Join(args, " "), err)
	}
	return nil
}
