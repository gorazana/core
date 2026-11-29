package http

import (
	"reflect"
	"testing"
)

func TestProjectCSVColumns(t *testing.T) {
	rows := [][]string{{"Name", "Email", "Role"}, {"Ada", "ada@example.test", "Member"}}
	keys := []string{"name", "email", "roles"}
	got := ProjectCSVColumns(rows, keys, "roles,person-birth_date,name,roles")
	want := [][]string{{"Role", "Name"}, {"Member", "Ada"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("projection: %v", got)
	}
	if got := ProjectCSVColumns(rows, keys, "person-birth_date"); got != nil {
		t.Fatalf("forged field: %v", got)
	}
}
