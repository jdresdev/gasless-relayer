// Package config loads and validates the relayer configuration from
// environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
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

	// RPCURL is the JSON-RPC endpoint used to read the chain and broadcast transactions (RPC_URL).
	RPCURL string
	// ChainID is the chain the relayer must be connected to (CHAIN_ID).
	ChainID *big.Int
	// ForwarderAddress is the deployed forwarder the relayer calls (FORWARDER_ADDRESS).
	ForwarderAddress common.Address
	// MaxFeePerGas is the ceiling for the max fee per gas, in wei (MAX_FEE_PER_GAS_WEI). It has no default:
	// it caps what a transaction can cost, so the operator must choose it.
	MaxFeePerGas *big.Int
	// MinTip is the lowest max priority fee per gas the relayer offers, in wei (MIN_TIP_WEI).
	MinTip *big.Int
	// GasBufferPercent is added on top of the estimated gas (GAS_BUFFER_PERCENT).
	GasBufferPercent uint64
	// Confirmations is how many blocks, counting the one that includes the transaction, must exist before
	// an attempt counts as mined (CONFIRMATIONS).
	Confirmations uint64
	// PollInterval is the time between two passes of the worker loop (POLL_INTERVAL).
	PollInterval time.Duration
}

const (
	defaultMinTipWei        = "1000000000" // 1 gwei
	defaultGasBufferPercent = 20
	defaultConfirmations    = 1
	defaultPollInterval     = 2 * time.Second
)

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

	cfg.RPCURL = strings.TrimSpace(getenv("RPC_URL"))
	if err := validateRPCURL(cfg.RPCURL); err != nil {
		errs = append(errs, fmt.Errorf("RPC_URL: %w", err))
	}

	var err error
	if cfg.ChainID, err = parsePositiveInt(getenv("CHAIN_ID"), "", false); err != nil {
		errs = append(errs, fmt.Errorf("CHAIN_ID: %w", err))
	}

	forwarder := strings.TrimSpace(getenv("FORWARDER_ADDRESS"))
	switch {
	case forwarder == "":
		errs = append(errs, errors.New("FORWARDER_ADDRESS: required"))
	case !common.IsHexAddress(forwarder) || !strings.HasPrefix(forwarder, "0x"):
		errs = append(errs, errors.New("FORWARDER_ADDRESS: must be a 0x-prefixed 20-byte hex address"))
	default:
		cfg.ForwarderAddress = common.HexToAddress(forwarder)
		if cfg.ForwarderAddress == (common.Address{}) {
			errs = append(errs, errors.New("FORWARDER_ADDRESS: must not be the zero address"))
		}
	}

	if cfg.MaxFeePerGas, err = parsePositiveInt(getenv("MAX_FEE_PER_GAS_WEI"), "", false); err != nil {
		errs = append(errs, fmt.Errorf("MAX_FEE_PER_GAS_WEI: %w", err))
	}
	if cfg.MinTip, err = parsePositiveInt(getenv("MIN_TIP_WEI"), defaultMinTipWei, true); err != nil {
		errs = append(errs, fmt.Errorf("MIN_TIP_WEI: %w", err))
	} else if cfg.MaxFeePerGas != nil && cfg.MinTip.Cmp(cfg.MaxFeePerGas) > 0 {
		errs = append(errs, errors.New("MIN_TIP_WEI: must not exceed MAX_FEE_PER_GAS_WEI"))
	}

	if cfg.GasBufferPercent, err = parseUint(getenv("GAS_BUFFER_PERCENT"), defaultGasBufferPercent, 0, 100); err != nil {
		errs = append(errs, fmt.Errorf("GAS_BUFFER_PERCENT: %w", err))
	}
	if cfg.Confirmations, err = parseUint(getenv("CONFIRMATIONS"), defaultConfirmations, 1, 64); err != nil {
		errs = append(errs, fmt.Errorf("CONFIRMATIONS: %w", err))
	}

	cfg.PollInterval = defaultPollInterval
	if v := strings.TrimSpace(getenv("POLL_INTERVAL")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, errors.New("POLL_INTERVAL: must be a positive duration such as 2s"))
		} else {
			cfg.PollInterval = d
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func validateRPCURL(raw string) error {
	if raw == "" {
		return errors.New("required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("not a valid URL")
	}
	switch u.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return fmt.Errorf("scheme must be http, https, ws or wss, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	return nil
}

// parsePositiveInt parses a base-10 integer greater than zero. An empty value yields def when allowDefault is
// set, and is an error otherwise.
func parsePositiveInt(raw, def string, allowDefault bool) (*big.Int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if !allowDefault {
			return nil, errors.New("required")
		}
		raw = def
	}
	n, ok := new(big.Int).SetString(raw, 10)
	if !ok || n.Sign() <= 0 {
		return nil, errors.New("must be a positive integer")
	}
	return n, nil
}

// parseUint parses a base-10 unsigned integer within [min, max]; an empty value yields def.
func parseUint(raw string, def, min, max uint64) (uint64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n < min || n > max {
		return 0, fmt.Errorf("must be an integer between %d and %d", min, max)
	}
	return n, nil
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
