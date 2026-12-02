// Package facades models a source-compatible v2 API for the package migration test.
package facades

import core "github.com/gorazana/core/facades"

var Config = core.Config
var Gate = core.Gate
var Orm = core.Orm
var Route = core.Route
var Schema = core.Schema

func Resolve[T any](key any) (T, error) { return core.Resolve[T](key) }
