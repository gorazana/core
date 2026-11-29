// search.go: global search across modules, implemented by Search.
//
// Contract        Binding key          Implemented by  Used by
// Searcher        SearchBinding        Search          the shell (palette), modules offering site search
// SearchIndex     SearchIndexBinding   a product       Search (later; no engine in v1)
// SearchProvider  core/module registry each module     Search (fan-out)
//
// Owner modules declare providers with core/module.SearchProviders during
// Register. A provider answers only with records the actor may open, and
// counts only those. Search runs providers in the realm of the request (a
// tenant host, or the platform) and never mixes realms.
package contracts

import (
	"context"
	"time"
)

const (
	SearchBinding      = "search.service"
	SearchIndexBinding = "search.index"
)

// Search realms. A provider serves one realm, or both with SearchAnyRealm.
const (
	SearchTenant   = "tenant"
	SearchPlatform = "platform"
	SearchAnyRealm = "any"
)

// SearchActor is the person searching. Allows answers Gate abilities for
// the request; Search makes it safe for concurrent use and answers false
// once the search has returned.
type SearchActor struct {
	UserID uint
	Realm  string
	Allows func(ability string) bool
}

// SearchQuery is a normalised query: Text is trimmed and bounded, Facets
// holds only the provider's own declared facet keys, and Limit is the most
// results wanted (Search caps it).
type SearchQuery struct {
	Text   string
	Facets map[string]string
	Limit  int
}

// SearchOption is one value of a facet.
type SearchOption struct {
	Value string
	Label string // catalogue key or literal text
}

// SearchFacet is a filter a provider understands. Options lists the values
// the actor may pick; nil means the facet has no fixed values.
type SearchFacet struct {
	Key     string // ^[a-z][a-z0-9_]*$
	Label   string // catalogue key
	Options func(ctx context.Context, actor SearchActor) ([]SearchOption, error)
}

// SearchField is one metadata line shown in the preview pane.
type SearchField struct {
	Label string // catalogue key or literal text
	Value string
	// Translate marks Value as a catalogue key (for example a status).
	Translate bool
}

// SearchResult is one record. Snippet policy: Snippet and Fields hold only
// values the provider's own pages show this actor for the record (never
// hidden fields, contents or secrets); Search bounds their length. URL is
// a same-origin path the actor may open.
type SearchResult struct {
	ID        string
	Kind      string // set by Search to the provider's Kind
	Title     string
	Snippet   string
	URL       string
	UpdatedAt time.Time
	Fields    []SearchField
}

// SearchHits is one provider's answer. Total counts every matching record
// the actor may open (at least len(Results)).
type SearchHits struct {
	Results []SearchResult
	Total   int
}

// SearchLabels names a kind in the catalogue: One for a result, Many for
// the group heading and kind chip.
type SearchLabels struct {
	One  string
	Many string
}

// SearchProvider searches one kind of record. Search is asked only when the
// actor holds Ability (empty: the provider checks each record itself) and
// the request's realm matches Realm.
type SearchProvider struct {
	Kind    string // "<module>.<kind>", e.g. "directory.people"
	Labels  SearchLabels
	Icon    string // brand icon role
	Facets  []SearchFacet
	Ability string
	Realm   string // SearchTenant, SearchPlatform or SearchAnyRealm
	// Inline runs the provider on the request itself, without a timeout:
	// only for fast in-memory providers that need the live request (for
	// example to translate names). Others run concurrently on a copy of
	// the request context, bounded in time.
	Inline bool
	Search func(ctx context.Context, actor SearchActor, query SearchQuery) (SearchHits, error)
	// Owner is the declaring module, set by the module registry; Search hides
	// the kind (chip, page, saved search) while that module is disabled.
	Owner string
}

// SearchGroup is one kind in a search answer.
type SearchGroup struct {
	Kind    string
	Label   string // catalogue key (Labels.Many)
	Icon    string
	Results []SearchResult
	Total   int
	// Unavailable is set when the provider failed or ran out of time; its
	// results are then missing, never partial.
	Unavailable bool
}

// SearchRequest asks Search for records. Kinds limits the providers (empty:
// every provider the actor may use); Facets apply when exactly one kind is
// asked. PerKind is the most results per kind.
type SearchRequest struct {
	Text    string
	Kinds   []string
	Facets  map[string]string
	PerKind int
}

// Searcher runs a search across the registered providers.
type Searcher interface {
	Search(ctx context.Context, actor SearchActor, request SearchRequest) ([]SearchGroup, error)
}

// SearchDocument is a record offered to an index.
type SearchDocument struct {
	Kind      string
	ID        string
	Title     string
	Body      string
	URL       string
	Ability   string
	UpdatedAt time.Time
}

// SearchIndex is the adapter for a later search engine. v1 has none: Search
// fans out to providers. An index must still filter by the actor's
// authority at query time, inside the request's realm.
type SearchIndex interface {
	Upsert(ctx context.Context, documents ...SearchDocument) error
	Remove(ctx context.Context, kind string, ids ...string) error
	Query(ctx context.Context, actor SearchActor, query SearchQuery, kinds []string) ([]SearchGroup, error)
}
