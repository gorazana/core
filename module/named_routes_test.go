package module

import (
	"net/url"
	"strings"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
)

type routeTable struct {
	route.Route
	infos []contractshttp.Info
}

func (r *routeTable) GetRoutes() []contractshttp.Info { return r.infos }

func info(method, path, name string) contractshttp.Info {
	return contractshttp.Info{Method: method, Path: path, Name: name}
}

func TestNamedRoutesAreCollectedAndBuilt(t *testing.T) {
	r := New("core", "numbering")
	r.routeOwners["/numbering/sequences/{key}"] = "numbering"
	table := &routeTable{infos: []contractshttp.Info{
		info("GET|HEAD", "/numbering", "numbering.index"),
		info("GET|HEAD", "/numbering/sequences/{key}", "numbering.sequences.show"),
		info("POST", "/numbering/sequences/{key}", "numbering.sequences.update"),
		info("GET|HEAD", "/unnamed", ""),
	}}
	if err := r.collectNamedRoutes(table); err != nil {
		t.Fatal(err)
	}
	named := r.NamedRoutes()
	if len(named) != 3 || named[0].Name != "numbering.index" || named[1].Method != "GET" || named[2].Method != "POST" ||
		named[2].Owner != "numbering" || strings.Join(named[2].Params, ",") != "key" {
		t.Fatalf("named = %+v", named)
	}
	show, _ := r.NamedRoute("numbering.sequences.show")
	if got, err := show.Build(Params{"key": "a b/c"}, url.Values{"tab": {"recent"}}); err != nil || got != "/numbering/sequences/a%20b%2Fc?tab=recent" {
		t.Fatalf("build = %q %v", got, err)
	}
	if _, err := show.Build(nil, nil); err == nil {
		t.Fatal("missing parameter accepted")
	}
	if _, err := show.Build(Params{"key": "x", "id": "1"}, nil); err == nil {
		t.Fatal("unknown parameter accepted")
	}
}

func TestNamedRoutesRejectForeignOrInvalidNames(t *testing.T) {
	for label, infos := range map[string][]contractshttp.Info{
		"unknown owner":      {info("GET|HEAD", "/x", "billing.index")},
		"another's route":    {info("GET|HEAD", "/numbering", "core.numbering")},
		"single segment":     {info("GET|HEAD", "/numbering", "numbering")},
		"uppercase":          {info("GET|HEAD", "/numbering", "numbering.Index")},
		"duplicate":          {info("GET|HEAD", "/numbering", "numbering.index"), info("POST", "/numbering", "numbering.index")},
		"any method":         {info("ANY", "/numbering", "numbering.any")},
		"repeated parameter": {info("GET|HEAD", "/numbering/{id}/{id}", "numbering.show")},
		"quoted path":        {info("GET|HEAD", "/numbering/'x", "numbering.quoted")},
	} {
		r := New("core", "numbering")
		r.routeOwners["/numbering"] = "numbering"
		if err := r.collectNamedRoutes(&routeTable{infos: infos}); err == nil {
			t.Errorf("%s accepted", label)
		}
	}
}

func TestURLPanicsOnUnknownName(t *testing.T) {
	saved := current
	defer func() { current = saved }()
	current = New("core")
	current.named = map[string]NamedRoute{"core.home": {Name: "core.home", Owner: "core", Method: "GET", Path: "/", Params: []string{}}}
	if URL("core.home", nil) != "/" || URLWithQuery("core.home", nil, url.Values{"q": {"a&b"}}) != "/?q=a%26b" {
		t.Fatal("URL")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("unknown name did not panic")
		}
	}()
	URL("core.missing", nil)
}

func TestCoreNamedRoutesKeepTheirOwnerAndNamespace(t *testing.T) {
	r := New("core")
	r.routeOwners["/dashboard"] = "core"
	if err := r.collectNamedRoutes(&routeTable{infos: []contractshttp.Info{info("GET|HEAD", "/dashboard", "core.workspace.home")}}); err != nil {
		t.Fatal(err)
	}
	home, ok := r.NamedRoute("core.workspace.home")
	if !ok || home.Owner != "core" {
		t.Fatalf("core route = %+v", home)
	}
	if path, err := home.Build(nil, nil); err != nil || path != "/dashboard" {
		t.Fatalf("core path = %q, %v", path, err)
	}
}

func TestClientRouteMetadataRequiresOwnershipAndCopiesParameters(t *testing.T) {
	r := New("core", "help")
	r.UIRoutes("core", UIRoute{Key: "search.page", Name: "core.workspace.search.index", Optional: true})
	r.UIRoutes("help", UIRoute{Key: "help.guide"})
	if err := r.collectNamedRoutes(&routeTable{infos: []contractshttp.Info{info("GET|HEAD", "/api/help/guides/{key}", "help.guide")}}); err != nil {
		t.Fatal(err)
	}
	first := r.ClientRoutes()
	if len(first) != 1 || first["help.guide"].Owner != "help" {
		t.Fatalf("exposed routes = %+v", first)
	}
	first["help.guide"].Params[0] = "wrong"
	delete(first, "help.guide")
	if got := r.ClientRoutes()["help.guide"].Params[0]; got != "key" {
		t.Fatalf("metadata mutation reached registry: %s", got)
	}
	for _, link := range []UIRoute{{Key: "help.login", Name: "core.workspace.home"}, {Key: "help.missing"}, {Key: "bad/key", Name: "help.guide"}} {
		r := New("core", "help")
		r.UIRoutes("help", link)
		if err := r.collectNamedRoutes(&routeTable{infos: []contractshttp.Info{info("GET|HEAD", "/dashboard", "core.workspace.home"), info("GET|HEAD", "/api/help/guides/{key}", "help.guide")}}); err == nil {
			t.Fatalf("invalid client route accepted: %+v", link)
		}
	}
	r = New("core", "help")
	r.UIRoutes("core", UIRoute{Key: "help.page", Name: "core.workspace.home"})
	r.UIRoutes("help", UIRoute{Key: "help.page", Name: "help.guide"})
	if err := r.collectNamedRoutes(&routeTable{infos: []contractshttp.Info{info("GET|HEAD", "/dashboard", "core.workspace.home"), info("GET|HEAD", "/api/help/guides/{key}", "help.guide")}}); err == nil {
		t.Fatal("duplicate active capability accepted")
	}
}
