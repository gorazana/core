package standins

import (
	"context"
	"errors"

	"github.com/gorazana/core/contracts"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

// WorkspaceTenants lists the bench's one tenant (core's single-store
// default, OrganisationID) for the developer; ids never create tenants.
type WorkspaceTenants struct{}

var _ contracts.WorkspaceTenants = WorkspaceTenants{}

func (WorkspaceTenants) ForUser(ctx context.Context, id uint) ([]contracts.WorkspaceTenant, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if id != UserID {
		return []contracts.WorkspaceTenant{}, nil
	}
	scope := kernelscope.From(ctx)
	return []contracts.WorkspaceTenant{{ID: OrganisationID, Name: "Test organisation", Current: uint(scope.Tenant) == OrganisationID}}, nil
}

func (WorkspaceTenants) Select(ctx context.Context, user, id uint) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	if user != UserID || id != OrganisationID {
		return errors.New("the test bench has one tenant")
	}
	return nil
}
