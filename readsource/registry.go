// Package readsource owns neutral provider discovery, independent of consumers.
package readsource

import (
	"fmt"
	"sort"
	"github.com/gorazana/core/contracts"
	"sync"
)

type Registry struct {
	mu      sync.RWMutex
	sources map[string]contracts.ReadSource
}

var _ contracts.ReadSourceRegistry = (*Registry)(nil)

func New() *Registry { return &Registry{sources: map[string]contracts.ReadSource{}} }
func (r *Registry) RegisterSource(source contracts.ReadSource) error {
	if source == nil {
		return fmt.Errorf("nil read source")
	}
	schema := source.Schema()
	if schema.SourceID == "" || schema.ID == "" || schema.Version < 1 || schema.Labels["en"] == "" {
		return fmt.Errorf("invalid read source schema %q", schema.SourceID)
	}
	if len(schema.Filters) > 0 {
		if _, ok := source.(contracts.SourceFilters); !ok {
			return fmt.Errorf("source %q declares filters without SourceFilters", schema.SourceID)
		}
	}
	_, media := source.(contracts.SourceMedia)
	if err := ValidateSchema(schema.DataSchema, media); err != nil {
		return fmt.Errorf("source %q: %w", schema.SourceID, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.sources[schema.SourceID]; ok {
		return fmt.Errorf("read source %q already registered", schema.SourceID)
	}
	r.sources[schema.SourceID] = source
	return nil
}
func (r *Registry) Sources() []contracts.ReadSource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]contracts.ReadSource, 0, len(r.sources))
	for _, s := range r.sources {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Schema().SourceID < out[j].Schema().SourceID })
	return out
}
func (r *Registry) Source(id string) (contracts.ReadSource, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	source, ok := r.sources[id]
	return source, ok
}
