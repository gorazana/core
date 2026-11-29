package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"

	contractshttp "github.com/goravel/framework/contracts/http"
)

const (
	statusFlashKey = "workspace_status"
	statusToneKey  = "workspace_status_tone"
)

// Toast tones for one-time notices.
const (
	ToneSuccess = "success"
	ToneInfo    = "info"
	ToneWarning = "warning"
	ToneDanger  = "danger"
)

// FlashStatus stores a one-time success notice, shown by the shell as a toast.
func FlashStatus(ctx contractshttp.Context, message string) {
	FlashNotice(ctx, ToneSuccess, message)
}

// FlashNotice stores a one-time notice with a tone: success, info, warning or danger.
func FlashNotice(ctx contractshttp.Context, tone, message string) {
	if session := requestSession(ctx); session != nil && message != "" {
		session.Flash(statusFlashKey, message)
		session.Flash(statusToneKey, tone)
	}
}

// NoticeView is the one-time notice shared with every page as the `notice`
// prop. ID is new for every rendered notice, so the browser shows a repeated
// identical confirmation again and does not re-show a notice when a page is
// restored from history (it keeps the id it was first shown with).
type NoticeView struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	Tone    string `json:"tone"`
}

// NewNotice gives a notice its own random id; an empty message has none.
func NewNotice(message, tone string) *NoticeView {
	if message == "" {
		return nil
	}
	switch tone {
	case ToneSuccess, ToneInfo, ToneWarning, ToneDanger:
	default:
		tone = ToneSuccess
	}
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return &NoticeView{ID: hex.EncodeToString(raw[:]), Message: message, Tone: tone}
}

// PullNotice consumes the stored notice and its tone (success by default).
func PullNotice(ctx contractshttp.Context) (message, tone string) {
	if session := requestSession(ctx); session != nil {
		message, _ = session.Pull(statusFlashKey).(string)
		tone, _ = session.Pull(statusToneKey).(string)
	}
	switch tone {
	case ToneInfo, ToneWarning, ToneDanger:
	default:
		tone = ToneSuccess
	}
	return message, tone
}

// LocalPath accepts only same-origin absolute paths, for return destinations.
func LocalPath(value, fallback string) string {
	if value == "" || value[0] != '/' || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\\\r\n") {
		return fallback
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return fallback
	}
	return value
}

