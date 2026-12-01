package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func nativePackagingFixture(t *testing.T, manager string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "application with spaces")
	if err := os.MkdirAll(filepath.Join(root, "build", "native"), 0755); err != nil {
		t.Fatal(err)
	}
	format := map[string]string{"linux": "deb", "darwin": "dmg", "windows": "nsis"}[runtime.GOOS]
	if format == "" {
		t.Skip("desktop packaging fixture requires Linux, macOS or Windows")
	}
	contract := strings.NewReplacer(`"linux"`, `"`+runtime.GOOS+`"`, `"package:linux"`, `"package:`+runtime.GOOS+`"`, `"linux/amd64"`, `"`+runtime.GOOS+`/`+runtime.GOARCH+`"`, `"amd64"`, `"`+runtime.GOARCH+`"`, `"deb"`, `"`+format+`"`).Replace(nativePackagingContractFixture)
	for name, data := range map[string]string{
		"go.mod":                     "module example.test/nativefixture\n\ngo 1.26.11\n",
		"package.json":               `{"packageManager":"` + manager + `@10.11.0"}`,
		"Taskfile.native.yml":        "version: '3'\n",
		"build/native/contract.json": contract,
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// This executable is the process-boundary fixture, not a claimed OS package
// builder. It validates the CLI's exact task/request and produces result bytes
// to exercise publication, rollback and request-file lifetime.
func nativePackagingTool(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source := `package main
import("encoding/json";"fmt";"os";"path/filepath";"runtime")
func main(){
 target,arch,task,destination,experimental:=runtime.GOOS,runtime.GOARCH,"package:"+runtime.GOOS,"desktop",false
 if os.Getenv("GORAZANA_NATIVE_FIXTURE_TARGET")=="android"{target,arch,task,destination,experimental="android","arm64","mobile:android","debug",true}
 if len(os.Args)!=5 || os.Args[1]!="task" || os.Args[2]!="--taskfile" || os.Args[3]!="Taskfile.native.yml" || os.Args[4]!=task { panic("incorrect fixed task arguments") }
 p:=os.Getenv("GORAZANA_NATIVE_BUILD_REQUEST")
 if !filepath.IsAbs(p){ panic("request path is not absolute") }
 raw,e:=os.ReadFile(p);if e!=nil{panic(e)}
 var r struct{Schema int; Manager,Target,Arch,Mode,Format,Destination string; OutputDir string ` + "`json:\"output_dir\"`" + `}
 if e=json.Unmarshal(raw,&r);e!=nil{panic(e)}
 if r.Schema!=1 || r.Target!=target || r.Arch!=arch || r.Mode!="client" || r.Destination!=destination {panic("incorrect request identity")}
 if r.Manager!="npm" && r.Manager!="pnpm"{panic("incorrect selected manager")}
 if !filepath.IsAbs(r.OutputDir) || filepath.Dir(p)==r.OutputDir{panic("request must be outside absolute staging")}
 entries,e:=os.ReadDir(r.OutputDir);if e!=nil || len(entries)!=0{panic("staging was not fresh and empty")}
 for _,k:=range []string{"GOOS","GOARCH","CGO_ENABLED","CC","CXX","CGO_CFLAGS","CGO_CPPFLAGS","CGO_CXXFLAGS","CGO_LDFLAGS","GOFLAGS"}{if os.Getenv(k)!=""{panic("inherited target state: "+k)}}
 if os.Getenv("GOENV")!="off" || os.Getenv("GOTOOLCHAIN")!="local" || os.Getenv("GOWORK")!="off" {panic("host Go environment was not isolated")}
 if e=os.WriteFile("request-observed.json",raw,0600);e!=nil{panic(e)}
 if e=os.WriteFile("request-path.txt",[]byte(p),0600);e!=nil{panic(e)}
 suffix,format,signing,appsign:=".deb","deb","unsigned",""
 if target=="darwin"{suffix,format,appsign=".dmg","dmg","ad-hoc"}
 if target=="windows"{suffix,format="-installer.exe","nsis"}
 if target=="android"{suffix,format,signing="-debug.apk","apk","debug"}
 if r.Format!=format{panic("wrong requested format")}
 name:="fixture"+suffix
 if e=os.WriteFile(filepath.Join(r.OutputDir,name),[]byte("fresh "+r.Manager+" package"),0644);e!=nil{panic(e)}
 mode:=os.Getenv("GORAZANA_NATIVE_FIXTURE_MODE")
 if mode=="failure"{fmt.Fprintln(os.Stderr,"native fixture compiler failed");os.Exit(23)}
 if mode=="extra"{if e=os.WriteFile(filepath.Join(r.OutputDir,"old.bin"),[]byte("stale"),0644);e!=nil{panic(e)}}
 result:=map[string]any{"schema":1,"target":r.Target,"arch":r.Arch,"mode":r.Mode,"destination":r.Destination,"experimental":experimental}
 artifact:=map[string]any{"path":name,"format":format,"signing":signing}
 if appsign!=""{artifact["application_signing"]=appsign}
 if mode=="wrong-identity"{result["mode"]="local"}
 result["artifacts"]=[]any{artifact}
 data,e:=json.Marshal(result);if e!=nil{panic(e)}
 if e=os.WriteFile(filepath.Join(r.OutputDir,"artifacts.json"),data,0644);e!=nil{panic(e)}
}
`
	file := filepath.Join(dir, "tool.go")
	if err := os.WriteFile(file, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "build", "-o", filepath.Join(dir, executableName("wails3")), file)
	command.Dir, command.Env = dir, append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile Native boundary fixture: %v\n%s", err, output)
	}
	return dir
}

