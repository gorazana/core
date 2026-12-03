package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"unicode"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

type databaseDoctorRequest struct {
	Installation     []string `json:"installation"`
	Scoped           []string `json:"scoped"`
	ScopedMigrations []string `json:"scopedMigrations"`
}

// Database errors cross this boundary as the inspector's deliberately sanitized
// messages. Raw driver errors, subprocess stderr and configuration do not.
type databaseDoctorObservation struct {
	Scope        string         `json:"scope"`
	Connection   string         `json:"connection"`
	TenantID     scope.TenantID `json:"tenantId"`
	TenantStatus string         `json:"tenantStatus" allowempty:"true"`
	Placement    string         `json:"placement"`
	Present      []string       `json:"present"`
	Missing      []string       `json:"missing"`
	Recorded     []string       `json:"recorded"`
	Error        string         `json:"error" allowempty:"true"`
}

type databaseDoctorResponse struct {
	Observations []databaseDoctorObservation `json:"observations"`
	Error        string                      `json:"error" allowempty:"true"`
}

// DatabaseDoctorRequested recognizes only the internal child invocation. Any
// extra arguments remain subject to the ordinary command parser.
func DatabaseDoctorRequested(args []string) bool {
	return len(args) == 4 && args[1] == "artisan" && args[2] == "module:doctor" && args[3] == "--database-stage"
}

// ReadDatabaseDoctorRequest reads the strict, value-free table request sent to
// the dedicated diagnostic process. It does not inspect deployment settings.
func ReadDatabaseDoctorRequest(reader io.Reader) (module.TableRequest, error) {
	var request databaseDoctorRequest
	if err := decodeDatabaseDoctorDocument(reader, &request); err != nil {
		return module.TableRequest{}, err
	}
	if !validDoctorNames(request.Installation) || !validDoctorNames(request.Scoped) || !validDoctorNames(request.ScopedMigrations) {
		return module.TableRequest{}, errors.New("database diagnostic request has invalid table or migration names")
	}
	return module.TableRequest{Installation: request.Installation, Scoped: request.Scoped, ScopedMigrations: request.ScopedMigrations}, nil
}

// WriteDatabaseDoctorResponse emits one envelope, including explicit empty
// errors and arrays. Inspection errors are evidence in the envelope; its return
// value concerns invalid port results or failure to write the response.
func WriteDatabaseDoctorResponse(out io.Writer, results []module.TableObservation, inspectionErr error) error {
	observations, err := doctorObservations(results)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(databaseDoctorResponse{Observations: observations, Error: doctorInspectionMessage(inspectionErr)})
}

func decodeDatabaseDoctorResponse(reader io.Reader) ([]module.TableObservation, error) {
	var response databaseDoctorResponse
	if err := decodeDatabaseDoctorDocument(reader, &response); err != nil {
		return nil, err
	}
	if err := validateDoctorObservations(response.Observations); err != nil {
		return nil, err
	}
	results := make([]module.TableObservation, 0, len(response.Observations))
	for _, observation := range response.Observations {
		storeScope := module.InstallationStore
		if observation.Scope == "scoped" {
			storeScope = module.ScopedStore
		}
		result := module.TableObservation{
			Scope: storeScope, Connection: observation.Connection, Tenant: observation.TenantID,
			TenantStatus: observation.TenantStatus, Placement: observation.Placement,
			Present: observation.Present, Missing: observation.Missing, Recorded: observation.Recorded,
		}
		if observation.Error != "" {
			result.Err = errs.New(errs.Unavailable, "", observation.Error)
		}
		results = append(results, result)
	}
	switch response.Error {
	case "":
		return results, nil
	case context.Canceled.Error():
		return results, context.Canceled
	case context.DeadlineExceeded.Error():
		return results, context.DeadlineExceeded
	default:
		return results, errors.New(response.Error)
	}
}

func decodeDatabaseDoctorDocument(reader io.Reader, destination any) error {
	invalid := errors.New("database diagnostic response or request is not one valid strict JSON document")
	decoder := json.NewDecoder(reader)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return invalid
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return invalid
	}
	shape := json.NewDecoder(bytes.NewReader(raw))
	shape.UseNumber()
	if err := validateJSONValue(shape, reflect.TypeOf(destination).Elem(), "database diagnostic", false); err != nil {
		return invalid
	}
	if err := json.Unmarshal(raw, destination); err != nil {
		return invalid // Do not include fragments from a malformed child payload.
	}
	return nil
}

func doctorObservations(results []module.TableObservation) ([]databaseDoctorObservation, error) {
	observations := make([]databaseDoctorObservation, 0, len(results))
	for _, result := range results {
		storeScope := ""
		switch result.Scope {
		case module.InstallationStore:
			storeScope = "installation"
		case module.ScopedStore:
			storeScope = "scoped"
		}
		message := ""
		if result.Err != nil {
			message = doctorErrorMessage(result.Err)
		}
		observations = append(observations, databaseDoctorObservation{
			Scope: storeScope, Connection: result.Connection, TenantID: result.Tenant,
			TenantStatus: result.TenantStatus, Placement: result.Placement,
			Present: append([]string{}, result.Present...), Missing: append([]string{}, result.Missing...),
			Recorded: append([]string{}, result.Recorded...), Error: message,
		})
	}
	if err := validateDoctorObservations(observations); err != nil {
		return nil, err
	}
	return observations, nil
}

var doctorConnectionName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

func validateDoctorObservations(observations []databaseDoctorObservation) error {
	invalid := errors.New("database diagnostic observations violate the inspection contract")
	seen := map[string]bool{}
	for _, observation := range observations {
		if !doctorConnectionName.MatchString(observation.Connection) && !(observation.Error != "" && observation.Connection == "<invalid>") {
			return invalid
		}
		switch observation.Scope {
		case "installation":
			if observation.Placement != "installation" || observation.TenantID != 0 || observation.TenantStatus != "" {
				return invalid
			}
		case "scoped":
			switch observation.Placement {
			case "shared":
				if observation.TenantID != 0 || observation.TenantStatus != "" {
					return invalid
				}
			case "current", "pending", "cleanup":
				if observation.TenantID == 0 {
					return invalid
				}
			default:
				return invalid
			}
		default:
			return invalid
		}
		if !validDoctorNames(observation.Present) || !validDoctorNames(observation.Missing) || !validDoctorNames(observation.Recorded) ||
			observation.Error != "" && len(observation.Present)+len(observation.Missing)+len(observation.Recorded) != 0 ||
			observation.Scope == "installation" && len(observation.Recorded) != 0 {
			return invalid
		}
		present := map[string]bool{}
		for _, table := range observation.Present {
			present[table] = true
		}
		for _, table := range observation.Missing {
			if present[table] {
				return invalid
			}
		}
		identity := fmt.Sprintf("%s\x00%s\x00%d\x00%s", observation.Scope, observation.Connection, observation.TenantID, observation.Placement)
		if seen[identity] {
			return invalid
		}
		seen[identity] = true
	}
	return nil
}

func validDoctorNames(names []string) bool {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || strings.TrimSpace(name) != name || strings.IndexFunc(name, unicode.IsControl) >= 0 || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func doctorErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	if strings.TrimSpace(err.Error()) == "" {
		return "database inspection did not complete"
	}
	return err.Error()
}

// Only classified messages may cross the process boundary. A plain driver or
// factory error may contain deployment values; its text is never serialized.
func doctorInspectionMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded.Error()
	}
	typed := errs.From(err)
	if typed == nil {
		return ""
	}
	if typed.Code != "" || typed.Message != "" {
		return typed.Error()
	}
	return "database inspection did not complete"
}
