package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func cliFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":       "module example.org/cli-fixture\n\ngo 1.26.11\n",
		"main.go":      "package main\nimport (\"fmt\";\"os\";\"time\")\nfunc main(){ if len(os.Args)>2 && os.Args[2]==\"list\" {fmt.Println(\"jobs:work\");return}; name:=\"server\";if len(os.Args)>2 && os.Args[2]==\"jobs:work\"{name=\"worker\"}; if err:=os.WriteFile(name+\".ready\",[]byte(\"ready\"),0644);err!=nil{panic(err)};for{time.Sleep(time.Second)}}\n",
		"package.json": "{\"private\":true,\"scripts\":{\"types\":\"node fixture.cjs types\",\"glyphs\":\"node fixture.cjs glyphs\",\"build\":\"node fixture.cjs build\",\"dev:vite\":\"node fixture.cjs vite\"}}",
		"fixture.cjs":  "const fs=require('node:fs');const name=process.argv[2];fs.writeFileSync(name+'.ready','ready');if(name==='build'){fs.mkdirSync('public/build',{recursive:true});fs.writeFileSync('public/build/manifest.json','{}')}if(name==='vite')setInterval(()=>{},1000);",
	}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "node_modules"), 0755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBuildRealFixture(t *testing.T) {
	dir := cliFixture(t)
	c := console{out: io.Discard, err: os.Stderr}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := c.buildServer(ctx, dir, runtime.GOOS, runtime.GOARCH); err != nil {
		t.Fatal(err)
	}
	if err := c.buildFrontend(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{filepath.Join("dist", "server", runtime.GOOS+"-"+runtime.GOARCH, executableName("cli-fixture")), filepath.Join("dist", "frontend", "manifest.json"), filepath.Join("dist", "frontend", "SHA256SUMS"), "types.ready", "glyphs.ready"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDevRealThreeProcessFixture(t *testing.T) {
	t.Setenv("APP_ENV", "local")
	dir := cliFixture(t)
	c := console{out: io.Discard, err: os.Stderr}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.develop(ctx, dir, "") }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		ready := true
		for _, name := range []string{"server", "vite", "worker"} {
			if _, err := os.Stat(filepath.Join(dir, name+".ready")); err != nil {
				ready = false
			}
		}
		if ready {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("dev stopped before all three processes started: %v", err)
		case <-ctx.Done():
			t.Fatal("dev startup timed out")
		case <-ticker.C:
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal(fmt.Errorf("development supervisor did not stop"))
	}
}
