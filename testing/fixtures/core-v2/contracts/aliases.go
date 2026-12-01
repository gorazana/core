// Package contracts models a source-compatible v2 API for the package migration test.
package contracts

import core "github.com/gorazana/core/contracts"

type PermissionDefinition = core.PermissionDefinition
type CurrentIdentity = core.CurrentIdentity
type PermissionChecker = core.PermissionChecker
type WorkspaceApp = core.WorkspaceApp
type WorkspaceRegistry = core.WorkspaceRegistry

const CurrentIdentityBinding = core.CurrentIdentityBinding
const PermissionCheckerBinding = core.PermissionCheckerBinding
const WorkspaceRegistryBinding = core.WorkspaceRegistryBinding
const WorkspaceActorsBinding = core.WorkspaceActorsBinding
