// Package http models a source-compatible v2 API for the package migration test.
package http

import core "github.com/gorazana/core/http"

var ErrorResponse = core.ErrorResponse
var ForbiddenResponse = core.ForbiddenResponse
var NotFoundResponse = core.NotFoundResponse
var ErrUnauthenticated = core.ErrUnauthenticated
var Page = core.Page
var SecurityHeaders = core.SecurityHeaders
var WorkspaceFailure = core.WorkspaceFailure
var WorkspacePage = core.WorkspacePage

type ResponseOptions = core.ResponseOptions
type WorkspacePageOptions = core.WorkspacePageOptions
