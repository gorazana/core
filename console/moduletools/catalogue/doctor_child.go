package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	corecontracts "github.com/gorazana/core/contracts"
)

func inspectDoctorDatabase(ctx context.Context, root string, request corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
	cmd, err := databaseDoctorCommand(ctx, root, request)
	if err != nil {
		return nil, err
	}
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, io.Discard
	runErr := runCatalogueChild(cmd)
	results, inspectionErr := decodeDatabaseDoctorResponse(&stdout)
	if ctx.Err() != nil {
		return results, ctx.Err()
	}
	if runErr != nil {
		// Build/start failures and child stderr can contain deployment values.
		// Preserve any valid partial envelope without forwarding those details.
		return results, errors.Join(errors.New("database diagnostic child did not complete"), inspectionErr)
	}
	return results, inspectionErr
}

func databaseDoctorCommand(ctx context.Context, root string, request corecontracts.RetainedTableRequest) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validDoctorNames(request.Landlord) || !validDoctorNames(request.Tenant) || !validDoctorNames(request.TenantMigrations) {
		return nil, errors.New("database diagnostic request has invalid table or migration names")
	}
	input, err := json.Marshal(databaseDoctorRequest{Landlord: append([]string{}, request.Landlord...), Tenant: append([]string{}, request.Tenant...),
		TenantMigrations: append([]string{}, request.TenantMigrations...)})
	if err != nil {
		return nil, errors.New("database diagnostic request could not be encoded")
	}
	cmd := newCatalogueChild(ctx, "run", ".", "artisan", "module:doctor", "--database-stage")
	cmd.Dir, cmd.Stdin = root, bytes.NewReader(input)
	// Unlike description metadata, doctor must inspect the configured stores.
	// The only environment change prevents dependency/source rewrites by Go.
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GOFLAGS=") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "GOFLAGS="+strings.TrimSpace(os.Getenv("GOFLAGS")+" -mod=readonly"))
	return cmd, nil
}
