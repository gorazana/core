package http

import (
	"context"

	contractsvalidation "github.com/goravel/framework/contracts/validation"
	frameworkvalidation "github.com/goravel/framework/validation"
)

// ValidationRules are the Goravel built-in rules whose messages come from
// the core catalogue (core.validation_<rule>). Messages address the field
// they sit under, so they carry no :attribute; Goravel still substitutes
// :min, :max and :values. min and max are worded for text fields.
var ValidationRules = []string{"required", "string", "email", "min", "max", "in", "confirmed"}

// ValidationMessages is the Messages option for ctx.Request().Validate: the
// built-in rule messages in the request's language, through the starter
// translator (so tenant-published overrides apply), plus field-specific
// overrides keyed "field.rule" (already translated by the caller).
//
// Goravel's own messages are English unless lang/<locale>/validation.json
// exists (framework validation/messages.go getMessage); custom messages take
// precedence over both, so pages never mix languages.
func ValidationMessages(ctx context.Context, fields map[string]string) contractsvalidation.Option {
	messages := make(map[string]string, len(ValidationRules)+len(fields))
	for _, rule := range ValidationRules {
		messages[rule] = Text(ctx, "core.validation_"+rule, nil)
	}
	for key, message := range fields {
		messages[key] = message
	}
	return frameworkvalidation.Messages(messages)
}
