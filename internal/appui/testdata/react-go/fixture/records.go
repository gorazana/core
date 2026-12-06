package describedmodule

import (
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	http "github.com/goravel/framework/contracts/http"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/uihttp"
)

const ListPath = "/described_fixture/records"

type Row struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

type ListQuery struct {
	Search string `json:"search"`
}

type ListState struct {
	Pagination     ui.Pagination `json:"pagination"`
	Sort           []ui.Sort     `json:"sort"`
	VisibleColumns []string      `json:"visibleColumns"`
}

type ListData struct {
	Rows  []Row     `json:"rows"`
	Query ListQuery `json:"query"`
	State ListState `json:"state"`
}

var sampleRows = [...]Row{
	{Key: "flora", Name: "Flora Lane", Category: "Operations"},
	{Key: "idris", Name: "Idris Reed", Category: "Support"},
	{Key: "sasha", Name: "Sasha Chen", Category: "Operations"},
}

func records(search string, requestedPage uint64) ListData {
	search = strings.TrimSpace(search)
	if characters := []rune(search); len(characters) > 100 {
		search = string(characters[:100])
	}
	rows := make([]Row, 0, len(sampleRows))
	needle := strings.ToLower(search)
	for _, row := range sampleRows {
		if strings.Contains(strings.ToLower(row.Name+" "+row.Category), needle) {
			rows = append(rows, row)
		}
	}

	length := len(rows)
	last := uint64(max(1, (length+pageSize-1)/pageSize))
	page := uint32(min(max(requestedPage, 1), last))
	start := int(page-1) * pageSize
	finish := min(start+pageSize, length)
	total := uint64(length)
	return ListData{
		Rows: rows[start:finish], Query: ListQuery{Search: search},
		State: ListState{
			Pagination: ui.Pagination{Mode: ui.PageNumberPaging, Limit: pageSize, Page: &page, Total: &total},
			Sort:       []ui.Sort{}, VisibleColumns: []string{"name", "category"},
		},
	}
}

func list(app foundation.Application) http.HandlerFunc {
	return func(ctx http.Context) http.Response {
		adapter, err := uihttp.Of(app)
		if err != nil {
			return corehttp.UnavailableResponse(ctx)
		}
		request := ctx.Request()
		page, _ := strconv.ParseUint(request.Query("page"), 10, 64)
		data := records(request.Query("q"), page)
		selected := uihttp.Selection{Page: ListPageID, Version: ui.CurrentSchema}
		if request.Query("format") == "data" {
			return adapter.Data(ctx, selected, data, ui.Controls{}, nil)
		}
		return adapter.Page(ctx, selected, data, ui.Controls{}, nil, &corehttp.Frame{Title: "Described fixture records"})
	}
}
