package uihttp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/ui"
)

const (
	HeaderInstance   = "X-Gorazana-UI-Instance"
	HeaderGeneration = "X-Gorazana-UI-Generation"
	HeaderRequest    = "X-Gorazana-UI-Request"
	// HeaderHistoryScope is the browsing context's last accepted navigation
	// scope. It only controls history clearing, never identity or permission.
	HeaderHistoryScope = "X-Gorazana-UI-History-Scope"
)

func historyScopeMatches(hint, current string) bool {
	if len(hint) != 67 || !strings.HasPrefix(hint, "s1.") {
		return false
	}
	for _, c := range hint[3:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return hint == current
}

func correlation(ctx contractshttp.Context) (ui.ResponseContext, error) {
	instance := ctx.Request().Header(HeaderInstance)
	generation := ctx.Request().Header(HeaderGeneration)
	request := ctx.Request().Header(HeaderRequest)
	// The initial document/navigation starts a new client state. Subsequent
	// async reads supply all three hints; none can select identity or tenant.
	if instance == "" && generation == "" && request == "" {
		return ui.ResponseContext{Instance: "bootstrap", Generation: 1, Request: 1}, nil
	}
	if len(instance) == 0 || len(instance) > 128 {
		return ui.ResponseContext{}, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
	}
	first := instance[0]
	if !(first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z' || first >= '0' && first <= '9') {
		return ui.ResponseContext{}, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
	}
	for _, c := range instance {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c == ':') {
			return ui.ResponseContext{}, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
		}
	}
	g, err := positiveCounter(generation)
	if err != nil {
		return ui.ResponseContext{}, err
	}
	r, err := positiveCounter(request)
	if err != nil {
		return ui.ResponseContext{}, err
	}
	return ui.ResponseContext{Instance: instance, Generation: g, Request: r}, nil
}

func positiveCounter(raw string) (uint64, error) {
	if len(raw) == 0 || len(raw) > 16 {
		return 0, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
		}
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || value == 0 || value > ui.MaxCorrelation {
		return 0, errs.New(errs.Invalid, "core.ui.invalid_correlation", "core.errors.invalid")
	}
	return value, nil
}

func (a *Adapter) responseContext(ctx contractshttp.Context) (ui.ResponseContext, error) {
	value, err := correlation(ctx)
	if err != nil {
		return ui.ResponseContext{}, err
	}
	if err := requestAvailable(ctx); err != nil {
		return ui.ResponseContext{}, err
	}
	actor, err := a.access.identity(ctx)
	if availability := requestAvailable(ctx); availability != nil {
		return ui.ResponseContext{}, errs.Wrap(errors.Join(availability, err), errs.Unavailable, "core.ui.identity_unavailable")
	}
	if unavailableFailure(err) || (err != nil && !errors.Is(err, corehttp.ErrUnauthenticated)) {
		return ui.ResponseContext{}, errs.Wrap(err, errs.Unavailable, "core.ui.identity_unavailable")
	}
	if errors.Is(err, corehttp.ErrUnauthenticated) {
		actor = 0
	}
	trusted := scope.From(ctx)
	fingerprint := struct {
		Identity uint
		Actor    scope.Actor
		Tenant   scope.TenantID
		Unit     string
		Session  string
		Token    string
	}{Identity: actor, Actor: trusted.Actor, Tenant: trusted.Tenant, Unit: trusted.Unit}
	if ctx.Request().HasSession() {
		sess := ctx.Request().Session()
		if sess != nil {
			fingerprint.Session, fingerprint.Token = sess.GetID(), sess.Token()
		}
	}
	// Hash only server-resolved identity and canonical scope. Raw actor, unit,
	// session identifiers and tokens never enter the wire. This opaque fingerprint
	// is a stale-response guard, never an authentication credential.
	encoded, _ := json.Marshal(fingerprint)
	digest := sha256.Sum256(encoded)
	value.Scope = "s1." + hex.EncodeToString(digest[:])
	return value, requestAvailable(ctx)
}
