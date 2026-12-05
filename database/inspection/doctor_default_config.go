package inspection

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/goravel/framework/facades"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/jackc/pgx/v5"
)

type singleStoreSettings struct {
	connection, driver, database, prefix, host, port, user, password, schema, sslmode, timezone string
	history                                                                                     string
}

func singleStoreMigrationTable(prefix string) (string, *errs.Error) {
	// Goravel v1.18's migration repository reads the migration column from
	// database.migrations.table; its generated default is "migrations".
	// The ORM prepends the selected connection's prefix to that table name.
	table, ok := facades.Config().Get("database.migrations.table", "migrations").(string)
	if !ok || table == "" || strings.ContainsRune(table, 0) {
		return "", errs.New(errs.Invalid, "core.module.inspection_config", "")
	}
	physical := prefix + table
	// ORM.Table treats qualification, aliases and quotes specially. This
	// inspector supports one unqualified identifier, never an expression that
	// could name a different relation when quoted as a single literal.
	if strings.ContainsAny(physical, ".`\"") || strings.IndexFunc(physical, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", errs.New(errs.Invalid, "core.module.inspection_config", "")
	}
	return physical, nil
}

// Root config initialization has already populated the framework config. Read
// its selected profile at inspection time; never replay environment defaults,
// invoke its via factory, or run a module's configuration hooks.
func singleStoreConfiguration(root string) (singleStoreSettings, *errs.Error) {
	invalid := errs.New(errs.Invalid, "core.module.inspection_config", "")
	settings := singleStoreSettings{}
	cfg := facades.Config()
	name, ok := cfg.Get("database.default").(string)
	if !ok || !module.ValidInspectionConnectionName(name) {
		return settings, invalid
	}
	settings.connection = name
	profile, ok := database.ConnectionProfile(cfg, name)
	if !ok || len(profile) == 0 {
		return settings, invalid
	}
	// Replicas can override the base database. Even an explicitly empty writer
	// list means no writer in the pinned driver; do not choose the base store.
	for _, key := range []string{"read", "write"} {
		if _, present := profile[key]; present {
			return settings, invalid
		}
	}
	get := func(key, fallback string) (string, bool) {
		value, present := profile[key]
		if !present {
			return fallback, true
		}
		text, ok := value.(string)
		return text, ok && !strings.ContainsRune(text, 0)
	}
	dsn, ok := get("dsn", "")
	if !ok || dsn != "" {
		return settings, invalid
	}
	settings.driver, ok = get("diagnostic_driver", "")
	if !ok || !slices.Contains([]string{"sqlite", "postgres"}, settings.driver) {
		return settings, invalid
	}
	settings.prefix, ok = get("prefix", "")
	if !ok {
		return settings, invalid
	}
	settings.database, ok = get("database", "")
	if !ok || settings.database == "" {
		return settings, invalid
	}
	if settings.driver == "sqlite" {
		if settings.database == ":memory:" || strings.HasPrefix(settings.database, "file:") {
			return settings, invalid
		}
		if !filepath.IsAbs(settings.database) {
			settings.database = filepath.Join(root, settings.database)
		}
		return settings, nil
	}
	for _, field := range []struct {
		key, fallback string
		target        *string
	}{
		{"host", "", &settings.host}, {"username", "", &settings.user},
		{"password", "", &settings.password}, {"schema", "public", &settings.schema},
		{"sslmode", "", &settings.sslmode}, {"timezone", "", &settings.timezone},
	} {
		value, ok := get(field.key, field.fallback)
		if !ok {
			return settings, invalid
		}
		*field.target = value
	}
	if settings.timezone == "" {
		settings.timezone, ok = cfg.Get("app.timezone", "UTC").(string)
		if !ok || settings.timezone == "" || strings.ContainsRune(settings.timezone, 0) {
			return settings, invalid
		}
	}
	settings.port, ok = singleStorePort(profile["port"])
	if !ok || settings.host == "" || settings.user == "" || strings.Contains(settings.host, ",") || !singleStoreSchema.MatchString(settings.schema) ||
		!slices.Contains([]string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}, settings.sslmode) {
		return settings, invalid
	}
	if !singleStorePostgresIdentityMatches(settings) {
		return settings, invalid
	}
	return settings, nil
}

// A schema setting is a PostgreSQL search_path. Support a single unquoted name
// whose spelling survives that interpretation. Lists, quotes, and $user are
// reported as uninspectable instead of choosing a namespace.
var singleStoreSchema = regexp.MustCompile(`^[a-z_][a-z0-9_$]*$`)

func singleStorePort(value any) (string, bool) {
	var port uint64
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String:
		var err error
		port, err = strconv.ParseUint(v.String(), 10, 16)
		// The pinned framework's integer cast detects a leading zero as an
		// octal representation. Only canonical decimal strings have the same
		// interpretation here; unsupported representations remain uninspectable.
		if err != nil || strconv.FormatUint(port, 10) != v.String() {
			return "", false
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() <= 0 {
			return "", false
		}
		port = uint64(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		port = v.Uint()
	default:
		return "", false
	}
	return strconv.FormatUint(port, 10), port > 0 && port <= 65535
}

func singleStorePostgresIdentityMatches(settings singleStoreSettings) bool {
	// Goravel postgres v1.18.0 interpolates these fields into a URI without
	// escaping them. Parse that exact form only to check its meaning; never use
	// it to connect or expose its parse errors. The diagnostic connection below
	// uses escaped components and must identify the same store and credentials.
	runtimeURI := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s&timezone=%s&search_path=%s",
		settings.user, settings.password, settings.host, settings.port, settings.database,
		settings.sslmode, settings.timezone, settings.schema)
	uri, err := url.Parse(runtimeURI)
	if err != nil || uri.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(uri.RawQuery)
	if err != nil || len(query) != 3 {
		return false
	}
	for key, value := range map[string]string{"sslmode": settings.sslmode, "timezone": settings.timezone, "search_path": settings.schema} {
		if values := query[key]; len(values) != 1 || values[0] != value {
			return false
		}
	}
	runtime, err := pgx.ParseConfig(runtimeURI)
	if err != nil {
		return false
	}
	inspection, err := singleStorePostgresConfig(settings)
	return err == nil && runtime.Host == inspection.Host && runtime.Port == inspection.Port &&
		runtime.Database == inspection.Database && runtime.User == inspection.User && runtime.Password == inspection.Password &&
		runtime.RuntimeParams["search_path"] == settings.schema
}

func singleStorePostgresConfig(settings singleStoreSettings) (*pgx.ConnConfig, error) {
	connection := url.URL{
		Scheme: "postgres", User: url.UserPassword(settings.user, settings.password),
		Host: net.JoinHostPort(settings.host, settings.port), Path: "/" + settings.database,
		RawQuery: url.Values{"sslmode": {settings.sslmode}, "connect_timeout": {"5"}}.Encode(),
	}
	config, err := pgx.ParseConfig(connection.String())
	if err != nil {
		return nil, err
	}
	config.RuntimeParams["default_transaction_read_only"] = "on"
	config.RuntimeParams["statement_timeout"] = "5000"
	return config, nil
}
