// Package core is the Gorazana enterprise core for Goravel: the composition
// root, module registry, HTTP and tenancy-aware persistence foundations,
// contracts, module tooling and the shared UI kit. It holds no business or
// platform module; those are separate packages (gorazana/defender,
// gorazana/tenancy, gorazana/settings, ...).
package core

import "embed"

// ModulePath is this module's import path.
const ModulePath = "github.com/gorazana/core"

// Stubs are the application files the installer writes into a Goravel app.
//
//go:embed all:stubs
var Stubs embed.FS

// Resources are the core UI kit, language files and brand assets published
// into the application's core/resources.
//
//go:embed all:resources
var Resources embed.FS
