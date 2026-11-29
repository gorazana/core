package http

import (
	"context"
	"fmt"
	"testing"
)

func TestRegisterPageFiltersBeforePagination(t *testing.T) {
	q := RegisterView{Columns: []RegisterColumn{RegisterText("person-first_name", "Given name"), RegisterDate("person-birth_date", "Date of birth")}, Params: map[string]string{"r_person-first_name": "Ada", "rf_person-birth_date": "1980-01-01"}, Sort: "person-first_name", Desc: true}
	type row struct {
		id         int
		name, date string
	}
	var rows []row
	for i := 0; i < 220; i++ {
		name := fmt.Sprintf("Ada %03d", i)
		if i%2 == 0 {
			name = "Other"
		}
		rows = append(rows, row{i, name, "1990-01-01"})
	}
	read := func(page, size int) ([]row, int, error) {
		a := min((page-1)*size, len(rows))
		b := min(a+size, len(rows))
		return rows[a:b], len(rows), nil
	}
	got, total, err := RegisterPage(context.Background(), q, 2, 25, read, func(r row) map[string]string {
		return map[string]string{"person-first_name": r.name, "person-birth_date": r.date}
	})
	if err != nil || total != 110 || len(got) != 25 || got[0].id != 169 {
		t.Fatalf("wrong global result %v %d %v", got, total, err)
	}
}

func TestRegisterFilteredPageClampsAndPreservesOrder(t *testing.T) {
	q := RegisterView{Columns: []RegisterColumn{RegisterText("name", "Name")}, Params: map[string]string{"r_name": "Ada"}}
	read := func(page, size int) ([]int, int, error) {
		start := min((page-1)*size, 230)
		end := min(start+size, 230)
		rows := make([]int, 0, end-start)
		for i := start; i < end; i++ {
			rows = append(rows, i)
		}
		return rows, 230, nil
	}
	values := func(i int) map[string]string {
		if i%2 == 0 {
			return map[string]string{"name": "Ada"}
		}
		return map[string]string{"name": "Other"}
	}
	for _, tc := range []struct{ page, first, count int }{{1, 0, 25}, {3, 100, 25}, {5, 200, 15}, {100, 200, 15}} {
		got, total, err := RegisterPage(context.Background(), q, tc.page, 25, read, values)
		if err != nil || total != 115 || len(got) != tc.count || got[0] != tc.first {
			t.Fatalf("page %d: %v %d %v", tc.page, got, total, err)
		}
	}
}
