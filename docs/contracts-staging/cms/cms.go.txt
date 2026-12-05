// cms.go: content and public sites, implemented by CMS.
//
// Contract       Binding key           Implemented by  Used by
// PublicSites    PublicSitesBinding    CMS             modules framing public pages (header, footer, locales)
// ContentBlocks  ContentBlocksBinding  CMS             modules offering a block type to pages (in Boot)
// ContentLinks   ContentLinksBinding   CMS             modules linking to or listing published content
//
// Everything these contracts return is public: published, live content of
// the site serving the request's host. Drafts, scheduled items, previews
// and form submissions never cross them. Consumers resolve the bindings and
// carry on without content when CMS is absent.
package contracts

import (
	"context"
	"time"
)

const (
	PublicSitesBinding   = "cms.public_sites"
	ContentBlocksBinding = "cms.content_blocks"
	ContentLinksBinding  = "cms.content_links"
)

// PublicLink is a navigation link of a site.
type PublicLink struct {
	Label    string
	Href     string
	Children []PublicLink
}

// PublicSite is the site serving a host, framed for one locale.
type PublicSite struct {
	ID            string
	Name          string
	DefaultLocale string
	Locales       []string
	Locale        string
	Header        []PublicLink
	Footer        []PublicLink
}

// PublicSites resolves the site of the request's host (in the request's
// realm: the tenant's own sites, or the platform's).
type PublicSites interface {
	Site(ctx context.Context, host, locale string) (PublicSite, bool, error)
}

// ContentBlockField is one input of a registered block type.
type ContentBlockField struct {
	Key      string   // ^[a-z][a-z0-9_]{0,31}$
	Label    string   // catalogue key of the registering module
	Type     string   // "text", "textarea" or "choice"
	Options  []string // choice values
	Required bool
	Max      int // characters; 0 means 200
}

// ContentBlockItem is one rendered line of a registered block, shown by
// the CMS as a neutral list (title, text, link, meta).
type ContentBlockItem struct {
	Title string
	Text  string
	URL   string // same-origin path or https URL
	Meta  string
}

// ContentBlockType is a block another module offers to pages. Render runs
// for anonymous readers inside the tenant scope: it must return only
// information the module publishes to everyone.
type ContentBlockType struct {
	Key      string // "<module>.<name>"
	Name     string // catalogue key
	Fields   []ContentBlockField
	Validate func(data map[string]string) error
	Render   func(ctx context.Context, data map[string]string, locale string) ([]ContentBlockItem, error)
}

// ContentBlocks holds registered block types; register during Boot.
type ContentBlocks interface {
	RegisterBlock(block ContentBlockType) error
	Blocks() []ContentBlockType
}

// ContentLinkQuery searches published content of the request's tenant.
type ContentLinkQuery struct {
	Site       string // "" is the tenant's primary site
	Collection string // a collection key; "" includes pages
	Text       string
	Locale     string // "" is the site's default locale
	Limit      int    // capped at 50
}

// ContentLink is a published, live page or entry.
type ContentLink struct {
	Kind      string // "page" or "entry"
	ID        string
	Title     string
	Summary   string
	URL       string // path on the site's hosts, locale prefix included
	Locale    string
	UpdatedAt time.Time
}

// ContentLinks lets modules link to or list content (for example events
// on a page or a news list on a dashboard).
type ContentLinks interface {
	Find(ctx context.Context, query ContentLinkQuery) ([]ContentLink, error)
}
