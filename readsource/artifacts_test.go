package readsource

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

func TestArtifactReceiptStrictValidation(t *testing.T) {
	ctx := kernelscope.WithTenant(context.Background(), kernelscope.TenantID(1))
	who := contracts.ReadActor{UserID: 2}
	schema := contracts.ReadSourceSchema{SourceID: "test.source", DataSchema: contracts.DataSchema{ID: "test.record", Version: 1, Fields: []contracts.DataField{{Key: "name"}}}, MaxBatch: 10}
	identity, err := NewArtifactIdentity(ctx, who, schema, []string{"1"}, []string{"name"})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := SealArtifact(schema, 1, identity)
	if err != nil {
		t.Fatal(err)
	}
	var got ArtifactIdentity
	if err := DecodeArtifact(receipt, schema, 1, &got); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"policy", "schema", "source", "trailing", "unknown", "actor", "duplicate", "unknown root"} {
		t.Run(mutation, func(t *testing.T) {
			bad := receipt
			identity := got
			var v ArtifactIdentity
			switch mutation {
			case "policy":
				bad.PolicyVersion++
			case "schema":
				bad.SchemaVersion++
			case "source":
				bad.SourceID = "other"
			case "trailing":
				bad.Proof = append(append([]byte{}, bad.Proof...), []byte(` {}`)...)
			case "unknown":
				bad.Proof = []byte(`{"unknown":1}`)
			case "actor":
				identity.ActorID = 3
				bad, _ = SealArtifact(schema, 1, identity)
			case "duplicate":
				identity.Refs = []string{"1", "1"}
				bad, _ = SealArtifact(schema, 1, identity)
			case "unknown root":
				identity.Fields = []string{"secret"}
				bad, _ = SealArtifact(schema, 1, identity)
			}
			err := DecodeArtifact(bad, schema, 1, &v)
			if err == nil {
				err = v.Validate(ctx, who, schema)
			}
			if err == nil {
				t.Fatal("invalid access accepted")
			}
		})
	}
}
