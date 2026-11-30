package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/console/supervise"
	"gopkg.in/yaml.v3"
)

const nativeTaskfile = "Taskfile.native.yml"
const nativeConfigFile = "build/native/config.yml"

type nativeManagerAdapter struct {
	taskfile, config string
}

func (c *console) runNativeTask(ctx context.Context, dir, task string) (err error) {
	if task != "build" && task != "dev" {
		return fmt.Errorf("unsupported native CLI task %q", task)
	}
	adapter, err := prepareNativeManager(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, adapter.close()) }()
	argv := []string{"wails3", "task", "--taskfile", filepath.Base(adapter.taskfile), task}
	if task == "dev" {
		return c.runProcesses(ctx, []supervise.Process{{Name: "native", Dir: dir, Command: argv}})
	}
	return c.buildStep(ctx, dir, "Building native target", nil, argv...)
}

// Wails v3.0.0 executes a --taskfile from that file's directory and disallows
// combining it with --dir. Sibling temporary files retain the app's cwd and
// relative paths without rewriting Native-owned Taskfile/configuration bytes.
func prepareNativeManager(dir string) (_ *nativeManagerAdapter, err error) {
	manager, err := appManager(dir)
	if err != nil {
		return nil, err
	}
	tasks, err := readNativeYAML(dir, nativeTaskfile)
	if err != nil {
		return nil, err
	}
	config, err := readNativeYAML(dir, nativeConfigFile)
	if err != nil {
		return nil, err
	}
	plan, err := nativeManagerContract(tasks, config)
	if err != nil {
		return nil, err
	}
	adapter := &nativeManagerAdapter{}
	defer func() {
		if err != nil {
			err = errors.Join(err, adapter.close())
		}
	}()
	if adapter.taskfile, err = reserveNativeFile(dir, ".gorazana-native-task-*.yml"); err != nil {
		return nil, err
	}
	if adapter.config, err = reserveNativeFile(dir, ".gorazana-native-config-*.yml"); err != nil {
		return nil, err
	}
	// Every shell token here is fixed by the CLI, including the two permitted
	// manager names and CreateTemp's ASCII basename. Windows npm/pnpm shims need
	// cmd.exe; the app path is carried separately as the subprocess directory.
	plan.frontend.Value = strings.Join(managerArgv(manager, "run", "build"), " ")
	plan.dev.Value = "wails3 dev -config " + filepath.Base(adapter.config)
	for i, execute := range plan.executes {
		task := []string{"build", "run"}[i]
		// refresh v1.1.4, pinned by Wails v3.0.0, accepts exact argv through
		// `command`. Avoid shell parsing for the nested task invocations.
		execute.key.Value = "command"
		*execute.value = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, arg := range []string{"wails3", "task", "--taskfile", filepath.Base(adapter.taskfile), task} {
			execute.value.Content = append(execute.value.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: arg})
		}
	}
	if err = writeNativeYAML(adapter.taskfile, tasks); err != nil {
		return nil, err
	}
	if err = writeNativeYAML(adapter.config, config); err != nil {
		return nil, err
	}
	return adapter, nil
}

func reserveNativeFile(dir, pattern string) (string, error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func (a *nativeManagerAdapter) close() error {
	var result error
	for _, path := range []string{a.taskfile, a.config} {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			result = errors.Join(result, fmt.Errorf("remove temporary native adapter %s: %w", path, err))
		}
	}
	return result
}

type nativeManagerPlan struct {
	frontend, dev *yaml.Node
	executes      []nativeCommandNode
}

type nativeCommandNode struct{ key, value *yaml.Node }

