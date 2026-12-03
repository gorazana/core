package facades

import (
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/subjects"
)

// Subjects resolves the current application's subject registry or a typed
// Unavailable error when the binding cannot be used.
func Subjects() (subject.Registry, error) {
	return subjects.Of(App())
}
