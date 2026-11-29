package http

import (
	contractshttp "github.com/goravel/framework/contracts/http"
	contractsession "github.com/goravel/framework/contracts/session"
)

func CSRFToken(ctx contractshttp.Context) string {
	session := requestSession(ctx)
	if session == nil {
		return ""
	}

	return session.Token()
}

// FormState is the flashed outcome of a form submission: a message, field
// errors and the input to show again.
type FormState struct {
	Message string
	Errors  map[string]any
	Old     map[string]any
}

type formKey struct{ namespace string }

// PullForm consumes the flashed state for one form namespace. The result is
// kept for the rest of the request, so a controller and the page renderer
// read the same state.
func PullForm(ctx contractshttp.Context, namespace string) FormState {
	if cached, ok := ctx.Value(formKey{namespace}).(FormState); ok {
		return cached
	}
	state := FormState{}
	session := requestSession(ctx)
	if session == nil {
		return state
	}
	defer func() { ctx.WithValue(formKey{namespace}, state) }()
	if message, ok := session.Pull(namespace + "_error").(string); ok {
		state.Message = message
	}
	state.Errors = anyMap(session.Pull(namespace + "_errors"))
	state.Old = anyMap(session.Pull(namespace + "_old_input"))
	return state
}

func anyMap(value any) map[string]any {
	switch m := value.(type) {
	case map[string]any:
		return m
	case map[string]string:
		converted := make(map[string]any, len(m))
		for k, v := range m {
			converted[k] = v
		}
		return converted
	}
	return nil
}

func FlashForm(ctx contractshttp.Context, namespace, message string, old map[string]any, fields map[string]string) {
	session := requestSession(ctx)
	if session == nil {
		return
	}

	session.Flash(namespace+"_error", message)
	if old != nil {
		session.Flash(namespace+"_old_input", old)
	}
	if len(fields) > 0 {
		errors := make(map[string]any, len(fields))
		for field, message := range fields {
			errors[field] = message
		}
		session.Flash(namespace+"_errors", errors)
	}
}

func requestSession(ctx contractshttp.Context) contractsession.Session {
	request := ctx.Request()
	if !request.HasSession() {
		return nil
	}

	return request.Session()
}
