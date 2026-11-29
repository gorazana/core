package http

import (
	"net/url"
	"testing"
)

func TestPaginationNumbersRangeAndSizes(t *testing.T) {
	query := url.Values{"q": {"ada"}, "page": {"9"}, "per_page": {"25"}}
	data := Pagination("/admin/users", query, 9, 25, 442, 10, 25, 50)
	if data.From != 201 || data.To != 225 || data.Total != 18 {
		t.Fatalf("range = %v–%v of %v pages", data.From, data.To, data.Total)
	}
	if !data.HasPrevious || data.PreviousURL == "" || data.Sizes[1] != (PageSize{Value: 25, Label: "25", Selected: true}) {
		t.Fatalf("previous link or sizes = %q %v", data.PreviousURL, data.Sizes)
	}
	var shown []int
	gaps := 0
	for _, link := range data.Pages {
		if link.Gap {
			gaps++
			continue
		}
		shown = append(shown, link.Number)
		if link.Current != (link.Number == 9) {
			t.Fatalf("page %d current = %t", link.Number, link.Current)
		}
	}
	if want := []int{1, 7, 8, 9, 10, 11, 18}; len(shown) != len(want) || gaps != 2 {
		t.Fatalf("pages = %v with %d gaps", shown, gaps)
	}
	hidden := data.Hidden
	if hidden["q"] != "ada" || hidden["page"] != "" || hidden["per_page"] != "" {
		t.Fatalf("page-size form would resend %v", hidden)
	}
	if last := Pagination("/x", nil, 3, 25, 0); last.From != 0 || last.Current != 1 || last.HasNext || last.PreviousURL != "" || last.NextURL != "" {
		t.Fatalf("empty pagination = %v", last)
	}
}

func TestLocalPathRejectsOtherOrigins(t *testing.T) {
	for _, value := range []string{"https://evil.example/", "//evil.example", "/\\evil", "relative", "/ok\r\nx"} {
		if got := LocalPath(value, "/fallback"); got != "/fallback" {
			t.Errorf("LocalPath(%q) = %q", value, got)
		}
	}
	if got := LocalPath("/admin/users?q=a&page=2", "/"); got != "/admin/users?q=a&page=2" {
		t.Fatalf("local path with query = %q", got)
	}
}

func TestNewNoticeGivesEveryNoticeItsOwnID(t *testing.T) {
	if NewNotice("", ToneSuccess) != nil {
		t.Fatal("an empty message must not produce a notice")
	}
	first := NewNotice("Saved.", "")
	second := NewNotice("Saved.", ToneSuccess)
	if first == nil || second == nil {
		t.Fatal("a message must produce a notice")
	}
	if first.Tone != ToneSuccess || first.Message != "Saved." {
		t.Fatalf("unexpected notice %+v", first)
	}
	if len(first.ID) != 16 || first.ID == second.ID {
		t.Fatalf("each notice needs its own id: %q %q", first.ID, second.ID)
	}
	if got := NewNotice("Careful.", "loud"); got.Tone != ToneSuccess {
		t.Fatalf("unknown tones fall back to success, got %q", got.Tone)
	}
	if got := NewNotice("Careful.", ToneWarning); got.Tone != ToneWarning {
		t.Fatalf("known tones are kept, got %q", got.Tone)
	}
}

func TestPageLinksRetainSelectedSize(t *testing.T) {
	data := Pagination("/records", url.Values{"q": {"search"}}, 1, 50, 120, PageSizeChoices...)
	if data.NextURL != "/records?page=2&per_page=50&q=search" || data.From != 1 || data.To != 50 || len(data.Sizes) != 4 {
		t.Fatalf("pager: %+v", data)
	}
}
