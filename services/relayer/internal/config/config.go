// Package config loads and validates the relayer configuration from
// environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
)

// Secret is a sensitive value that never renders its content through fmt,
// JSON or slog. Reveal is the only way to read it.
type Secret string

const redacted = "[REDACTED]"

// Reveal returns the underlying value.
func (s Secret) Reveal() string { return string(s) }

// String implements fmt.Stringer.
func (Secret) String() string { return redacted }

// GoString implements fmt.GoStringer, used by %#v.
func (Secret) GoString() string { return redacted }

// MarshalText implements encoding.TextMarshaler.
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// MarshalJSON implements json.Marshaler.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

var privateKeyPattern = regexp.MustCompile(`^(0x)?[0-9a-fA-F]{64}$`)

// Config is the validated relayer configuration.
type Config struct {
	// DatabaseURL is the Postgres connection string (DATABASE_URL).
	DatabaseURL string
	// RelayerPrivateKey is the hex-encoded secp256k1 key of the relayer
	// account (RELAYER_PRIVATE_KEY), with or without a 0x prefix.
	RelayerPrivateKey Secret
	// LogLevel is the minimum level of emitted log records (LOG_LEVEL).
	LogLevel slog.Level
}

// Load reads the configuration through getenv and validates it. getenv is
// os.Getenv in production and a map lookup in tests. All validation errors
// are reported together.
func Load(getenv func(string) string) (Config, error) {
	var cfg Config
	var errs []error

	cfg.DatabaseURL = strings.TrimSpace(getenv("DATABASE_URL"))
	if err := validateDatabaseURL(cfg.DatabaseURL); err != nil {
		errs = append(errs, fmt.Errorf("DATABASE_URL: %w", err))
	}

	cfg.RelayerPrivateKey = Secret(strings.TrimSpace(getenv("RELAYER_PRIVATE_KEY")))
	if err := validatePrivateKey(cfg.RelayerPrivateKey.Reveal()); err != nil {
		errs = append(errs, fmt.Errorf("RELAYER_PRIVATE_KEY: %w", err))
	}

	cfg.LogLevel = slog.LevelInfo
	if v := strings.TrimSpace(getenv("LOG_LEVEL")); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func validateDatabaseURL(raw string) error {
	if raw == "" {
		return errors.New("required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("not a valid URL")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("scheme must be postgres or postgresql, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	return nil
}

// validatePrivateKey checks the format only. The error never includes the
// value.
func validatePrivateKey(raw string) error {
	if raw == "" {
		return errors.New("required")
	}
	if !privateKeyPattern.MatchString(raw) {
		return errors.New("must be 32 bytes of hex, optionally prefixed with 0x")
	}
	return nil
}
