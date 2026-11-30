package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

func hashJSON(value any) string {
	data, _ := json.Marshal(value)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func BuildManifest(kitID, buildID string, types []TypeDefinition) (Manifest, error) {
	if !qualified(kitID) || buildID == "" {
		return Manifest{}, invalid("kit", "qualified identity and release are required")
	}
	m := Manifest{KitID: kitID, BuildID: buildID, SchemaVersions: []SchemaMajor{SchemaV1, SchemaV2}, Types: []TypeMetadata{}}
	seen := map[TypeRef]bool{}
	for _, definition := range types {
		if definition.definition == nil {
			return Manifest{}, invalid("kit", "zero type definition")
		}
		metadata := definition.Metadata()
		if !qualified(metadata.Ref.ID) || metadata.Ref.Version == 0 || seen[metadata.Ref] {
			return Manifest{}, invalid("kit", "invalid or duplicate type %q", metadata.Ref.ID)
		}
		seen[metadata.Ref] = true
		switch metadata.Family {
		case FieldFamily, ColumnFamily, FilterFamily, WidgetFamily, ActionFamily, PageFamily:
		default:
			return Manifest{}, invalid(metadata.Ref.ID, "unknown type family")
		}
		if definition.OptionsType() == nil || definition.OptionsType().Kind() != reflect.Struct {
			return Manifest{}, invalid(metadata.Ref.ID, "options must be a concrete struct")
		}
		shape, err := describeShape(definition.OptionsType(), true, map[reflect.Type]bool{})
		if err != nil {
			return Manifest{}, fmt.Errorf("%s: %w", metadata.Ref.ID, err)
		}
		metadata.OptionsContract = hashJSON(shape)
		if metadata.MinimumSchema != SchemaV1 && metadata.MinimumSchema != SchemaV2 {
			return Manifest{}, invalid(metadata.Ref.ID, "unsupported minimum schema")
		}
		if metadata.Secret && metadata.Family != FieldFamily {
			return Manifest{}, invalid(metadata.Ref.ID, "only fields can be input-only secrets")
		}
		if metadata.Family != ActionFamily {
			if metadata.Cardinality != OneObject && metadata.Cardinality != ManyObjects {
				return Manifest{}, invalid(metadata.Ref.ID, "data cardinality is required")
			}
		}
		if metadata.Family != PageFamily && len(metadata.ActionSlots) > 0 {
			return Manifest{}, invalid(metadata.Ref.ID, "named actions belong to workspace page types")
		}
		slots := map[string]bool{}
		for _, slot := range metadata.ActionSlots {
			if !qualified(slot.Name) || slots[slot.Name] || len(slot.Accepts) == 0 || slot.Scope != PageScope && slot.Scope != RecordScope {
				return Manifest{}, invalid(metadata.Ref.ID, "invalid action slot")
			}
			slots[slot.Name] = true
		}
		for _, kind := range metadata.Accepts {
			if !knownKind(kind) {
				return Manifest{}, invalid(metadata.Ref.ID, "unknown accepted value kind")
			}
		}
		sort.Slice(metadata.Accepts, func(i, j int) bool { return metadata.Accepts[i] < metadata.Accepts[j] })
		sort.Slice(metadata.ActionSlots, func(i, j int) bool { return metadata.ActionSlots[i].Name < metadata.ActionSlots[j].Name })
		for i := range metadata.ActionSlots {
			sortRefs(metadata.ActionSlots[i].Accepts)
		}
		m.Types = append(m.Types, metadata)
	}
	sort.Slice(m.Types, func(i, j int) bool { return lessRef(m.Types[i].Ref, m.Types[j].Ref) })
	m.ContractDigest = hashJSON(m)
	return m, nil
}
func lessRef(a, b TypeRef) bool {
	if a.ID == b.ID {
		return a.Version < b.Version
	}
	return a.ID < b.ID
}
func sortRefs(refs []TypeRef) {
	sort.Slice(refs, func(i, j int) bool { return lessRef(refs[i], refs[j]) })
}
func knownKind(kind ValueKind) bool {
	switch kind {
	case StringValue, BooleanValue, IntegerValue, DecimalValue, MoneyValue, DateValue, DateTimeValue, ReferenceValue, FileValue, DocumentValue:
		return true
	}
	return false
}

func cloneDefinition(definition TypeDefinition, metadata TypeMetadata) TypeDefinition {
	copy := *definition.definition
	copy.metadata = cloneTypeMetadata(metadata)
	return TypeDefinition{&copy}
}
