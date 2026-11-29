package http

import (
	"maps"
	"testing"
)

func TestSelectOwnerMessagesRetainsCoreAndAllPluralForms(t *testing.T) {
	input := map[string]string{"core.language": "Language", "localisation.edited_count.one": "One", "localisation.edited_count.other": "Many", "localisation.edited_count.few": "Few", "localisation.editor_title": "Title", "localisation.review_title": "Review"}
	got := selectOwnerMessages(input, "localisation", []string{"edited_count", "editor_title"})
	want := map[string]string{"core.language": "Language", "localisation.edited_count.one": "One", "localisation.edited_count.other": "Many", "localisation.edited_count.few": "Few", "localisation.editor_title": "Title"}
	if !maps.Equal(got, want) {
		t.Fatalf("selected messages = %v", got)
	}
	if input["localisation.review_title"] != "Review" {
		t.Fatal("mutated cached catalogue")
	}
}
