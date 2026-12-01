package describedmodule

import (
	"github.com/gorazana/core/ui"
	"github.com/gorazana/ui-react/contract"
)

const (
	ListPageID    ui.PageID     = Key + ".records.list"
	listRouteName ui.RouteName  = Key + ".records.list"
	resourceID    ui.ResourceID = Key + ".records"
	rowModel      ui.ModelID    = Key + ".records.row"
	queryModel    ui.ModelID    = Key + ".records.query"
	pageSize                    = 2
)

func message(key string) ui.Message { return ui.Message{Key: Key + ".records." + key} }

func (descriptor) UIDescriptions() ui.Module {
	key := ui.Binding{Model: rowModel, Property: "key"}
	search := ui.Binding{Model: queryModel, Property: "search"}
	column := func(id string) ui.Column {
		return ui.NewColumn(contract.TextColumn,
			ui.ColumnSpec{ID: ui.NodeID(id), Value: ui.Binding{Model: rowModel, Property: ui.PropertyID(id)}, Label: message(id)},
			contract.TextColumnOptions{},
		)
	}
	page := ui.DefinePage[ListData](ui.PageSpec{
		Page: ui.Page{
			ID: ListPageID, Resource: resourceID, RecordKey: &key,
			Kind: ui.ListKind, Title: message("title"), Layout: ui.WorkspaceLayout,
			List: &ui.ListPage{
				Rows: rowModel, Query: queryModel, Search: &search, Columns: []ui.Column{column("name"), column("category")},
				Paging: ui.PageNumberPaging, PageSize: pageSize,
				Empty: ui.EmptyState{Title: message("empty_title"), Description: message("empty_description")},
			},
		},
		Route: listRouteName, Policy: ui.Policy{Permission: ViewPermission},
	}, ui.ModelSlot{Model: rowModel, Slot: "rows", Cardinality: ui.ManyObjects},
		ui.ModelSlot{Model: queryModel, Slot: "query", Cardinality: ui.OneObject})

	return ui.Module{ID: Key, Version: version, Resources: []ui.Resource{{
		ID: resourceID, Owner: Key, Key: &key, Pages: []ui.PageDeclaration{page},
		Models: []ui.Model{
			ui.DefineReadModel[Row](rowModel,
				ui.Property{ID: "key", Kind: ui.StringValue},
				ui.Property{ID: "name", Kind: ui.StringValue},
				ui.Property{ID: "category", Kind: ui.StringValue}),
			ui.DefineInputModel[ListQuery, ListQuery](queryModel, ui.Property{ID: "search", Kind: ui.StringValue}),
		},
	}}}
}
