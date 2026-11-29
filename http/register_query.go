package http

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	contractshttp "github.com/goravel/framework/contracts/http"
)

// RegisterColumn describes a column whose value has already been authorized
// by the owning module. Options constrain exact-value filters.
type RegisterColumn struct {
	Key     string           `json:"key"`
	Label   string           `json:"label"`
	Kind    string           `json:"kind"`
	Options []RegisterOption `json:"options,omitempty"`
}
type RegisterOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type RegisterView struct {
	Columns []RegisterColumn  `json:"columns"`
	Params  map[string]string `json:"params"`
	Sort    string            `json:"sort"`
	Desc    bool              `json:"desc"`
}

func RegisterText(key, label string) RegisterColumn {
	return RegisterColumn{Key: key, Label: label, Kind: "text"}
}
func RegisterDate(key, label string) RegisterColumn {
	return RegisterColumn{Key: key, Label: label, Kind: "date"}
}
func RegisterChoice(key, label string, options []RegisterOption) RegisterColumn {
	return RegisterColumn{Key: key, Label: label, Kind: "choice", Options: options}
}
func RegisterPersonColumns(ctx context.Context, keys []string) []RegisterColumn {
	out := []RegisterColumn{}
	for _, key := range keys {
		c := RegisterText("person-"+key, Text(ctx, "core.register_"+key, nil))
		if key == "birth_date" {
			c.Kind = "date"
		}
		out = append(out, c)
	}
	return out
}
func registerDate(value string) string {
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return ""
	}
	return value
}

// ReadRegister validates every incoming field against the permission-trimmed
// schema. Unknown or unavailable fields cannot change results, counts or sort.
func ReadRegister(ctx contractshttp.Context, columns []RegisterColumn) RegisterView {
	out := RegisterView{Columns: columns, Params: map[string]string{}}
	r := ctx.Request()
	for _, col := range columns {
		if col.Key == r.Query("r_sort") {
			out.Sort = col.Key
			out.Desc = r.Query("r_desc") == "1"
			out.Params["r_sort"] = col.Key
			if out.Desc {
				out.Params["r_desc"] = "1"
			}
		}
		if col.Kind == "date" {
			for _, prefix := range []string{"rf_", "rt_"} {
				key := prefix + col.Key
				if value := registerDate(r.Query(key)); value != "" {
					out.Params[key] = value
				}
			}
			continue
		}
		key := "r_" + col.Key
		value := strings.TrimSpace(r.Query(key))
		if utf8.RuneCountInString(value) > 100 {
			value = string([]rune(value)[:100])
		}
		if col.Kind == "choice" {
			valid := false
			for _, option := range col.Options {
				if option.Value == value {
					valid = true
					break
				}
			}
			if !valid {
				value = ""
			}
		}
		if value != "" {
			out.Params[key] = value
		}
	}
	return out
}
func (q RegisterView) Active() bool { return len(q.Params) > 0 }
func (q RegisterView) Query(base url.Values) url.Values {
	for key := range base {
		if strings.HasPrefix(key, "r_") || strings.HasPrefix(key, "rf_") || strings.HasPrefix(key, "rt_") {
			base.Del(key)
		}
	}
	for key, val := range q.Params {
		base.Set(key, val)
	}
	return base
}
func RegisterValues(native map[string]string, person map[string]string) map[string]string {
	for key, value := range person {
		native["person-"+key] = value
	}
	return native
}
func (q RegisterView) Matches(values map[string]string) bool {
	for _, col := range q.Columns {
		value := values[col.Key]
		if want := q.Params["r_"+col.Key]; want != "" {
			if col.Kind == "choice" {
				if value != want {
					return false
				}
			} else if !strings.Contains(strings.ToLower(value), strings.ToLower(want)) {
				return false
			}
		}
		if from := q.Params["rf_"+col.Key]; from != "" && (value == "" || value < from) {
			return false
		}
		if to := q.Params["rt_"+col.Key]; to != "" && (value == "" || value > to) {
			return false
		}
	}
	return true
}

// RegisterPage keeps the owning list's authorization and native filters.
// Extra cross-domain filters and sorting operate over bounded batches of
// authorized projections, before pagination. No other module's tables are
// joined and no page-local sorting masquerades as whole-register sorting.
func RegisterPage[T any](ctx context.Context, q RegisterView, page, size int, read func(int, int) ([]T, int, error), values func(T) map[string]string) ([]T, int, error) {
	if !q.Active() {
		return read(page, size)
	}
	if q.Sort == "" {
		return registerFilteredPage(ctx, q, page, size, read, values)
	}
	type entry struct {
		row T
		key string
	}
	matches := []entry{}
	const batch = 100
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		rows, total, err := read(n, batch)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			v := values(row)
			if q.Matches(v) {
				matches = append(matches, entry{row, strings.ToLower(v[q.Sort])})
			}
		}
		if len(rows) == 0 || n*batch >= total {
			break
		}
	}
	if q.Sort != "" {
		sort.SliceStable(matches, func(i, j int) bool {
			a, b := matches[i].key, matches[j].key
			if a == "" || b == "" {
				return a != "" && b == ""
			}
			if q.Desc {
				return a > b
			}
			return a < b
		})
	}
	total := len(matches)
	size = max(size, 1)
	page = min(max(page, 1), max(1, (total+size-1)/size))
	start := min((page-1)*size, total)
	end := min(start+size, total)
	out := make([]T, 0, end-start)
	for _, item := range matches[start:end] {
		out = append(out, item.row)
	}
	return out, total, nil
}

// Filtering without a custom sort preserves the source order and keeps only
// the requested page and the latest page in memory, even for large registers.
func registerFilteredPage[T any](ctx context.Context, q RegisterView, page, size int, read func(int, int) ([]T, int, error), values func(T) map[string]string) ([]T, int, error) {
	size = max(size, 1)
	page = max(page, 1)
	result := make([]T, 0, size)
	last := make([]T, 0, size)
	matched := 0
	const batch = 100
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		rows, total, err := read(n, batch)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			if !q.Matches(values(row)) {
				continue
			}
			current := matched/size + 1
			if matched%size == 0 {
				last = last[:0]
			}
			last = append(last, row)
			if current == page {
				result = append(result, row)
			}
			matched++
		}
		if len(rows) == 0 || n*batch >= total {
			break
		}
	}
	if page > max(1, (matched+size-1)/size) {
		result = last
	}
	return result, matched, nil
}