// PageNumber reads a positive ?page= value.
func PageNumber(ctx contractshttp.Context) int {
	page, err := strconv.Atoi(ctx.Request().Query("page", "1"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

// PageSizeChoices are the supported bounded sizes for a workspace list.
var PageSizeChoices = []int{10, 25, 50, 100}

// ListPageSize reads a user-selected size, defaulting to 25.
func ListPageSize(ctx contractshttp.Context) int {
	size, _ := strconv.Atoi(ctx.Request().Query("per_page", "25"))
	switch size {
	case 10, 25, 50, 100:
		return size
	default:
		return 25
	}
}

// PageLink is one numbered page, or a gap shown as an ellipsis.
type PageLink struct {
	Number  int    `json:"number,omitempty"`
	URL     string `json:"url,omitempty"`
	Current bool   `json:"current,omitempty"`
	Gap     bool   `json:"gap,omitempty"`
}

// PageSize is one page-size choice.
type PageSize struct {
	Value    int    `json:"value"`
	Label    string `json:"label"`
	Selected bool   `json:"selected"`
}

// Pager is the props of the React Pagination component. Noun names the
// records ("3 of 42 tenants"); callers set it.
type Pager struct {
	Noun        string            `json:"noun"`
	Total       int               `json:"total"`
	Current     int               `json:"current"`
	From        int64             `json:"from"`
	To          int64             `json:"to"`
	Count       int64             `json:"count"`
	PerPage     int               `json:"perPage"`
	PreviousURL string            `json:"previousUrl,omitempty"`
	NextURL     string            `json:"nextUrl,omitempty"`
	HasPrevious bool              `json:"hasPrevious"`
	HasNext     bool              `json:"hasNext"`
	Pages       []PageLink        `json:"pages"`
	Sizes       []PageSize        `json:"sizes"`
	Path        string            `json:"path"`
	Hidden      map[string]string `json:"hidden"`
}

// Pagination builds the pager for a list, keeping the current query string.
// Pages beyond the last page clamp to it. It includes numbered links (first,
// last and a window around the current page), the shown range ("1–25 of 142")
// and the page-size choices.
func Pagination(path string, query url.Values, page, perPage int, total int64, sizes ...int) Pager {
	if perPage < 1 {
		perPage = 25
	}
	pages := int(math.Ceil(float64(total) / float64(perPage)))
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	if page < 1 {
		page = 1
	}
	link := func(target int) string {
		values := url.Values{}
		for key, entries := range query {
			values[key] = append([]string(nil), entries...)
		}
		values.Set("page", strconv.Itoa(target))
		if len(sizes) > 0 {
			values.Set("per_page", strconv.Itoa(perPage))
		}
		return path + "?" + values.Encode()
	}
	pager := Pager{Total: pages, Current: page, Count: total, PerPage: perPage, HasPrevious: page > 1, HasNext: page < pages, Path: path, Pages: []PageLink{}, Sizes: []PageSize{}, Hidden: map[string]string{}}
	numbers := []int{1}
	for n := max(2, page-2); n <= min(pages-1, page+2); n++ {
		numbers = append(numbers, n)
	}
	if pages > 1 {
		numbers = append(numbers, pages)
	}
	for i, n := range numbers {
		if i > 0 && n-numbers[i-1] > 1 {
			pager.Pages = append(pager.Pages, PageLink{Gap: true})
		}
		pager.Pages = append(pager.Pages, PageLink{Number: n, URL: link(n), Current: n == page})
	}
	if pager.HasPrevious {
		pager.PreviousURL = link(page - 1)
	}
	if pager.HasNext {
		pager.NextURL = link(page + 1)
	}
	if total > 0 {
		pager.From = int64(page-1)*int64(perPage) + 1
		pager.To = min(int64(page)*int64(perPage), total)
	}
	for _, size := range sizes {
		pager.Sizes = append(pager.Sizes, PageSize{Value: size, Label: strconv.Itoa(size), Selected: size == perPage})
	}
	for key := range query {
		if key != "page" && key != "per_page" {
			pager.Hidden[key] = query.Get(key)
		}
	}
	return pager
}

// AbsoluteURL makes a link for an email. On a tenant host it uses the
// request host, which tenant resolution matched exactly to one of the
// tenant's domains; everywhere else, and outside a request, it uses
// app.url, so a forged Host header can never redirect a link elsewhere.
func AbsoluteURL(ctx context.Context, path string) string {
	if request, ok := ctx.(contractshttp.Context); ok && request != nil {
		if _, scoped := contracts.TenantScopeFrom(ctx); scoped {
			if host := request.Request().Host(); host != "" {
				scheme := "http"
				if request.Request().Origin().TLS != nil || facades.Config().GetBool("session.secure") {
					scheme = "https"
				}
				return scheme + "://" + host + path
			}
		}
	}
	return strings.TrimRight(facades.Config().GetString("app.url"), "/") + path
}

// FlashSecret keeps a one-time value, such as a generated temporary password,
// for the next page render only. It is stored apart from notices, form input
// and errors, so it never reaches old input, toasts, logs or shared props;
// the owning controller pulls it with PullSecret and projects it into its own
// page. Reloading the page does not show it again.
func FlashSecret(ctx contractshttp.Context, key, value string) {
	if session := requestSession(ctx); session != nil && key != "" && value != "" {
		session.Flash(secretFlashPrefix+key, value)
	}
}

// PullSecret consumes a value stored by FlashSecret.
func PullSecret(ctx contractshttp.Context, key string) string {
	if session := requestSession(ctx); session != nil && key != "" {
		value, _ := session.Pull(secretFlashPrefix + key).(string)
		return value
	}
	return ""
}

const secretFlashPrefix = "secret_once_"
