package module

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	frameworkjson "github.com/goravel/framework/foundation/json"
	frameworklog "github.com/goravel/framework/log"
	"github.com/goravel/framework/log/logger"
	mocksconfig "github.com/goravel/framework/mocks/config"
)

type privateLogKey struct{ guard string }
type publicLogKey struct{}

func TestContributedLogKeysExcludeEveryValueOfTheirType(t *testing.T) {
	c, err := Collect([]Module{Definition{Key: "example", SensitiveContextKeys: []any{privateLogKey{}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var excludes []any
	for _, key := range c.LogContextExclusions {
		excludes = append(excludes, key)
	}
	config := mocksconfig.NewConfig(t)
	config.EXPECT().GetString("app.env").Return("testing").Maybe()
	config.EXPECT().Get("logging.context.exclude", []any{}).Return(excludes).Maybe()
	ctx := context.WithValue(context.Background(), privateLogKey{"tenant"}, "private-tenant-stamp")
	ctx = context.WithValue(ctx, privateLogKey{"platform"}, "private-platform-stamp")
	ctx = context.WithValue(ctx, publicLogKey{}, "public-correlation")
	var output bytes.Buffer
	handler := logger.NewIOHandler(&output, config, frameworkjson.New(), slog.LevelDebug, logger.FormatterText)
	frameworklog.NewWriter(ctx, slog.New(frameworklog.HandlerToSlogHandler(handler))).Info("example")
	if strings.Contains(output.String(), "private-") || !strings.Contains(output.String(), "public-correlation") {
		t.Fatalf("contributed exclusions did not protect the private values: %s", output.String())
	}
	without, err := Collect(nil, nil)
	if err != nil || len(without.LogContextExclusions) != 0 {
		t.Fatalf("removed module retained keys: %+v, %v", without, err)
	}
}

func TestContributedLogKeysRejectInvalidAndDuplicateTypes(t *testing.T) {
	for name, keys := range map[string][]any{
		"nil": {nil}, "string": {"secret"}, "anonymous": {struct{}{}},
		"duplicate": {privateLogKey{}, privateLogKey{"another"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Collect([]Module{Definition{Key: "example", SensitiveContextKeys: keys}}, nil); err == nil {
				t.Fatal("accepted an invalid contribution")
			}
		})
	}
}
