package catalogue

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/jackc/pgx/v5"
	"github.com/subosito/gotenv"
)

type singleStoreSettings struct {
	driver, database, host, port, user, password, schema, sslmode string
}

// Resolve the generated database configuration's supported connections without
// executing config, framework facades, providers, or a runtime driver factory.
func singleStoreConfiguration(root string) (singleStoreSettings, *errs.Error) {
	invalid := errs.New(errs.Invalid, "core.module.inspection_config", "")
	values, err := singleStoreEnvironment(root)
	if err != nil {
		return singleStoreSettings{}, invalid
	}
	get := func(key, fallback string) string {
		if value, found := os.LookupEnv(key); found {
			return value
		}
		if value, found := values[key]; found {
			return value
		}
		return fallback
	}
	settings := singleStoreSettings{driver: get("DB_CONNECTION", "sqlite")}
	switch settings.driver {
	case "sqlite":
		settings.database = get("DB_DATABASE", "storage/database.sqlite")
		if settings.database == "" {
			settings.database = "storage/database.sqlite"
		}
		if strings.ContainsRune(settings.database, 0) || settings.database == ":memory:" || strings.HasPrefix(settings.database, "file:") {
			return settings, invalid
		}
		if !filepath.IsAbs(settings.database) {
			settings.database = filepath.Join(root, settings.database)
		}
	case "postgres":
		settings.host, settings.port = get("DB_HOST", ""), get("DB_PORT", "5432")
		settings.database = get("DB_DATABASE", "")
		settings.user, settings.password = get("DB_USERNAME", ""), get("DB_PASSWORD", "")
		settings.schema, settings.sslmode = get("DB_SCHEMA", "public"), get("DB_SSLMODE", "disable")
		if settings.schema == "" {
			settings.schema = "public"
		}
		if settings.sslmode == "" {
			settings.sslmode = "disable"
		}
		port, err := strconv.ParseUint(settings.port, 10, 16)
		if err != nil || port == 0 || settings.host == "" || settings.database == "" || !slices.Contains([]string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}, settings.sslmode) {
			return settings, invalid
		}
		for _, value := range []string{settings.host, settings.database, settings.user, settings.password, settings.schema} {
			if strings.ContainsRune(value, 0) {
				return settings, invalid
			}
		}
	default:
		return singleStoreSettings{}, invalid
	}
	return settings, nil
}

func singleStoreEnvironment(root string) (map[string]string, error) {
	absolute, err := inventoryRoot(root)
	if err != nil {
		return nil, err
	}
	info, err := inventoryPathInfo(absolute, ".env")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("environment input is not a regular file")
	}
	directory, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	file, err := directory.Open(".env")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.New("environment input changed while reading")
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("environment input exceeds its size limit")
	}
	values, err := gotenv.StrictParse(bytes.NewReader(raw))
	return values, err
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
