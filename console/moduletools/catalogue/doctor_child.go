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

	"github.com/gorazana/core/module"
)

func inspectDoctorDatabase(ctx context.Context, root string, request module.TableRequest) ([]module.TableObservation, error) {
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

func databaseDoctorCommand(ctx context.Context, root string, request module.TableRequest) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !module.ValidInspectionNames(request.Installation) || !module.ValidInspectionNames(request.Scoped) || !module.ValidInspectionNames(request.ScopedMigrations) {
		return nil, errors.New("database diagnostic request has invalid table or migration names")
	}
	input, err := json.Marshal(databaseDoctorRequest{Installation: append([]string{}, request.Installation...), Scoped: append([]string{}, request.Scoped...),
		ScopedMigrations: append([]string{}, request.ScopedMigrations...)})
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
