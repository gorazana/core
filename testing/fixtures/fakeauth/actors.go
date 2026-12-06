package fakeauth

import (
	"context"
	"errors"
	"strings"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
)

var _ contracts.WorkspaceActors = (*Fixture)(nil)

// Find supplies the credential-free profile needed by core's signed-in shell.
// It reads only active accounts in the trusted request realm.
func (f *Fixture) Find(ctx context.Context, id uint) (*contracts.WorkspaceActor, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	scope := kernelscope.From(ctx)
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.actor(principal{uint(scope.Tenant), id}), nil
}

func (f *Fixture) FindByEmail(ctx context.Context, email string) (*contracts.WorkspaceActor, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, nil
	}
	scope := kernelscope.From(ctx)
	tenant := scope.Tenant != 0
	f.mu.RLock()
	defer f.mu.RUnlock()
	if tenant {
		owner := f.owners[uint(scope.Tenant)]
		if strings.EqualFold(owner.Email, email) {
			return f.actor(principal{uint(scope.Tenant), uint(owner.ID)}), nil
		}
		return nil, nil
	}
	var found *contracts.WorkspaceActor
	for id, account := range f.landlords {
		if actor := f.actor(principal{id: id}); actor != nil && strings.EqualFold(strings.TrimSpace(account.Email), email) {
			if found != nil {
				return nil, errors.New("fakeauth has duplicate landlord email")
			}
			found = actor
		}
	}
	return found, nil
}

// actor is called with the fixture read lock held. A fresh projection prevents
// callers from mutating fixture records. Role labels never imply grants.
func (f *Fixture) actor(who principal) *contracts.WorkspaceActor {
	if !f.active(who) {
		return nil
	}
	actor := &contracts.WorkspaceActor{ID: who.id, Roles: []string{}}
	if who.tenant == 0 {
		account := f.landlords[who.id]
		actor.Name, actor.Email = account.Name, account.Email
	} else {
		owner := f.owners[who.tenant]
		actor.Name, actor.Email = owner.Name, owner.Email
	}
	return actor
}
