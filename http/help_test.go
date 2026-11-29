package http

import (
	"encoding/json"
	"testing"
)

func TestHelpTransportShapeIsCoreOwned(t *testing.T) {
	v := HelpChecklistView{Audience: "member", Tasks: []HelpTaskView{}, Guides: []HelpGuideView{}, Progress: []HelpProgressView{}}
	raw, e := json.Marshal(v)
	if e != nil || string(raw) != `{"audience":"member","tasks":[],"guides":[],"progress":[]}` {
		t.Fatalf("shape changed: %s %v", raw, e)
	}
	raw, e = json.Marshal(HelpProgressView{Kind: "guide", Key: "access.invite", State: "in_progress", Step: "open", UpdatedAt: "2026-11-12T00:00:00Z"})
	if e != nil || string(raw) != `{"kind":"guide","key":"access.invite","state":"in_progress","step":"open","updatedAt":"2026-11-12T00:00:00Z"}` {
		t.Fatalf("shape changed: %s %v", raw, e)
	}
}
