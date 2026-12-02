package readsource

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
)

// ArtifactIdentity is reusable validation infrastructure for providers. It is
// not interpreted by consumers; each provider owns the complete proof schema.
type ArtifactIdentity struct {
	TenantID uint     `json:"tenant_id"`
	ActorID  uint     `json:"actor_id"`
	Refs     []string `json:"refs"`
	Fields   []string `json:"fields"`
}

func NewArtifactIdentity(ctx context.Context, actor contracts.ReadActor, schema contracts.ReadSourceSchema, refs, fields []string) (ArtifactIdentity, error) {
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || uint(scope.Tenant) == 0 || actor.UserID == 0 {
		return ArtifactIdentity{}, contracts.ErrReadAccessDenied
	}
	identity := ArtifactIdentity{TenantID: uint(scope.Tenant), ActorID: actor.UserID, Refs: append([]string{}, refs...), Fields: append([]string{}, fields...)}
	if err := identity.Validate(ctx, actor, schema); err != nil {
		return ArtifactIdentity{}, err
	}
	return identity, nil
}

func (p ArtifactIdentity) Validate(ctx context.Context, actor contracts.ReadActor, schema contracts.ReadSourceSchema) error {
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || p.TenantID == 0 || p.TenantID != uint(scope.Tenant) || p.ActorID == 0 || p.ActorID != actor.UserID || len(p.Refs) == 0 || len(p.Refs) > schema.MaxBatch || p.Fields == nil {
		return contracts.ErrReadAccessDenied
	}
	seen := map[string]bool{}
	for _, ref := range p.Refs {
		if ref == "" || len(ref) > 1024 || seen[ref] {
			return contracts.ErrReadAccessDenied
		}
		seen[ref] = true
	}
	keys := map[string]bool{}
	for _, f := range schema.Fields {
		keys[f.Key] = true
	}
	seen = map[string]bool{}
	for _, field := range p.Fields {
		if !keys[field] || seen[field] {
			return contracts.ErrReadAccessDenied
		}
		seen[field] = true
	}
	return nil
}

func SealArtifact(schema contracts.ReadSourceSchema, policy int, proof any) (contracts.ReadArtifactAccess, error) {
	raw, err := json.Marshal(proof)
	return contracts.ReadArtifactAccess{SourceID: schema.SourceID, SchemaID: schema.ID, SchemaVersion: schema.Version, PolicyVersion: policy, Proof: raw}, err
}

// DecodeArtifact rejects every unknown envelope/proof version or field and
// trailing JSON. Providers must additionally validate their proof's semantics.
func DecodeArtifact(receipt contracts.ReadArtifactAccess, schema contracts.ReadSourceSchema, policy int, proof any) error {
	if receipt.SourceID != schema.SourceID || receipt.SchemaID != schema.ID || receipt.SchemaVersion != schema.Version || receipt.PolicyVersion != policy || len(receipt.Proof) == 0 || len(receipt.Proof) > 1<<20 {
		return contracts.ErrReadAccessDenied
	}
	d := json.NewDecoder(bytes.NewReader(receipt.Proof))
	d.DisallowUnknownFields()
	if err := d.Decode(proof); err != nil {
		return contracts.ErrReadAccessDenied
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return contracts.ErrReadAccessDenied
	}
	return nil
}
