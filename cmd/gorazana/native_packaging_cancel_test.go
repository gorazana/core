package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Use the real pinned Wails task runner and real go run, with only Native's
// compiler replaced by a controllable fixture. This proves process ownership,
// not that an operating-system package can be built on this host.
func TestNativePackagingRealTaskCancellation(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("process ownership is verified by the Linux and Windows packaging gates")
	}
	requireNativePackagingWails(t)
	root := nativePackagingFixture(t, "npm")
	files := map[string]string{
		"go.mod":                "module example.test/nativefixture\n\ngo 1.26.11\n\nrequire github.com/gorazana/native v0.0.0\nreplace github.com/gorazana/native => ./fixture-native\n",
		"fixture-native/go.mod": "module github.com/gorazana/native\n\ngo 1.26.11\n",
		"Taskfile.native.yml":   "version: '3'\ntasks:\n  package:" + runtime.GOOS + ":\n    env: {GOENV: 'off', GOTOOLCHAIN: local, GOOS: '', GOARCH: '', GOFLAGS: ''}\n    cmds:\n      - go run github.com/gorazana/native/cmd/native-package " + runtime.GOOS + "\n",
		"fixture-native/cmd/native-package/main.go": `package main
import("context";"encoding/json";"os";"os/exec";"time")
func main(){
 if len(os.Args)!=2{panic("missing fixed target")}
 path:=os.Getenv("GORAZANA_NATIVE_BUILD_REQUEST")
 data,err:=os.ReadFile(path);if err!=nil{panic(err)}
 var r struct { Target string; Output string ` + "`json:\"output_dir\"`" + ` }
 if err=json.Unmarshal(data,&r);err!=nil{panic(err)}
 if r.Target!=os.Args[1]{panic("request does not match fixed task")}
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 child:=exec.CommandContext(ctx,os.Getenv("GORAZANA_NATIVE_TEST_EXECUTABLE"),"-test.run=^TestNativePackagingControlledCompiler$")
 child.Env=append(os.Environ(),"GORAZANA_NATIVE_COMPILER_STAGE="+r.Output)
 child.Stdout,child.Stderr=os.Stdout,os.Stderr
 if err=child.Start();err!=nil{panic(err)}
 record:=map[string]any{"helper":os.Getpid(),"go":os.Getppid(),"compiler":child.Process.Pid,"request":path,"stage":r.Output}
 raw,err:=json.Marshal(record);if err!=nil{panic(err)}
 if err=os.WriteFile("fixture-processes.json",raw,0600);err!=nil{panic(err)}
 if err=child.Wait();err!=nil{os.Exit(23)}
}
`,
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GORAZANA_NATIVE_TEST_EXECUTABLE", os.Args[0])
	c := console{out: io.Discard, err: io.Discard}
	target := filepath.Join("native", runtime.GOOS, "client")
	if err := c.publishBuild(root, target, func(stage string) error {
		return os.WriteFile(filepath.Join(stage, "previous-package"), []byte("previous successful build"), 0644)
	}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "dist", target)
	before := nativeOutputSnapshot(t, output)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		done <- c.buildNative(ctx, root, runtime.GOOS, "client")
	}()
	defer func() {
		cancel()
		select {
		case <-returned:
		case <-time.After(12 * time.Second):
			t.Error("canceled packaging fixture did not return during test cleanup")
		}
	}()
	var processes struct {
		Helper, Go, Compiler int
		Request, Stage       string
	}
	deadline := time.NewTimer(40 * time.Second)
	defer deadline.Stop()
	for {
		_, readyErr := os.Stat(filepath.Join(root, "fixture-compiler-ready"))
		raw, recordErr := os.ReadFile(filepath.Join(root, "fixture-processes.json"))
		if readyErr == nil && recordErr == nil && json.Unmarshal(raw, &processes) == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("real task ended before compiler readiness: %v", err)
		case <-deadline.C:
			t.Fatal("real Wails → go run → Native helper → compiler never became ready")
		case <-time.After(10 * time.Millisecond):
		}
	}
	assertStopped := nativePackagingTrackProcesses(t, processes.Compiler, processes.Helper, processes.Go)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled real task reported success")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("real task process tree did not stop")
	}
	assertStopped()
	for _, path := range []string{processes.Request, processes.Stage} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("canceled task did not remove temporary %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "fixture-cleanup-before-stop")); !os.IsNotExist(err) {
		t.Errorf("request or staging disappeared while compiler was still running: %v", err)
	}
	if after := nativeOutputSnapshot(t, output); string(after) != string(before) {
		t.Fatal("canceled task changed previous published artifacts")
	}
}

func TestNativePackagingControlledCompiler(t *testing.T) {
	stage := os.Getenv("GORAZANA_NATIVE_COMPILER_STAGE")
	if stage == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(stage, "partial-package"), []byte("incomplete"), 0600); err != nil {
		panic(err)
	}
	if err := os.WriteFile("fixture-compiler-ready", []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
		panic(err)
	}
	for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); {
		_, requestErr := os.Stat(os.Getenv(nativeBuildRequestEnv))
		_, stageErr := os.Stat(stage)
		if requestErr != nil || stageErr != nil {
			_ = os.WriteFile("fixture-cleanup-before-stop", []byte("compiler survived temporary output cleanup"), 0600)
		}
		time.Sleep(5 * time.Millisecond)
	}
	os.Exit(24)
}

func requireNativePackagingWails(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("wails3")
	if err != nil {
		if os.Getenv("GORAZANA_REQUIRE_NATIVE_PACKAGING") == "1" {
			t.Fatal("Native packaging cancellation gate requires Wails v3.0.0 on PATH")
		}
		t.Skip("real task cancellation requires the pinned Wails v3.0.0 CLI")
	}
	data, err := exec.Command("go", "version", "-m", path).CombinedOutput()
	if err != nil || !pinnedWails(string(data)) {
		t.Fatalf("real task cancellation requires Wails v3.0.0: %v\n%s", err, strings.TrimSpace(string(data)))
	}
}
