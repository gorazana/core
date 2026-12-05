package upgradepkg

import (
	"reflect"
	"strings"
	"testing"
)

func TestIntegrationReviewEmbeddedIntegrationFieldReferences(t *testing.T) {
	raw := []byte(`package sample
import m "github.com/gorazana/core/module"
type Box struct { m.OptionalProvider }
func use(p m.OptionalProvider) {
 box := Box{OptionalProvider:p}
 _ = box.OptionalProvider
 _ = box.EnabledWithBindings()
}
`)
	before := []Source{{"embedded.go", raw}}
	after, reports := integrationTestPlan(t, before)
	blocked := false
	for _, report := range reports {
		blocked = blocked || !report.Advisory
	}
	if blocked && reflect.DeepEqual(after, before) {
		return
	}
	if strings.Contains(string(after[0].Data), "OptionalProvider") {
		t.Fatalf("type rename left its implicit field references behind; reports=%#v\n%s", reports, after[0].Data)
	}
}

func TestIntegrationReviewEmbeddedIntegrationFieldCollision(t *testing.T) {
	assertIntegrationBlocked(t, `package sample
import m "github.com/gorazana/core/module"
type Box struct { m.OptionalProvider; Integration int }
`)
}

func TestIntegrationReviewGenericSpecializationNeedsManualProof(t *testing.T) {
	assertIntegrationBlocked(t, `package sample
import f "github.com/goravel/framework/contracts/foundation"
import m "github.com/gorazana/core/module"
type P[T any] struct{}
func(P[T])Register(f.Application){}
func(P[T])Boot(f.Application){}
func(P[T])EnabledWithBindings()[]T{return nil}
var _ m.OptionalProvider=P[string]{}
`)
}

func TestIntegrationReviewExplicitEmbeddedMethodNeedsManualProof(t *testing.T) {
	assertIntegrationBlocked(t, `package sample
import m "github.com/gorazana/core/module"
import f "github.com/goravel/framework/contracts/foundation"
type Contract interface {m.OptionalProvider; EnabledWithBindings()[]string}
type P struct{}
func(P)Register(f.Application){}
func(P)Boot(f.Application){}
func(P)EnabledWithBindings()[]string{return nil}
var _ Contract=P{}
`)
}
