package appinit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/packagemanager"
)

// writeFrontendCI adds verification for the application's recorded frontend
// manager. Existing skeleton workflows and application workflows are retained.
func writeFrontendCI(root, declaration string) error {
	manager, lockfile := "npm", "package-lock.json"
	managerSetup := ""
	if declaration != "" {
		if err := packagemanager.ValidateDeclaration(declaration); err != nil {
			return err
		}
		manager, _, _ = strings.Cut(declaration, "@")
		if manager == "pnpm" {
			lockfile = "pnpm-lock.yaml"
		}
		// setup-node's pnpm cache asks pnpm for its store path, so install
		// the exact recorded manager before enabling that cache.
		managerSetup = `      - name: Set up Node for the package manager
        uses: actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020
        with:
          node-version: '22'
      - name: Install the recorded package manager
        run: npm install --global '` + declaration + `' --no-audit --no-fund
`
	}
	workflow := strings.NewReplacer(
		"@@MANAGER_SETUP@@", managerSetup,
		"@@MANAGER@@", manager,
		"@@LOCKFILE@@", lockfile,
		"@@INSTALL@@", strings.Join(append([]string{manager}, packagemanager.InstallArgs(manager)...), " "),
	).Replace(frontendCI)
	path := filepath.Join(root, ".github", "workflows", "gorazana.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create Gorazana workflow directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return fmt.Errorf("create Gorazana workflow without overwriting %s: %w", path, err)
	}
	_, writeErr := io.WriteString(file, workflow)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write Gorazana workflow: %w", err)
	}
	return nil
}

const frontendCI = `name: Gorazana verification

on:
  push:
  pull_request:

permissions:
  contents: read

env:
  GOPRIVATE: github.com/gorazana/*
  GH_TOKEN: ${{ secrets.GORAZANA_CI_TOKEN || secrets.GORAZANA_READ_TOKEN }}
  GIT_TERMINAL_PROMPT: '0'
  GOWORK: 'off'
  GOTOOLCHAIN: local
  APP_ENV: testing
  DB_CONNECTION: sqlite
  DB_DATABASE: storage/database.sqlite

jobs:
  verify:
    runs-on: ubuntu-24.04
    timeout-minutes: 25
    steps:
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262
        with:
          persist-credentials: false
      - name: Configure private module access
        if: env.GH_TOKEN != ''
        run: gh auth setup-git --hostname github.com
      - uses: actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff
        with:
          go-version: '1.26.11'
@@MANAGER_SETUP@@      - name: Set up Node and dependency cache
        uses: actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020
        with:
          node-version: '22'
          cache: @@MANAGER@@
          cache-dependency-path: @@LOCKFILE@@
      - name: Install frontend dependencies
        run: @@INSTALL@@
      - name: Build application tools
        run: |
          mkdir -p "$RUNNER_TEMP/gorazana-bin"
          go build -o "$RUNNER_TEMP/gorazana-bin/gorazana" github.com/gorazana/core/cmd/gorazana
          GOBIN="$RUNNER_TEMP/gorazana-bin" go install github.com/gzuidhof/tygo@v0.2.21
          echo "$RUNNER_TEMP/gorazana-bin" >> "$GITHUB_PATH"
      - name: Prepare application environment
        run: |
          cp .env.example .env
          mkdir -p storage
          gorazana artisan key:generate
      - name: Build application
        run: gorazana build
      - name: Test application
        run: go test ./...
`
