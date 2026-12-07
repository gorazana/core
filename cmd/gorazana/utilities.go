package main

import (
	"context"
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/packagemanager"
	"github.com/spf13/cobra"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const cliPath = "github.com/gorazana/core/cmd/gorazana"

func (c *console) utilities(root *cobra.Command) {
	command(root, "self", "version", "Print the CLI, core and Goravel versions", "", []string{"version", "version --no-ansi"}, cobra.NoArgs, func(*cobra.Command, []string) error { fmt.Fprintln(c.out, c.title()); return nil })
	doctor := command(root, "self", "doctor", "Check build tools, module declarations and registration drift", "", []string{"doctor", "doctor --no-ansi"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error {
		dir, _ := cmd.Flags().GetString("dir")
		return c.doctorFor(cmd.Context(), dir)
	})
	doctor.Flags().String("dir", ".", "Application directory to inspect")
	update := command(root, "self", "self-update [version]", "Install the latest or selected Gorazana CLI", "version   Published semantic version or latest (default latest)", []string{"self-update", "self-update v0.6.0"}, cobra.MaximumNArgs(1), func(cmd *cobra.Command, args []string) error {
		target, _ := cmd.Flags().GetString("to")
		if len(args) == 1 {
			if cmd.Flags().Changed("to") {
				return fmt.Errorf("provide the version once")
			}
			target = args[0]
		}
		if target != "latest" && !semver.IsValid(target) {
			return fmt.Errorf("expected latest or a published version such as v0.6.0")
		}
		return c.step("Updating CLI", func() error {
			binary, err := installationTarget(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := os.Lstat(binary); err == nil {
				if _, err := installedVersion(binary); err != nil {
					return fmt.Errorf("refusing to replace %s: %w", binary, err)
				}
			} else if !os.IsNotExist(err) {
				return err
			}
			child := clioutput.CommandContext(cmd.Context(), "go", "install", cliPath+"@"+target)
			child.Env = append(os.Environ(), "GOBIN="+filepath.Dir(binary))
			if err := clioutput.Run(child); err != nil {
				return fmt.Errorf("go install %s@%s: %w", cliPath, target, err)
			}
			v, err := installedVersion(binary)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.out, "%s → %s (%s)\n", c.version, v, binary)
			return nil
		})
	})
	update.Flags().String("to", "latest", "Version to install")
	command(root, "self", "self-remove", "Remove the running Gorazana executable", "", []string{"self-remove", "self-remove --no-interaction"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error {
		path, err := os.Executable()
		if err != nil {
			return err
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		if _, err := installedVersion(path); err != nil {
			return err
		}
		if err := removeSelf(path); err != nil {
			return err
		}
		fmt.Fprintf(c.out, "Removal requested for %s. Run go env GOCACHE GOMODCACHE to locate the Go caches. To clear them, run go clean -cache for the build cache and go clean -modcache for the module cache.\n", path)
		return nil
	})
	command(root, "other", "list", "List commands by group", "", []string{"list", "list --no-ansi"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error { return root.Help() })
	cmd := command(root, "other", "completion <shell>", "Generate shell completion code", "shell   bash, zsh, fish or powershell", []string{"completion bash > gorazana.bash", "completion powershell > gorazana.ps1"}, cobra.ExactArgs(1), func(cmd *cobra.Command, args []string) error {
		switch args[0] {
		case "bash":
			return root.GenBashCompletionV2(c.out, true)
		case "zsh":
			return root.GenZshCompletion(c.out)
		case "fish":
			return root.GenFishCompletion(c.out, true)
		case "powershell":
			return root.GenPowerShellCompletionWithDesc(c.out)
		default:
			return fmt.Errorf("unsupported shell %q (bash, zsh, fish, powershell)", args[0])
		}
	})
	cmd.ValidArgs = []string{"bash", "zsh", "fish", "powershell"}
}

// Update a released binary in its own directory, including relocations. A
// development CLI installs into the Go toolchain's normal bin directory.
func installationTarget(ctx context.Context) (string, error) {
	name := "gorazana"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if version, err := installedVersion(path); err == nil && semver.IsValid(version) {
		if filepath.Base(path) != name {
			return "", fmt.Errorf("rename %s to %s before self-update", path, name)
		}
		return path, nil
	}
	data, err := clioutput.CommandContext(ctx, "go", "env", "GOBIN", "GOPATH").Output()
	if err != nil {
		return "", fmt.Errorf("locate Go installation directory: %w", err)
	}
	dir, gopath, _ := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if dir == "" {
		paths := filepath.SplitList(strings.TrimSpace(gopath))
		if len(paths) == 0 {
			return "", fmt.Errorf("go env returned no installation directory")
		}
		dir = filepath.Join(paths[0], "bin")
	}
	return filepath.Join(dir, name), nil
}

type probe func(name string, args ...string) (string, bool)

func systemProbe(ctx context.Context) probe {
	return systemProbeIn(ctx, "")
}

// The Go command selects a toolchain from its working directory. Probe in the
// same application directory that the subsequent build will use.
func systemProbeIn(ctx context.Context, dir string) probe {
	return func(name string, args ...string) (string, bool) {
		if len(args) == 0 {
			path, err := exec.LookPath(name)
			return path, err == nil
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		argv := append([]string{name}, args...)
		if name == "npm" || name == "pnpm" {
			argv = managerArgv(name, args...)
		}
		cmd := clioutput.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GH_PROMPT_DISABLED=1")
		data, err := cmd.Output()
		return strings.TrimSpace(string(data)), err == nil
	}
}
func (c *console) diagnose(run probe, goos string) error {
	return c.diagnoseFor(run, goos, "npm", false)
}

func (c *console) diagnoseFor(run probe, goos, manager string, native bool) error {
	failures := 0
	check := func(name, detail, fix string, ok bool) {
		if ok {
			fmt.Fprintf(c.out, "%s %-21s %s\n", c.style("✓", "2"), name, detail)
		} else {
			failures++
			fmt.Fprintf(c.out, "%s %-21s %s\n  Fix: %s\n", c.style("✗", "1"), name, detail, fix)
		}
	}
	goVersion, ok := run("go", "env", "GOVERSION")
	check("Go", goVersion, "Install Go 1.26.11 or newer and place its bin first on PATH.", ok && goenv.SupportedGo(goVersion))
	node, ok := run("node", "--version")
	check("Node.js", node, "Install Node.js 22 or newer and select it on PATH.", ok && packagemanager.SupportedNode(node, packagemanager.MinimumNode))
	pmVersion, ok := run(manager, "--version")
	pmFix := "Install npm with Node.js 22 or newer and add its installation directory to PATH."
	if manager == "pnpm" {
		pmFix = "Install pnpm for Node.js 22 or newer (corepack enable or npm install -g pnpm) and add it to PATH."
	}
	check(manager, pmVersion, pmFix, ok && pmVersion != "")
	if native {
		wailsPath, found := run("wails3")
		info, read := run("go", "version", "-m", wailsPath)
		check("Wails", "required v3.0.0", "Run go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0 and add its Go bin directory to PATH.", found && read && pinnedWails(info))
		if goos == "linux" {
			cgo, ok := run("go", "env", "CGO_ENABLED")
			check("CGO", cgo, "Enable CGO_ENABLED=1 and install a C compiler (build-essential on Debian/Ubuntu).", ok && cgo == "1")
			gtk, ok := run("pkg-config", "--modversion", "gtk4")
			check("GTK 4", gtk, "Install pkg-config and libgtk-4-dev (Debian/Ubuntu), or the GTK 4 development package for your distribution.", ok && gtk != "")
			webkit, ok := run("pkg-config", "--modversion", "webkitgtk-6.0")
			check("WebKitGTK 6", webkit, "Install pkg-config and libwebkitgtk-6.0-dev (Debian/Ubuntu), or the WebKitGTK 6 development package for your distribution.", ok && webkit != "")
		}
	}
	git, ok := run("git", "--version")
	check("Git", git, "Install Git and add git to PATH.", ok && git != "")
	tygo, ok := run("tygo")
	check("tygo", tygo, "Run go install github.com/gzuidhof/tygo@v0.2.21 and add its Go bin directory to PATH.", ok)
	private, ok := run("go", "env", "GOPRIVATE")
	privateDetail := private
	if !ok {
		privateDetail = "could not read Go environment"
	} else if private == "" {
		privateDetail = "unset (optional for public repositories)"
	}
	check("GOPRIVATE", privateDetail, "Run go env GOPRIVATE and resolve the reported Go environment error.", ok)
	next := strings.Trim(strings.TrimSpace(private), ",")
	if !module.MatchPrefixPatterns(next, "github.com/gorazana/core") {
		next = strings.Trim(next+",github.com/gorazana/*", ",")
	}
	_, ok = run("git", "ls-remote", "--exit-code", "https://github.com/gorazana/core.git", "HEAD")
	accessFix := fmt.Sprintf("Check network access to github.com and your Git proxy settings. If the repository is private, run go env -w GOPRIVATE=%q (or update the exported GOPRIVATE), then gh auth login --hostname github.com and gh auth setup-git --hostname github.com with repository read access. For private access without gh, use a Git HTTPS credential helper with a read-capable GitHub token.", next)
	check("Repository access", "github.com/gorazana/core", accessFix, ok)
	if goos == "windows" {
		result, ok := run("reg", "query", `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`, "/v", "AllowDevelopmentWithoutDevLicense")
		fields := strings.Fields(result)
		check("Windows Developer Mode", "local symbolic links", "Enable Developer Mode in Windows Settings > System > Advanced (or For developers).", ok && len(fields) > 0 && fields[len(fields)-1] == "0x1")
	}
	if failures != 0 {
		return fmt.Errorf("%d environment checks require attention", failures)
	}
	return nil
}

// Native is a Go-installed tool: require the actual Wails CLI command from
// the exact release, not another command or a locally replaced module.
func pinnedWails(info string) bool {
	var metadata strings.Builder
	for _, line := range strings.Split(info, "\n") {
		// go version -m indents BuildInfo.String's lines. Preserve trailing
		// tabs: a local replacement has an empty checksum column.
		metadata.WriteString(strings.TrimLeft(strings.TrimSuffix(line, "\r"), "\t "))
		metadata.WriteByte('\n')
	}
	parsed, err := debug.ParseBuildInfo(metadata.String())
	return err == nil && parsed.Path == "github.com/wailsapp/wails/v3/cmd/wails3" &&
		parsed.Main.Path == "github.com/wailsapp/wails/v3" && parsed.Main.Version == "v3.0.0" && parsed.Main.Replace == nil
}

func (c *console) doctorFor(ctx context.Context, dir string) error {
	if err := c.doctorToolsFor(ctx, dir); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(dir, "modules.lock.json")); os.IsNotExist(err) {
		return nil // Tool diagnosis also works outside an application.
	} else if err != nil {
		return err
	}
	if err := catalogue.Run(ctx, dir, []string{"module:check", "--all", "--stage=1"}, c.out); err != nil {
		return err
	}
	return reportObservedDrift(ctx, dir, c.out, catalogue.ObserveLive)
}

func (c *console) doctorToolsFor(ctx context.Context, dir string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if info, err := os.Stat(dir); err != nil {
		return fmt.Errorf("inspect application directory: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("application directory %s is not a directory", dir)
	}
	manager := "npm"
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
		var err error
		manager, err = appManager(dir)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	_, nativeErr := os.Stat(filepath.Join(dir, "Taskfile.native.yml"))
	if nativeErr != nil && !os.IsNotExist(nativeErr) {
		return nativeErr
	}
	return c.diagnoseFor(systemProbeIn(ctx, dir), runtime.GOOS, manager, nativeErr == nil)
}

func (c *console) nativePreflight(ctx context.Context, dir string) error {
	info, err := os.Stat(filepath.Join(dir, "Taskfile.native.yml"))
	if os.IsNotExist(err) || err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("native target is not installed; run gorazana add native")
	}
	if err != nil {
		return fmt.Errorf("read native taskfile: %w", err)
	}
	return c.doctorToolsFor(ctx, dir)
}

func installedVersion(path string) (string, error) {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read build identity for %s: %w", path, err)
	}
	if info.Path != cliPath || info.Main.Path != "github.com/gorazana/core" {
		return "", fmt.Errorf("%s is not the installed Gorazana CLI", path)
	}
	return info.Main.Version, nil
}
