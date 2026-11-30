package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/packagemanager"
	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"gopkg.in/yaml.v3"
)

func (c *console) buildCommands(root *cobra.Command) {
	build := command(root, "build", "build", "Build frontend assets and the server binary", "", []string{"build", "build server --os linux --arch amd64", "build native --mode local"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := c.buildPreflight(cmd)
		if err != nil {
			return err
		}
		if err = c.buildFrontend(cmd.Context(), dir); err != nil {
			return err
		}
		return c.buildServer(cmd.Context(), dir, runtime.GOOS, runtime.GOARCH)
	})
	build.PersistentFlags().String("dir", ".", "Application directory")
	server := command(build, "", "server", "Build a server binary for an operating system and architecture", "", []string{"build server", "build server --os windows --arch amd64"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := c.buildPreflight(cmd)
		if err != nil {
			return err
		}
		goos, _ := cmd.Flags().GetString("os")
		arch, _ := cmd.Flags().GetString("arch")
		return c.buildServer(cmd.Context(), dir, goos, arch)
	})
	server.Flags().String("os", runtime.GOOS, "Target operating system")
	server.Flags().String("arch", runtime.GOARCH, "Target architecture")
	command(build, "", "frontend", "Generate types, glyphs and production frontend assets", "", []string{"build frontend", "build frontend --dir ./store"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := c.buildPreflight(cmd)
		if err != nil {
			return err
		}
		return c.buildFrontend(cmd.Context(), dir)
	})
	native := command(build, "", "native", "Build an installed Wails desktop target", "", []string{"build native --mode local", "build native --os linux --mode client"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := applicationDir(cmd)
		if err != nil {
			return err
		}
		goos, _ := cmd.Flags().GetString("os")
		mode, _ := cmd.Flags().GetString("mode")
		if err = validateNativeBuild(goos, mode); err != nil {
			return err
		}
		if err = c.nativePreflight(cmd.Context(), dir); err != nil {
			return err
		}
		return c.buildNative(cmd.Context(), dir, goos, mode)
	})
	native.Flags().String("os", runtime.GOOS, "Desktop operating system (windows, darwin, linux)")
	native.Flags().String("mode", "local", "Runtime mode (local, client, remote-db, synced)")
	mobile := command(build, "", "mobile <platform>", "Inspect experimental mobile build support", "platform   android or ios", []string{"build mobile android", "build mobile ios"}, cobra.ExactArgs(1), func(cmd *cobra.Command, args []string) error {
		if args[0] != "android" && args[0] != "ios" {
			return fmt.Errorf("mobile platform must be android or ios")
		}
		dir, err := applicationDir(cmd)
		if err != nil {
			return err
		}
		fmt.Fprintln(c.out, "Experimental: Wails mobile targets are not yet supported for production.")
		if err = c.nativePreflight(cmd.Context(), dir); err != nil {
			return err
		}
		return fmt.Errorf("the installed native package does not publish a mobile build target yet")
	})
	mobile.ValidArgs = []string{"android", "ios"}
	command(build, "", "docker", "Build and export a Docker image from an application Dockerfile", "", []string{"build docker", "build docker --dir ./store"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := c.buildPreflight(cmd)
		if err != nil {
			return err
		}
		if _, err = os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
			return fmt.Errorf("no Dockerfile in the application; add one before running gorazana build docker")
		}
		if _, ok := systemProbeIn(cmd.Context(), dir)("docker", "info", "--format", "{{.ServerVersion}}"); !ok {
			return fmt.Errorf("Docker is unavailable; install Docker and start its daemon")
		}
		return c.buildDocker(cmd.Context(), dir)
	})
}

func (c *console) buildPreflight(cmd *cobra.Command) (string, error) {
	dir, err := applicationDir(cmd)
	if err != nil {
		return "", err
	}
	if err = c.doctorFor(cmd.Context(), dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (c *console) buildStep(ctx context.Context, dir, label string, env []string, argv ...string) error {
	return c.step(label, func() error {
		child := clioutput.CommandContext(ctx, argv[0], argv[1:]...)
		child.Dir = dir
		child.Env = append(child.Environ(), env...)
		if err := clioutput.Run(child); err != nil {
			return fmt.Errorf("%s failed: %w", label, err)
		}
		return nil
	})
}

var targetToken = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
var artifactName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
var dockerName = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)

// Native task commands interpolate this basename, so keep a restricted ASCII
// alphabet while accepting the case and dots used by scaffolded app names.
func safeArtifactName(name string) bool {
	return artifactName.MatchString(name) && module.CheckFilePath(name) == nil
}

func appBinaryName(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}
	name := filepath.Base(modfile.ModulePath(raw))
	if !safeArtifactName(name) || strings.EqualFold(name, "SHA256SUMS") {
		return "", fmt.Errorf("Go module basename %q is not a safe output name; use letters, digits, dots, underscores or hyphens, starting with a letter or digit, and avoid reserved filenames", name)
	}
	return name, nil
}

