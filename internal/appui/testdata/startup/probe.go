// Package startup exercises the lifecycle of a generated application against
// Goravel's first-context cache. All values in this fixture are synthetic.
package startup

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	frameworkjson "github.com/goravel/framework/foundation/json"
	frameworklog "github.com/goravel/framework/log"
	"github.com/goravel/framework/log/logger"

	"github.com/gorazana/core/module"
)

type privateKey struct{}
type publicKey struct{}
type probe struct {
	handler *logger.IOHandler
}

const manifestTemplate = `{"schema":2,"key":%q,"package":%q,"title":"Startup probe","summary":"Generated application lifecycle fixture","version":"1.0.0","core":"^0.9"%s}`

func descriptor(key, provides string, p foundation.ServiceProvider) module.Module {
	return module.New([]byte(fmt.Sprintf(manifestTemplate, key, "example.test/uiapp/modules/"+key, provides)), p)
}

func Logging() module.Module { return descriptor("startup", "", &probe{}) }

func (*probe) SensitiveContextKeys() []any { return []any{privateKey{}} }

func (p *probe) Register(app foundation.Application) {
	p.handler = logger.NewIOHandler(os.Stderr, app.MakeConfig(), frameworkjson.New(), slog.LevelDebug, logger.FormatterText)
	p.log("Register")
	contributeRegistrations(app)
}

func (p *probe) Boot(foundation.Application) { p.log("Boot") }

func (p *probe) log(phase string) {
	ctx := context.WithValue(context.Background(), privateKey{}, "SYNTHETIC_PRIVATE_"+phase)
	ctx = context.WithValue(ctx, publicKey{}, "SYNTHETIC_PUBLIC_"+phase)
	writer := frameworklog.NewWriter(ctx, slog.New(frameworklog.HandlerToSlogHandler(p.handler)))
	writer.Info("startup probe " + phase)
}

type unexpectedProvider struct{}

func (unexpectedProvider) Register(foundation.Application) {
	fmt.Fprintln(os.Stderr, "UNEXPECTED_PROVIDER_REGISTER")
}
func (unexpectedProvider) Boot(foundation.Application) {}

type choiceProvider struct{ unexpectedProvider }

func (choiceProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{"sample.choice"}}
}

func Choice(key string) module.Module {
	return descriptor(key, `,"provides":[{"capability":"sample.choice","version":"1.0"}]`, choiceProvider{})
}

type faultyConfig struct{ unexpectedProvider }

func (faultyConfig) Configure(cfg config.Config) error {
	cfg.Add("database.default", "SYNTHETIC_REJECTED_VALUE")
	return nil
}
func ForeignWrite() module.Module { return descriptor("writer", "", faultyConfig{}) }

type faultyKeys struct{ unexpectedProvider }

func (faultyKeys) SensitiveContextKeys() []any { return []any{nil} }
func BadKey() module.Module                    { return descriptor("sensitive", "", faultyKeys{}) }

// First is inserted before the real framework provider list as a witness that
// a failing composition exits before any supplied provider is registered.
type First struct{}

func (First) Register(foundation.Application) { fmt.Fprintln(os.Stderr, "FRAMEWORK_REGISTER_STARTED") }
func (First) Boot(foundation.Application)     {}
