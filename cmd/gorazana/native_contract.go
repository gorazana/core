package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const nativeContractFile = "build/native/contract.json"
const nativeBuildRequestEnv = "GORAZANA_NATIVE_BUILD_REQUEST"
const nativeArtifactsFile = "artifacts.json"
const nativePackagingUpgrade = "gorazana add github.com/gorazana/native@latest"
const nativeJSONLimit = 64 << 10

type nativeBuildContract struct {
	Schema        int                `json:"schema"`
	Wails         string             `json:"wails"`
	Go            string             `json:"go"`
	Goravel       string             `json:"goravel"`
	Taskfile      string             `json:"taskfile"`
	RequestEnv    string             `json:"request_env"`
	ArtifactsFile string             `json:"artifacts_file"`
	Targets       []nativeCapability `json:"targets"`
}

type nativeCapability struct {
	Target        string   `json:"target"`
	Task          string   `json:"task"`
	Hosts         []string `json:"hosts"`
	Architectures []string `json:"architectures"`
	Modes         []string `json:"modes"`
	Formats       []string `json:"formats"`
	Destinations  []string `json:"destinations"`
	Experimental  bool     `json:"experimental"`
	Verification  string   `json:"verification"`
}

type nativeBuildRequest struct {
	Schema      int    `json:"schema"`
	Manager     string `json:"manager"`
	Target      string `json:"target"`
	Arch        string `json:"arch"`
	Mode        string `json:"mode"`
	Format      string `json:"format"`
	Destination string `json:"destination"`
	OutputDir   string `json:"output_dir"`
}

type nativeBuildResult struct {
	Schema       int                     `json:"schema"`
	Target       string                  `json:"target"`
	Arch         string                  `json:"arch"`
	Mode         string                  `json:"mode"`
	Destination  string                  `json:"destination"`
	Experimental bool                    `json:"experimental"`
	Artifacts    []nativePackageArtifact `json:"artifacts"`
}

type nativePackageArtifact struct {
	Path               string  `json:"path"`
	Format             string  `json:"format"`
	Signing            string  `json:"signing"`
	ApplicationSigning *string `json:"application_signing,omitempty"`
}

func readNativeContract(root string) (nativeBuildContract, error) {
	var contract nativeBuildContract
	if err := readNativeJSON(root, nativeContractFile, &contract); err != nil {
		return contract, fmt.Errorf("read Native packaging contract: %w; run %s to install the released packaging files", err, nativePackagingUpgrade)
	}
	if contract.Schema != 1 || contract.Wails != "v3.0.0" || contract.Go != "1.26.11" || contract.Goravel != "v1.18.0" || contract.Taskfile != "Taskfile.native.yml" || contract.RequestEnv != nativeBuildRequestEnv || contract.ArtifactsFile != nativeArtifactsFile {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return contract, fmt.Errorf("Native packaging requires schema 1, Go 1.26.11, Goravel v1.18.0, Wails v3.0.0 and the fixed request/task/result paths; restore %s from the installed package or run %s", nativeContractFile, nativePackagingUpgrade)
	}
	for _, capability := range contract.Targets {
		spec, ok := nativePackageTarget(capability.Target)
		if !ok || capability.Task != spec.task || capability.Experimental != spec.experimental || capability.Verification != "build" {
			return contract, fmt.Errorf("invalid Native capability %q; restore %s from the released Native package", capability.Target, nativeContractFile)
		}
		for _, set := range []struct {
			name    string
			values  []string
			allowed []string
		}{
			{"hosts", capability.Hosts, spec.hosts},
			{"architectures", capability.Architectures, spec.architectures},
			{"modes", capability.Modes, []string{"local", "client", "remote-db", "synced"}},
			{"formats", capability.Formats, []string{spec.format}},
			{"destinations", capability.Destinations, []string{spec.destination}},
		} {
			if !nativeCapabilitySet(set.values, set.allowed) {
				return contract, fmt.Errorf("invalid Native %s capability set for %s; restore %s from the released Native package", set.name, capability.Target, nativeContractFile)
			}
		}
	}
	return contract, nil
}