func (c *console) buildServer(ctx context.Context, dir, goos, arch string) error {
	if !targetToken.MatchString(goos) || !targetToken.MatchString(arch) {
		return fmt.Errorf("invalid GOOS/GOARCH")
	}
	platform := goos + "/" + arch
	targets, ok := systemProbeIn(ctx, dir)("go", "tool", "dist", "list")
	if !ok || !strings.Contains("\n"+targets+"\n", "\n"+platform+"\n") {
		return fmt.Errorf("unsupported Go build target %s; choose a target from go tool dist list", platform)
	}
	name, err := appBinaryName(dir)
	if err != nil {
		return err
	}
	if goos == "windows" {
		name += ".exe"
	}
	return c.publishBuild(dir, filepath.Join("server", goos+"-"+arch), func(stage string) error {
		env := []string{"GOOS=" + goos, "GOARCH=" + arch}
		if goos != runtime.GOOS || arch != runtime.GOARCH {
			env = append(env, "CGO_ENABLED=0")
		}
		return c.buildStep(ctx, dir, "Building server "+platform, env, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(stage, name), ".")
	})
}

func (c *console) buildFrontend(ctx context.Context, dir string) error {
	manager, err := appManager(dir)
	if err != nil {
		return err
	}
	dependencies := filepath.Join(dir, "node_modules")
	if info, err := os.Stat(dependencies); os.IsNotExist(err) {
		argv := managerArgv(manager, packagemanager.InstallArgs(manager)...)
		if err := c.buildStep(ctx, dir, "Installing frontend dependencies", nil, argv...); err != nil {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("inspect frontend dependencies: %w", err)
	} else if !info.IsDir() {
		return fmt.Errorf("frontend dependency path %s is not a directory", dependencies)
	}
	for _, script := range []string{"types", "glyphs", "build"} {
		if err = c.buildStep(ctx, dir, "Frontend "+script, nil, managerArgv(manager, "run", script)...); err != nil {
			return err
		}
	}
	return c.publishBuild(dir, "frontend", func(stage string) error { return copyArtifactTree(filepath.Join(dir, "public", "build"), stage) })
}

func validateNativeBuild(goos, mode string) error {
	switch goos {
	case "windows", "darwin", "linux":
	default:
		return fmt.Errorf("native OS must be windows, darwin or linux")
	}
	switch mode {
	case "local", "client", "remote-db", "synced":
		return nil
	}
	return fmt.Errorf("native mode must be local, client, remote-db or synced")
}

func (c *console) buildNative(ctx context.Context, dir, goos, mode string) error {
	// The generated Wails asset-preparation task executes host Go programs.
	// Cross-OS desktop packaging is not published by the native package.
	if goos != runtime.GOOS {
		return fmt.Errorf("native builds must run on the target operating system (%s); use a %s runner with Wails v3.0.0", goos, goos)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "build", "native", "config.yml"))
	if err != nil {
		return fmt.Errorf("native configuration missing: %w", err)
	}
	var config struct {
		Info struct {
			ProductName string `yaml:"productName"`
		} `yaml:"info"`
	}
	if err = yaml.Unmarshal(raw, &config); err != nil {
		return err
	}
	name := config.Info.ProductName + "-native"
	if !safeArtifactName(name) {
		return fmt.Errorf("invalid native product name in build/native/config.yml")
	}
	if err = c.runNativeTask(ctx, dir, "build"); err != nil {
		return err
	}
	source := filepath.Join(dir, "bin", name)
	if goos == "windows" {
		if _, err = os.Stat(source + ".exe"); err == nil {
			source += ".exe"
		}
		name += ".exe"
	}
	return c.publishBuild(dir, filepath.Join("native", goos, mode), func(stage string) error {
		if err := copyArtifact(source, filepath.Join(stage, name)); err != nil {
			return err
		}
		// One native binary supports all four modes. Keep mode selection in the
		// launcher, not in build flags or source-controlled credentials.
		if goos == "windows" {
			return os.WriteFile(filepath.Join(stage, "launch.cmd"), []byte("@echo off\r\nset NATIVE_MODE="+mode+"\r\n\"%~dp0"+name+"\" %*\r\n"), 0644)
		}
		launcher := "#!/bin/sh\nexport NATIVE_MODE=" + mode + "\nexec \"$(dirname \"$0\")/" + name + "\" \"$@\"\n"
		return os.WriteFile(filepath.Join(stage, "launch.sh"), []byte(launcher), 0755)
	})
}