// Only adapt the published command graph. Extra descriptive metadata and
// unrelated tasks survive in the copy; custom execution graphs are refused
// with their exact field so no original task can silently bypass the manager.
func nativeManagerContract(taskDoc, configDoc *yaml.Node) (*nativeManagerPlan, error) {
	top, err := nativeFields(taskDoc.Content[0], nativeTaskfile, "root", "version", "tasks")
	if err != nil {
		return nil, err
	}
	if !nativeString(top["version"], "3") {
		return nil, nativeContractError(nativeTaskfile, "version", "the string '3'")
	}
	tasks, err := nativeFields(top["tasks"], nativeTaskfile, "tasks")
	if err != nil {
		return nil, err
	}
	config, err := nativeFields(configDoc.Content[0], nativeConfigFile, "root", "version", "info", "dev_mode")
	if err != nil {
		return nil, err
	}
	if !nativeString(config["version"], "3") {
		return nil, nativeContractError(nativeConfigFile, "version", "the string '3'")
	}
	info, err := nativeFields(config["info"], nativeConfigFile, "info")
	if err != nil {
		return nil, err
	}
	product := info["productName"]
	if product == nil || product.Kind != yaml.ScalarNode || product.Tag != "!!str" || !targetToken.MatchString(product.Value+"-native") {
		return nil, nativeContractError(nativeConfigFile, "info.productName", "an application name containing lowercase letters, digits, hyphens or underscores")
	}
	binary := product.Value + "-native"
	plan := &nativeManagerPlan{}
	for _, spec := range []struct {
		name string
		cmds []string
	}{
		{"native:assets", []string{"npm run build", "go run ./cmd/native-assets"}},
		{"build", []string{"mkdir -p bin", "go build -tags native,production -trimpath -buildvcs=false -o bin/" + binary + " ./cmd/native"}},
		{"run", []string{"./bin/" + binary}},
		{"dev", []string{"wails3 dev -config ./build/native/config.yml"}},
	} {
		path := "tasks." + spec.name
		fields := []string{"desc", "cmds"}
		if spec.name == "build" {
			fields = append(fields, "deps")
		}
		task, err := nativeFields(tasks[spec.name], nativeTaskfile, path, fields...)
		if err != nil {
			return nil, err
		}
		if spec.name == "build" && !nativeStrings(task["deps"], []string{"native:assets"}) {
			return nil, nativeContractError(nativeTaskfile, path+".deps", "[native:assets]")
		}
		cmds := task["cmds"]
		if !nativeStrings(cmds, spec.cmds) {
			return nil, nativeContractError(nativeTaskfile, path+".cmds", fmt.Sprintf("%q", spec.cmds))
		}
		if spec.name == "native:assets" {
			plan.frontend = cmds.Content[0]
		} else if spec.name == "dev" {
			plan.dev = cmds.Content[0]
		}
	}
	dev, err := nativeFields(config["dev_mode"], nativeConfigFile, "dev_mode", "root_path", "log_level", "debounce", "ignore", "executes")
	if err != nil {
		return nil, err
	}
	if !nativeString(dev["root_path"], ".") {
		return nil, nativeContractError(nativeConfigFile, "dev_mode.root_path", ". (the application root)")
	}
	executes := dev["executes"]
	if executes == nil || executes.Kind != yaml.SequenceNode || len(executes.Content) != 2 {
		return nil, nativeContractError(nativeConfigFile, "dev_mode.executes", "the published blocking build and primary run entries")
	}
	for i, task := range []string{"build", "run"} {
		path := fmt.Sprintf("dev_mode.executes[%d]", i)
		fields, err := nativeFields(executes.Content[i], nativeConfigFile, path, "cmd", "type")
		if err != nil {
			return nil, err
		}
		command := "wails3 task --taskfile Taskfile.native.yml " + task
		if !nativeString(fields["cmd"], command) || !nativeString(fields["type"], []string{"blocking", "primary"}[i]) {
			return nil, nativeContractError(nativeConfigFile, path, fmt.Sprintf("cmd: %q with type: %s", command, []string{"blocking", "primary"}[i]))
		}
		for j := 0; j < len(executes.Content[i].Content); j += 2 {
			key := executes.Content[i].Content[j]
			if key.Value == "cmd" {
				plan.executes = append(plan.executes, nativeCommandNode{key, fields["cmd"]})
			}
		}
	}
	return plan, nil
}

func nativeString(node *yaml.Node, want string) bool {
	return node != nil && node.Kind == yaml.ScalarNode && node.Tag == "!!str" && node.Value == want
}

func nativeStrings(node *yaml.Node, want []string) bool {
	if node == nil || node.Kind != yaml.SequenceNode || len(node.Content) != len(want) {
		return false
	}
	for i, value := range want {
		if !nativeString(node.Content[i], value) {
			return false
		}
	}
	return true
}

func nativeFields(node *yaml.Node, file, path string, allowed ...string) (map[string]*yaml.Node, error) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nativeContractError(file, path, "a YAML mapping")
	}
	fields := make(map[string]*yaml.Node)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if len(allowed) > 0 {
			found := false
			for _, field := range allowed {
				found = found || field == key
			}
			if !found {
				return nil, nativeContractError(file, path+"."+key, "no custom execution field (supported fields: "+strings.Join(allowed, ", ")+")")
			}
		}
		fields[key] = node.Content[i+1]
	}
	return fields, nil
}

func nativeContractError(file, field, expected string) error {
	return fmt.Errorf("cannot adapt %s: %s must be %s; restore this field from the installed Native template, then retry", file, field, expected)
}

func readNativeYAML(dir, path string) (*yaml.Node, error) {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var document, extra yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, nativeContractError(path, "root", "one YAML document")
	}
	if len(document.Content) != 1 {
		return nil, nativeContractError(path, "root", "one YAML mapping")
	}
	if err := validateNativeYAML(document.Content[0], path, "root"); err != nil {
		return nil, err
	}
	return &document, nil
}

func validateNativeYAML(node *yaml.Node, file, path string) error {
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return nativeContractError(file, path, "explicit YAML values without anchors or aliases")
	}
	if node.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
				return nativeContractError(file, path, "unique string keys without YAML merges")
			}
			seen[key.Value] = true
			if err := validateNativeYAML(node.Content[i+1], file, path+"."+key.Value); err != nil {
				return err
			}
		}
	} else {
		for i, child := range node.Content {
			if err := validateNativeYAML(child, file, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeNativeYAML(path string, document *yaml.Node) error {
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(document); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0600)
}
