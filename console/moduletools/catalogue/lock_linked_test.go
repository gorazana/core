package catalogue

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkedLockKeepsCheckoutPathWithoutCopyProvenance(t *testing.T) {
	for _, from := range []string{"../checkout", "../../work/notes", filepath.Join(t.TempDir(), "different-directory-name")} {
		for _, group := range []string{"", "records"} {
			t.Run(from+"/"+group, func(t *testing.T) {
				entry, err := json.Marshal(LockedModule{Origin: "linked", Group: group, From: from})
				if err != nil {
					t.Fatal(err)
				}
				input := `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{"notes":` + string(entry) + `},"retired":{}}`
				lock, err := DecodeLock(strings.NewReader(input))
				if err != nil {
					t.Fatal(err)
				}
				if err := lock.Validate(); err != nil {
					t.Fatal(err)
				}
				if got := lock.Modules["notes"]; got.Origin != "linked" || got.From != from || got.Group != group || got.Version != "" || got.Files != nil || got.Source != (LockSource{}) {
					t.Fatalf("linked ownership was rewritten or acquired copy provenance: %#v", got)
				}
			})
		}
	}
}

func TestLinkedLockRejectsAmbiguousOrCopiedOwnership(t *testing.T) {
	for _, entry := range []string{
		`{"origin":"linked"}`, `{"origin":"linked","from":""}`, `{"origin":"linked","from":" ../notes"}`,
		`{"origin":"linked","from":"../notes/"}`, `{"origin":"linked","from":"../notes\n"}`,
		`{"origin":"linked","from":"../notes","version":"1.0.0"}`,
		`{"origin":"linked","from":"../notes","version":""}`,
		`{"origin":"linked","from":"../notes","files":{}}`,
		`{"origin":"linked","from":"../notes","files":null}`,
		`{"origin":"linked","from":"../notes","group":null}`,
		`{"origin":"linked","from":"../notes","source":{"url":"https://example.test/notes.git","ref":"main"}}`,
		`{"origin":"linked","from":"../notes","source":{}}`,
		`{"origin":"local","origin":"linked","from":"../notes"}`,
		`{"Origin":"linked","from":"../notes"}`, `{"origin":"linked","From":"../notes"}`,
		`{"origin":"linked","from":"../notes","extra":true}`,
	} {
		t.Run(entry, func(t *testing.T) {
			input := `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{"notes":` + entry + `},"retired":{}}`
			if _, err := DecodeLock(strings.NewReader(input)); err == nil {
				t.Fatal("invalid linked ownership accepted")
			}
		})
	}
	valid := `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{"notes":{"origin":"linked","from":"../notes"}},"retired":{}}`
	for _, input := range []string{valid + ` {}`, strings.Replace(valid, `"notes":{`, `"notes":{"origin":"local"},"notes":{`, 1)} {
		if _, err := DecodeLock(strings.NewReader(input)); err == nil {
			t.Fatal("ambiguous linked lock document accepted")
		}
	}
}
