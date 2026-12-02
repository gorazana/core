package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
)

func (c *console) buildNative(ctx context.Context, dir, goos, mode string) error {
	return c.buildNativePackage(ctx, dir, goos, runtime.GOARCH, mode)
}

func (c *console) buildNativePackage(ctx context.Context, dir, target, arch, mode string) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("resolve Native application directory: %w", err)
	}
	contract, err := readNativeContract(dir)
	if err != nil {
		return err
	}
	manager, err := appManager(dir)
	if err != nil {
		return err
	}
	spec, ok := nativePackageTarget(target)
	if !ok {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native package target must be linux, darwin, windows, android or ios")
	}
	request := nativeBuildRequest{Schema: 1, Manager: manager, Target: target, Arch: arch, Mode: mode, Format: spec.format, Destination: spec.destination}
	capability, err := contract.selectBuild(request, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	kind := "native"
	if spec.experimental {
		kind = "mobile"
	}
	return c.publishBuildContext(ctx, dir, filepath.Join(kind, target, mode), func(stage string) (err error) {
		request.OutputDir = stage
		file, err := os.CreateTemp(dir, ".gorazana-native-request-*.json")
		if err != nil {
			return fmt.Errorf("create Native build request: %w", err)
		}
		requestFile := file.Name()
		defer func() {
			if removeErr := os.Remove(requestFile); removeErr != nil && !os.IsNotExist(removeErr) {
				err = errors.Join(err, fmt.Errorf("remove temporary Native request %s: %w", requestFile, removeErr))
			}
		}()
		encodeErr := json.NewEncoder(file).Encode(request)
		syncErr, closeErr := file.Sync(), file.Close()
		if err = errors.Join(encodeErr, syncErr, closeErr); err != nil {
			return fmt.Errorf("write Native build request: %w", err)
		}
		return c.step("Packaging "+target+"/"+arch+" ("+mode+")", func() error {
			child := clioutput.CommandContext(ctx, "wails3", "task", "--taskfile", "Taskfile.native.yml", capability.Task)
			child.Dir = dir
			child.Env = nativePackagingEnvironment(os.Environ(), requestFile)
			if err := clioutput.Run(child); err != nil {
				//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
				return fmt.Errorf("Native %s packaging failed: %w", target, err)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			_, err := readNativeArtifacts(stage, request)
			return err
		})
	})
}

// The first process must also run on the host: Native can clear compiler state
// only after Wails' task runner has started `go run .../cmd/native-package`.
// Keep module/network preferences, but prevent process or persisted Go config
// from cross-compiling that host helper or selecting another workspace.
func nativePackagingEnvironment(inherited []string, requestFile string) []string {
	clear := map[string]bool{
		"GOOS": true, "GOARCH": true, "CGO_ENABLED": true, "CC": true, "CXX": true,
		"CGO_CFLAGS": true, "CGO_CPPFLAGS": true, "CGO_CXXFLAGS": true, "CGO_LDFLAGS": true,
		"GOFLAGS": true, "GOENV": true, "GOTOOLCHAIN": true, "GOWORK": true,
		nativeBuildRequestEnv: true,
	}
	environment := make([]string, 0, len(inherited)+4)
	for _, item := range inherited {
		key, _, ok := strings.Cut(item, "=")
		if ok && !clear[strings.ToUpper(key)] {
			environment = append(environment, item)
		}
	}
	environment = append(environment, "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if requestFile != "" {
		environment = append(environment, nativeBuildRequestEnv+"="+requestFile)
	}
	return environment
}