func (c nativeBuildContract) selectBuild(request nativeBuildRequest, hostOS, hostArch string) (nativeCapability, error) {
	if request.Schema != 1 || request.Manager != "npm" && request.Manager != "pnpm" {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return nativeCapability{}, fmt.Errorf("Native packaging requires a schema-1 request and the application's npm or pnpm manager")
	}
	spec, ok := nativePackageTarget(request.Target)
	if !ok || request.Format != spec.format || request.Destination != spec.destination {
		return nativeCapability{}, fmt.Errorf("invalid Native target, package format or destination")
	}
	host := hostOS + "/" + hostArch
	var advertised []string
	for _, capability := range c.Targets {
		if capability.Target != request.Target {
			continue
		}
		if slices.Contains(capability.Hosts, host) && slices.Contains(capability.Architectures, request.Arch) && slices.Contains(capability.Modes, request.Mode) && slices.Contains(capability.Formats, request.Format) && slices.Contains(capability.Destinations, request.Destination) && (spec.experimental || hostOS == request.Target && hostArch == request.Arch) {
			return capability, nil
		}
		advertised = append(advertised, fmt.Sprintf("hosts [%s], architectures [%s], modes [%s]", strings.Join(capability.Hosts, ", "), strings.Join(capability.Architectures, ", "), strings.Join(capability.Modes, ", ")))
	}
	if len(advertised) != 0 {
		return nativeCapability{}, fmt.Errorf("installed Native does not advertise %s/%s mode %s (%s/%s) on host %s; use one advertised combination (%s), or run %s after Native publishes that capability", request.Target, request.Arch, request.Mode, request.Format, request.Destination, host, strings.Join(advertised, "; "), nativePackagingUpgrade)
	}
	return nativeCapability{}, fmt.Errorf("installed Native does not advertise packaging for %s on %s; run %s after Native publishes a verified capability for this target", request.Target, host, nativePackagingUpgrade)
}

func readNativeArtifacts(stage string, request nativeBuildRequest) (nativeBuildResult, error) {
	var result nativeBuildResult
	if request.OutputDir != stage {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return result, fmt.Errorf("Native artifact staging does not match the request")
	}
	if err := readNativeJSON(stage, nativeArtifactsFile, &result); err != nil {
		return result, fmt.Errorf("read Native build result: %w", err)
	}
	spec, ok := nativePackageTarget(request.Target)
	if !ok || result.Schema != 1 || result.Target != request.Target || result.Arch != request.Arch || result.Mode != request.Mode || result.Destination != request.Destination || result.Experimental != spec.experimental || len(result.Artifacts) != 1 {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return result, fmt.Errorf("Native build result does not match the requested package identity or artifact count")
	}
	allowed := map[string]bool{nativeArtifactsFile: true}
	for _, artifact := range result.Artifacts {
		applicationSigningMatches := spec.applicationSigning == "" && artifact.ApplicationSigning == nil || spec.applicationSigning != "" && artifact.ApplicationSigning != nil && *artifact.ApplicationSigning == spec.applicationSigning
		if artifact.Format != request.Format || artifact.Format != spec.format || artifact.Signing != spec.signing || !applicationSigningMatches || !strings.HasSuffix(artifact.Path, spec.suffix) || allowed[artifact.Path] {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return result, fmt.Errorf("Native artifact has an unexpected format, signing status or path %q", artifact.Path)
		}
		if _, err := nativeRegularFile(stage, artifact.Path); err != nil {
			return result, fmt.Errorf("invalid Native artifact %q: %w", artifact.Path, err)
		}
		allowed[artifact.Path] = true
		for parent := path.Dir(artifact.Path); parent != "."; parent = path.Dir(parent) {
			allowed[parent] = true
		}
	}
	if err := filepath.WalkDir(stage, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(stage, name)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if !allowed[filepath.ToSlash(rel)] || entry.Type()&os.ModeSymlink != 0 {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native output contains an undeclared or unsafe entry %q", filepath.ToSlash(rel))
		}
		return nil
	}); err != nil {
		return result, err
	}
	return result, nil
}

type nativeTargetSpec struct {
	task, format, destination, suffix, signing, applicationSigning string
	hosts, architectures                                           []string
	experimental                                                   bool
}

