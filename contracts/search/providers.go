package search

import (
	"context"

	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/kernel/subject"
)

// Provider declares a named search callback and the record kinds it searches.
type Provider struct {
	Name       string
	Kinds      []string
	Permission string
	Search     func(ctx context.Context, q Query) ([]Hit, error)
}

// Query describes a text search and its result limit.
type Query struct {
	Text  string
	Limit int
}

// Hit identifies a matching record and its display details and score.
type Hit struct {
	Subject subject.Ref
	Label   string
	Detail  string
	Score   float64
}

// Providers declares search providers under their contributing module's name.
var Providers = extension.Define("core.search", extension.Options[Provider]{
	Key: func(p Provider) string { return p.Name },
})
