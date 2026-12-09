package fakeauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// link is one recorded one-time link (the fixture's "mail"); only the
// SHA-256 of its secret is kept.
type link struct {
	hash     [sha256.Size]byte
	who      principal
	purpose  security.LinkPurpose
	issuedAt time.Time
	expires  time.Time
	used     bool
}

type issueKey struct {
	who     principal
	purpose security.LinkPurpose
}

// Link lifetimes and the issue limit (ADR-23 R62.1).
const (
	InviteLifetime = 7 * 24 * time.Hour
	ResetLifetime  = 24 * time.Hour
	IssueLimit     = 3
	IssueWindow    = 15 * time.Minute
)

// Pending lists the recorded unused, unexpired links of purpose in ctx's
// realm, oldest first, without their secret. The fixture has no mailer:
// every link is listed with Mailed false.
func (a Accounts) Pending(ctx context.Context, purpose security.LinkPurpose) ([]security.PendingLink, error) {
	f := a.fixture
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if err := validPurpose(purpose); err != nil {
		return nil, err
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	f.mu.RLock()
	defer f.mu.RUnlock()
	now := time.Now()
	out := []security.PendingLink{}
	for _, l := range f.links {
		if l.who.tenant != realm || l.purpose != purpose || l.used || !now.Before(l.expires) {
			continue
		}
		account, ok := f.account(l.who)
		if !ok || (purpose == security.LinkInvitation && !f.invited[l.who]) {
			continue
		}
		account = f.withOwner(realm, account)
		out = append(out, security.PendingLink{Account: account.ID, Name: account.Name, Email: account.Email, Owner: account.Owner,
			Purpose: purpose, IssuedAt: l.issuedAt, Expires: l.expires, Mailed: false})
		if len(out) == 1000 {
			break
		}
	}
	return out, nil
}

// Link issues or revokes one account's link in ctx's realm (ADR-23 R62.2).
func (a Accounts) Link(ctx context.Context, req security.LinkRequest) (security.Link, error) {
	f := a.fixture
	if err := contextError(ctx); err != nil {
		return security.Link{}, err
	}
	if err := validPurpose(req.Purpose); err != nil {
		return security.Link{}, err
	}
	who := principal{uint(kernelscope.From(ctx).Tenant), uint(req.Account)}
	f.mu.Lock()
	defer f.mu.Unlock()
	account, ok := f.account(who)
	if !ok {
		return security.Link{}, errs.New(errs.NotFound, "fakeauth.account_not_found", "")
	}
	if req.Revoke {
		revoked := security.Link{Account: account.ID, Purpose: req.Purpose}
		if req.Purpose == security.LinkInvitation {
			if !f.invited[who] {
				return revoked, nil
			}
			f.remove(who)
			f.retire(who, req.Purpose)
			f.writes++
			return revoked, nil
		}
		if f.retire(who, req.Purpose) {
			f.writes++
		}
		return revoked, nil
	}
	if err := peopleOnly(ctx); err != nil {
		return security.Link{}, err
	}
	if (req.Purpose == security.LinkInvitation && !f.invited[who]) || (req.Purpose == security.LinkReset && !account.Active) {
		return security.Link{}, errs.New(errs.Conflict, "fakeauth.link.wrong_state", "")
	}
	return f.issue(who, req.Purpose)
}

// peopleOnly refuses a Service actor any link (ADR-23 R62.1, R64.3 §2).
func peopleOnly(ctx context.Context) error {
	if kernelscope.From(ctx).Actor.Kind == kernelscope.Service {
		return errs.New(errs.Forbidden, "fakeauth.link.people_only", "")
	}
	return nil
}

func validPurpose(purpose security.LinkPurpose) error {
	if purpose != security.LinkInvitation && purpose != security.LinkReset {
		return errs.New(errs.Invalid, "fakeauth.link.invalid_purpose", "").With(errs.Field{Path: "purpose", Code: "fakeauth.link.invalid_purpose"})
	}
	return nil
}

// remove deletes an invited account with its grants and owner standing. The
// caller holds the lock.
func (f *Fixture) remove(who principal) {
	if who.tenant == 0 {
		delete(f.landlords, who.id)
	} else {
		delete(f.members, who)
	}
	delete(f.owners, who)
	delete(f.invited, who)
	delete(f.grants, who)
	f.versions[who]++
}

// retire marks every unused link of who and purpose used. The caller holds the lock.
func (f *Fixture) retire(who principal, purpose security.LinkPurpose) bool {
	changed := false
	for _, l := range f.links {
		if l.who == who && l.purpose == purpose && !l.used {
			l.used, changed = true, true
		}
	}
	return changed
}

// issue enforces the issue limit, retires the earlier links and records a
// new one. The caller holds the lock.
func (f *Fixture) issue(who principal, purpose security.LinkPurpose) (security.Link, error) {
	now := time.Now()
	key := issueKey{who, purpose}
	var recent []time.Time
	for _, at := range f.issues[key] {
		if now.Sub(at) < IssueWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) >= IssueLimit {
		return security.Link{}, errs.New(errs.RateLimited, "fakeauth.link.rate_limited", "")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return security.Link{}, errs.Wrap(err, errs.Unavailable, "fakeauth.link.random")
	}
	f.issues[key] = append(recent, now)
	f.retire(who, purpose)
	secret := hex.EncodeToString(raw[:])
	lifetime, path := InviteLifetime, "/invitation/"
	if purpose == security.LinkReset {
		lifetime, path = ResetLifetime, "/reset-password/"
	}
	l := &link{hash: sha256.Sum256([]byte(secret)), who: who, purpose: purpose, issuedAt: now, expires: now.Add(lifetime)}
	f.links = append(f.links, l)
	f.writes++
	return security.Link{Account: kernelscope.ActorID(who.id), Purpose: purpose, URL: realmHost(who.tenant) + path + secret, Expires: l.expires}, nil
}

func realmHost(tenant uint) string {
	if tenant == 0 {
		return "https://installation.fakeauth.test"
	}
	return "https://tenant-" + strconv.FormatUint(uint64(tenant), 10) + ".fakeauth.test"
}

// Redeem completes a recorded link presented in ctx's realm: an invitation
// activates the account; a reset ends every claim issued for it. A link of
// another realm, used, replaced, expired or unknown is errs.NotFound. The
// fixture keeps no password; password must not be empty.
func (f *Fixture) Redeem(ctx context.Context, url, password string) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(password) == "" {
		return errs.New(errs.Invalid, "fakeauth.link.password_required", "")
	}
	realm := uint(kernelscope.From(ctx).Tenant)
	segment := url[strings.LastIndex(url, "/")+1:]
	invalid := errs.New(errs.NotFound, "fakeauth.link.invalid", "")
	if !strings.HasPrefix(url, realmHost(realm)+"/") || segment == "" {
		return invalid
	}
	hash := sha256.Sum256([]byte(segment))
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.links {
		if l.hash != hash || l.who.tenant != realm {
			continue
		}
		account, ok := f.account(l.who)
		if l.used || !time.Now().Before(l.expires) || !ok {
			return invalid
		}
		l.used = true
		if l.purpose == security.LinkInvitation {
			account.Active = true
			f.put(l.who, account)
			delete(f.invited, l.who)
		} else {
			f.versions[l.who]++
		}
		f.writes++
		return nil
	}
	return invalid
}

// Declare makes names declared by an installed module: Prune refuses to
// remove them (ADR-23 R63.2). With an application, the names of
// security.Declarations are declared too.
func (f *Fixture) Declare(names ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, name := range names {
		f.declared[name] = true
	}
}

// declaredNames is called without the lock held.
func (f *Fixture) declaredNames() map[string]bool {
	f.mu.RLock()
	out := maps.Clone(f.declared)
	app := f.app
	f.mu.RUnlock()
	if app == nil {
		return out
	}
	if registry, err := module.Of(app); err == nil {
		for _, permission := range security.Declarations.All(registry) {
			out[permission.Name] = true
		}
	}
	return out
}