func nativePackageTarget(target string) (nativeTargetSpec, bool) {
	spec := nativeTargetSpec{architectures: []string{"amd64", "arm64"}, signing: "unsigned", destination: "desktop"}
	switch target {
	case "linux", "darwin", "windows":
		spec.task = "package:" + target
		spec.hosts = []string{target + "/amd64", target + "/arm64"}
		switch target {
		case "linux":
			spec.format, spec.suffix = "deb", ".deb"
		case "darwin":
			spec.format, spec.suffix, spec.applicationSigning = "dmg", ".dmg", "ad-hoc"
		case "windows":
			spec.format, spec.suffix = "nsis", "-installer.exe"
		}
	case "android":
		spec.task, spec.format, spec.destination, spec.suffix, spec.signing = "mobile:android", "apk", "debug", "-debug.apk", "debug"
		spec.hosts = []string{"linux/amd64", "darwin/amd64", "darwin/arm64"}
		spec.experimental = true
	case "ios":
		spec.task, spec.format, spec.destination, spec.suffix, spec.applicationSigning = "mobile:ios", "app.zip", "simulator", ".app.zip", "ad-hoc"
		spec.hosts, spec.architectures, spec.experimental = []string{"darwin/arm64"}, []string{"arm64"}, true
	default:
		return nativeTargetSpec{}, false
	}
	return spec, true
}

func nativeCapabilitySet(values, allowed []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := make(map[string]bool)
	for _, value := range values {
		if seen[value] || !slices.Contains(allowed, value) {
			return false
		}
		seen[value] = true
	}
	return true
}

// Check each component with Lstat: a regular leaf is insufficient when one
// of its parent directories is a symlink outside the fresh staging tree.
func nativeRegularFile(root, relative string) (os.FileInfo, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || relative == "." || !fs.ValidPath(relative) || strings.ContainsAny(relative, "\\:\r\n\x00") {
		return nil, fmt.Errorf("expected an absolute clean root and a portable relative file path")
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return nil, fmt.Errorf("Native file root must be a real directory: %w", err)
	}
	if !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return nil, fmt.Errorf("Native file root must be a real directory, without symlinks")
	}
	current := root
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if i == len(parts)-1 {
			if !info.Mode().IsRegular() || info.Size() == 0 {
				//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
				return nil, fmt.Errorf("Native output must be a nonempty regular file")
			}
			return info, nil
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return nil, fmt.Errorf("Native file path contains a symlink or nondirectory")
		}
	}
	//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
	return nil, fmt.Errorf("Native output path is empty")
}

func readNativeJSON(root, relative string, value any) error {
	info, err := nativeRegularFile(root, relative)
	if err != nil {
		return err
	}
	if info.Size() > nativeJSONLimit {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native JSON exceeds 64 KiB")
	}
	file, err := os.Open(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, nativeJSONLimit+1))
	closeErr := file.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	if len(data) > nativeJSONLimit || !utf8.Valid(data) {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native JSON must be UTF-8 and at most 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := nativeJSONValue(decoder, reflect.TypeOf(value).Elem()); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
		return fmt.Errorf("Native JSON must contain exactly one object")
	}
	return json.Unmarshal(data, value)
}

// encoding/json accepts case-insensitive names, duplicates and null scalar
// fields. Validate the exact wire grammar first so none can change a build
// decision or hide a missing required field.
func nativeJSONValue(decoder *json.Decoder, expected reflect.Type) error {
	for expected.Kind() == reflect.Pointer {
		expected = expected.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch expected.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires an object")
		}
		fields := make(map[string]reflect.StructField)
		required := make(map[string]bool)
		for i := 0; i < expected.NumField(); i++ {
			field := expected.Field(i)
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			fields[name], required[name] = field, options != "omitempty"
		}
		seen := make(map[string]bool)
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			field, exists := fields[name]
			if !ok || !exists || seen[name] {
				//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
				return fmt.Errorf("Native JSON has an unknown or duplicate field %q", name)
			}
			seen[name] = true
			if err := nativeJSONValue(decoder, field.Type); err != nil {
				//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
				return fmt.Errorf("Native JSON field %q: %w", name, err)
			}
		}
		for name, needed := range required {
			if needed && !seen[name] {
				//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
				return fmt.Errorf("Native JSON is missing required field %q", name)
			}
		}
		_, err = decoder.Token()
		return err
	case reflect.Slice:
		if token != json.Delim('[') {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires an array")
		}
		for decoder.More() {
			if err := nativeJSONValue(decoder, expected.Elem()); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	case reflect.String:
		if _, ok := token.(string); !ok {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires a string")
		}
	case reflect.Bool:
		if _, ok := token.(bool); !ok {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires a boolean")
		}
	case reflect.Int:
		number, ok := token.(json.Number)
		if !ok {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires an integer")
		}
		if _, err := strconv.Atoi(string(number)); err != nil {
			//lint:ignore ST1005 Native is the package name; preserve the established diagnostic.
			return fmt.Errorf("Native JSON requires an in-range integer")
		}
	default:
		return fmt.Errorf("unsupported Native JSON value type")
	}
	return nil
}
