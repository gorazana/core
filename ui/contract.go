package ui

import "reflect"

func responseContract(data reflect.Type, models []ModelMetadata) string {
	type modelContract struct {
		ID                  ModelID
		Properties          []Property
		Read, Input, Values *shape
	}
	type contract struct {
		Data   shape
		Models []modelContract
	}
	dataShape, _ := describeShape(data, false, map[reflect.Type]bool{})
	value := contract{Data: dataShape, Models: make([]modelContract, 0, len(models))}
	for _, model := range models {
		entry := modelContract{ID: model.ID, Properties: model.Properties}
		for _, pair := range []struct {
			source reflect.Type
			target **shape
		}{{model.ReadType, &entry.Read}, {model.InputType, &entry.Input}, {model.ValuesType, &entry.Values}} {
			if pair.source != nil {
				described, _ := describeShape(pair.source, false, map[reflect.Type]bool{})
				*pair.target = &described
			}
		}
		value.Models = append(value.Models, entry)
	}
	return hashJSON(value)
}
