// Package module models a source-compatible v2 API for the package migration test.
package module

import core "github.com/gorazana/core/module"

type CatalogueMetadata = core.CatalogueMetadata
type Definition = core.Definition
type Module = core.Module

const CatalogueSeeds = core.CatalogueSeeds
const FeatureMigrations = core.FeatureMigrations

var Catalogues = core.Catalogues
var Migrations = core.Migrations
var Routes = core.Routes
var Seeders = core.Seeders