func TestNativePackagingDispatcherPublishesOnlyVerifiedResult(t *testing.T) {
	toolDir := nativePackagingTool(t)
	t.Setenv("PATH", toolDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, manager := range []string{"npm", "pnpm"} {
		t.Run(manager, func(t *testing.T) {
			root := nativePackagingFixture(t, manager)
			for _, key := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "CC", "CXX", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS", "GOFLAGS", "GOENV"} {
				t.Setenv(key, "foreign-target-state")
			}
			var out bytes.Buffer
			c := console{out: &out, err: io.Discard}
			if err := c.buildNative(context.Background(), root, runtime.GOOS, "client"); err != nil {
				t.Fatalf("dispatch: %v", err)
			}
			raw, err := os.ReadFile(filepath.Join(root, "request-observed.json"))
			if err != nil {
				t.Fatal(err)
			}
			var request nativeBuildRequest
			if err = json.Unmarshal(raw, &request); err != nil || request.Manager != manager || request.Mode != "client" {
				t.Fatalf("request changed app selection: %+v, %v", request, err)
			}
			path, err := os.ReadFile(filepath.Join(root, "request-path.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(string(path)); !os.IsNotExist(err) {
				t.Fatalf("temporary request remains: %v", err)
			}
			output := filepath.Join(root, "dist", "native", runtime.GOOS, "client")
			manifest, err := os.ReadFile(filepath.Join(output, "SHA256SUMS"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(manifest)), "\n")
			if len(lines) != 2 {
				t.Fatalf("expected package + result checksums: %s", manifest)
			}
			for _, line := range lines {
				parts := strings.SplitN(line, "  ", 2)
				if len(parts) != 2 {
					t.Fatalf("malformed checksum %q", line)
				}
				data, err := os.ReadFile(filepath.Join(output, filepath.FromSlash(parts[1])))
				if err != nil {
					t.Fatal(err)
				}
				digest := sha256.Sum256(data)
				if parts[0] != hex.EncodeToString(digest[:]) {
					t.Fatalf("checksum differs for %s", parts[1])
				}
			}
			if !strings.Contains(out.String(), "SHA-256") {
				t.Fatalf("artifact summary missing: %s", &out)
			}
		})
	}
}

func TestNativePackagingFailurePreservesPublishedOutput(t *testing.T) {
	toolDir := nativePackagingTool(t)
	t.Setenv("PATH", toolDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, mode := range []string{"failure", "wrong-identity", "extra"} {
		t.Run(mode, func(t *testing.T) {
			root := nativePackagingFixture(t, "npm")
			c := console{out: io.Discard, err: io.Discard}
			if err := c.buildNative(context.Background(), root, runtime.GOOS, "client"); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(root, "dist", "native", runtime.GOOS, "client")
			before := nativeOutputSnapshot(t, output)
			t.Setenv("GORAZANA_NATIVE_FIXTURE_MODE", mode)
			if err := c.buildNative(context.Background(), root, runtime.GOOS, "client"); err == nil {
				t.Fatal("invalid or failed native build succeeded")
			}
			after := nativeOutputSnapshot(t, output)
			if string(before) != string(after) {
				t.Fatal("failed build modified previous published package")
			}
			matches, err := filepath.Glob(filepath.Join(root, ".gorazana-native-request-*"))
			if err != nil || len(matches) != 0 {
				t.Fatalf("request cleanup failed: %v %v", matches, err)
			}
			matches, err = filepath.Glob(filepath.Join(filepath.Dir(output), ".gorazana-build-*"))
			if err != nil || len(matches) != 0 {
				t.Fatalf("staging cleanup failed: %v %v", matches, err)
			}
		})
	}
}

func TestNativePackagingCanceledResultPreservesPublishedOutput(t *testing.T) {
	root := t.TempDir()
	c := console{out: io.Discard, err: io.Discard}
	target := filepath.Join("native", runtime.GOOS, "local")
	if err := c.publishBuild(root, target, func(stage string) error {
		return os.WriteFile(filepath.Join(stage, "package"), []byte("previous successful output"), 0644)
	}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "dist", target)
	before := nativeOutputSnapshot(t, output)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := c.publishBuildContext(ctx, root, target, func(stage string) error {
		if err := os.WriteFile(filepath.Join(stage, "package"), []byte("canceled replacement"), 0644); err != nil {
			return err
		}
		// A task can finish successfully at the same time as cancellation.
		// Its zero exit status must not publish a now-canceled result.
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled production was accepted: %v", err)
	}
	if after := nativeOutputSnapshot(t, output); string(after) != string(before) {
		t.Fatal("canceled production replaced previous published output")
	}
	stages, err := filepath.Glob(filepath.Join(filepath.Dir(output), ".gorazana-build-*"))
	if err != nil || len(stages) != 0 {
		t.Fatalf("canceled stage was retained: %v %v", stages, err)
	}
}

func TestNativePackagingDispatchesExperimentalAndroidPackage(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" || runtime.GOOS == "linux" && runtime.GOARCH != "amd64" {
		t.Skip("the Android recipe requires Linux amd64 or macOS")
	}
	toolDir := nativePackagingTool(t)
	t.Setenv("PATH", toolDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GORAZANA_NATIVE_FIXTURE_TARGET", "android")
	root := nativePackagingFixture(t, "pnpm")
	contract := strings.NewReplacer(
		`"linux"`, `"android"`, `"package:linux"`, `"mobile:android"`,
		`"linux/amd64"`, `"`+runtime.GOOS+`/`+runtime.GOARCH+`"`, `"amd64"`, `"arm64"`,
		`"deb"`, `"apk"`, `"desktop"`, `"debug"`, `"experimental":false`, `"experimental":true`,
	).Replace(nativePackagingContractFixture)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(nativeContractFile)), []byte(contract), 0644); err != nil {
		t.Fatal(err)
	}
	c := console{out: io.Discard, err: io.Discard}
	if err := c.buildNativePackage(context.Background(), root, "android", "arm64", "client"); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "dist", "mobile", "android", "client")
	raw, err := os.ReadFile(filepath.Join(output, nativeArtifactsFile))
	if err != nil {
		t.Fatal(err)
	}
	var result nativeBuildResult
	if err := json.Unmarshal(raw, &result); err != nil || !result.Experimental || result.Target != "android" || result.Destination != "debug" || len(result.Artifacts) != 1 || result.Artifacts[0].Signing != "debug" {
		t.Fatalf("mobile result lost its target or experimental signing status: %+v %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(output, "fixture-debug.apk")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "dist", "native")); !os.IsNotExist(err) {
		t.Fatalf("mobile artifacts were published into the desktop output: %v", err)
	}
}

func nativeOutputSnapshot(t *testing.T, root string) []byte {
	t.Helper()
	values := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		values[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNativePackagingProbeEnvironmentHasNoRequest(t *testing.T) {
	environment := nativePackagingEnvironment([]string{
		"PATH=/tools", "GORAZANA_NATIVE_BUILD_REQUEST=/stale/request.json",
		"GOENV=/persisted", "GOOS=android", "CC=cross-compiler", "GOPROXY=https://example.test/proxy",
	}, "")
	joined := strings.Join(environment, "\n")
	if strings.Contains(joined, "GORAZANA_NATIVE_BUILD_REQUEST=") || strings.Contains(joined, "GOOS=") || strings.Contains(joined, "CC=") {
		t.Fatalf("doctor inherited request or compiler state: %v", environment)
	}
	for _, value := range []string{"PATH=/tools", "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=https://example.test/proxy"} {
		if !strings.Contains("\n"+joined+"\n", "\n"+value+"\n") {
			t.Errorf("host probe environment lost %q: %v", value, environment)
		}
	}
}

func TestNativePackagingCommandArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"build", "mobile", "android", "--arch", "arm"}, "mobile architecture must be amd64 or arm64"},
		{[]string{"build", "mobile", "ios", "--arch", "amd64"}, "iOS simulator packages require arm64"},
		{[]string{"build", "mobile", "android", "--mode", "arbitrary"}, "native mode must be local, client, remote-db or synced"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			_, err := executeCLI(t, "", false, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid packaging arguments: %v; want %q", err, tc.want)
			}
		})
	}
	out, err := executeCLI(t, "", false, "help", "build", "mobile")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Build an experimental Android or iOS package", "--arch string", `(default "arm64")`, "--mode string", `(default "local")`} {
		if !strings.Contains(out, want) {
			t.Errorf("mobile help missing %q:\n%s", want, out)
		}
	}
}
