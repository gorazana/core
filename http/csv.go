package http

import (
	"bytes"
	"encoding/csv"
	"strings"
	"time"

	contractshttp "github.com/goravel/framework/contracts/http"

	coredomain "github.com/gorazana/core/domain"
)

// CSVResponse downloads rows as a formula-safe CSV file named
// <name>-<UTC date>.csv.
func CSVResponse(ctx contractshttp.Context, name string, rows [][]string) contractshttp.Response {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, value := range row {
			safe[i] = CSVSafe(value)
		}
		_ = writer.Write(safe)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return ErrorResponse(ctx, err)
	}
	ctx.Response().Header("Content-Disposition", `attachment; filename="`+name+`-`+time.Now().UTC().Format("2006-01-02")+`.csv"`)
	return ctx.Response().Data(contractshttp.StatusOK, "text/csv; charset=utf-8", buffer.Bytes())
}

// CSVSafe stops spreadsheet formula injection (core/domain.SpreadsheetSafe).
func CSVSafe(value string) string { return coredomain.SpreadsheetSafe(value) }

// ProjectCSVColumns preserves the requested order, excluding unknown or
// unauthorized keys and repeated columns. The caller supplies its authorized
// schema, not a client-provided schema. No matching columns fails closed.
func ProjectCSVColumns(rows [][]string, keys []string, requested string) [][]string {
	if len(requested) > 8192 || len(rows) == 0 {
		return nil
	}
	index := map[string]int{}
	for i, key := range keys {
		index[key] = i
	}
	chosen := []int{}
	seen := map[int]bool{}
	for _, key := range strings.Split(requested, ",") {
		if i, ok := index[key]; ok && !seen[i] {
			seen[i] = true
			chosen = append(chosen, i)
		}
	}
	if len(chosen) == 0 {
		return nil
	}
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		line := make([]string, 0, len(chosen))
		for _, i := range chosen {
			if i >= len(row) {
				return nil
			}
			line = append(line, row[i])
		}
		out = append(out, line)
	}
	return out
}