func (c *console) buildDocker(ctx context.Context, dir string) error {
	name, err := appBinaryName(dir)
	if err != nil {
		return err
	}
	image, err := dockerImageName(name)
	if err != nil {
		return err
	}
	return c.publishBuild(dir, "docker", func(stage string) error {
		if err = c.buildStep(ctx, dir, "Building Docker image "+image, nil, "docker", "build", "--iidfile", filepath.Join(stage, "image-id.txt"), "--tag", image, "."); err != nil {
			return err
		}
		return c.buildStep(ctx, dir, "Exporting Docker image", nil, "docker", "image", "save", "-o", filepath.Join(stage, name+".tar"), image)
	})
}

func dockerImageName(name string) (string, error) {
	component := strings.ToLower(name)
	repository := "gorazana/" + component
	if !dockerName.MatchString(component) || len(repository) > 255 {
		return "", fmt.Errorf("module basename %q cannot form a Docker repository name; use letters or digits separated by one dot, one or two underscores, or hyphens, and keep gorazana/<name> within 255 characters", name)
	}
	return repository + ":local", nil
}

const buildMarker = ".gorazana-build"

// Stage the artifacts and replace only a previous CLI-owned output. A failed
// build does not destroy a previous successful build or unrelated user files.
func (c *console) publishBuild(dir, target string, produce func(string) error) error {
	dist := filepath.Join(dir, "dist")
	if err := ensureRealDir(dist); err != nil {
		return err
	}
	output := filepath.Join(dist, target)
	parent := filepath.Dir(output)
	rel, err := filepath.Rel(dist, parent)
	if err != nil {
		return err
	}
	if rel != "." {
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			dist = filepath.Join(dist, part)
			if err = ensureRealDir(dist); err != nil {
				return err
			}
		}
	}
	exists := false
	if info, err := os.Lstat(output); err == nil {
		exists = true
		if !info.IsDir() {
			return fmt.Errorf("refusing to replace non-directory %s", output)
		}
		marker := filepath.Join(output, buildMarker)
		st, err := os.Lstat(marker)
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace unmanaged output %s; move it first", output)
		}
		raw, err := os.ReadFile(marker)
		if err != nil || string(raw) != filepath.ToSlash(target)+"\n" {
			return fmt.Errorf("refusing to replace unmanaged output %s", output)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".gorazana-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = produce(stage); err != nil {
		return err
	}
	files, err := artifactChecksums(stage)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("build produced no artifacts")
	}
	var sums strings.Builder
	for _, file := range files {
		fmt.Fprintf(&sums, "%s  %s\n", file.checksum, file.name)
	}
	if err = os.WriteFile(filepath.Join(stage, "SHA256SUMS"), []byte(sums.String()), 0644); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, buildMarker), []byte(filepath.ToSlash(target)+"\n"), 0644); err != nil {
		return err
	}
	backup := ""
	if exists {
		backup, err = os.MkdirTemp(parent, ".gorazana-previous-")
		if err != nil {
			return err
		}
		if err = os.Remove(backup); err != nil {
			return err
		}
		if err = os.Rename(output, backup); err != nil {
			return err
		}
	}
	if err = os.Rename(stage, output); err != nil {
		if backup != "" {
			if restoreErr := os.Rename(backup, output); restoreErr != nil {
				return fmt.Errorf("publish failed: %v; recover previous build from %s: %w", err, backup, restoreErr)
			}
		}
		return err
	}
	if backup != "" {
		if err = os.RemoveAll(backup); err != nil {
			return fmt.Errorf("new build published; remove previous output %s: %w", backup, err)
		}
	}
	fmt.Fprintf(c.out, "Artifacts in %s\n", output)
	for _, file := range files {
		fmt.Fprintf(c.out, "  %-40s %12d B  SHA-256 %s\n", file.name, file.size, file.checksum)
	}
	fmt.Fprintln(c.out, "Checksums: SHA256SUMS")
	return nil
}

func ensureRealDir(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return os.Mkdir(path, 0755)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("output directory %s must not be a symlink or non-directory", path)
	}
	return nil
}

func copyArtifact(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("artifact %s is not a regular file", src)
	}
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func copyArtifactTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("artifact root %s is not a directory", src)
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.Mkdir(target, 0755)
		}
		return copyArtifact(path, target)
	})
}

type artifact struct {
	name, checksum string
	size           int64
}

func artifactChecksums(root string) ([]artifact, error) {
	var result []artifact
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("artifact %s is not a regular file", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.ContainsAny(rel, "\r\n") {
			return fmt.Errorf("invalid artifact filename")
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		hash := sha256.New()
		size, err := io.Copy(hash, file)
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		result = append(result, artifact{filepath.ToSlash(rel), hex.EncodeToString(hash.Sum(nil)), size})
		return nil
	})
	return result, err
}
