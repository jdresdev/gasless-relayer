package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

const (
	validDatabaseURL = "postgres://gasless:gasless@127.0.0.1:5432/gasless"
	// Throwaway key, not used anywhere.
	validPrivateKey = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
)

func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":        validDatabaseURL,
		"RELAYER_PRIVATE_KEY": validPrivateKey,
		"RPC_URL":             "https://sepolia.example.org/key",
		"CHAIN_ID":            "11155111",
		"FORWARDER_ADDRESS":   "0x1111111111111111111111111111111111111111",
		"MAX_FEE_PER_GAS_WEI": "50000000000",
	}
}

func envFrom(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != validDatabaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, validDatabaseURL)
	}
	if got := cfg.RelayerPrivateKey.Reveal(); got != validPrivateKey {
		t.Errorf("RelayerPrivateKey = %q, want %q", got, validPrivateKey)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
}

func TestLoadLogLevel(t *testing.T) {
	env := validEnv()
	env["LOG_LEVEL"] = "debug"
	cfg, err := Load(envFrom(env))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelDebug)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr []string
	}{
		{
			name:    "missing database url",
			env:     map[string]string{"RELAYER_PRIVATE_KEY": validPrivateKey},
			wantErr: []string{"DATABASE_URL: required"},
		},
		{
			name:    "missing private key",
			env:     map[string]string{"DATABASE_URL": validDatabaseURL},
			wantErr: []string{"RELAYER_PRIVATE_KEY: required"},
		},
		{
			name:    "private key too short",
			env:     map[string]string{"DATABASE_URL": validDatabaseURL, "RELAYER_PRIVATE_KEY": "0xabcd"},
			wantErr: []string{"RELAYER_PRIVATE_KEY: must be 32 bytes of hex"},
		},
		{
			name: "private key not hex",
			env: map[string]string{
				"DATABASE_URL":        validDatabaseURL,
				"RELAYER_PRIVATE_KEY": strings.Repeat("zz", 32),
			},
			wantErr: []string{"RELAYER_PRIVATE_KEY: must be 32 bytes of hex"},
		},
		{
			name:    "wrong scheme",
			env:     map[string]string{"DATABASE_URL": "mysql://localhost/gasless"},
			wantErr: []string{"DATABASE_URL: scheme must be postgres"},
		},
		{
			name:    "missing host",
			env:     map[string]string{"DATABASE_URL": "postgres:///gasless"},
			wantErr: []string{"DATABASE_URL: missing host"},
		},
		{
			name:    "unparsable url does not leak credentials",
			env:     map[string]string{"DATABASE_URL": "postgres://user:s3cret@host:bad/db"},
			wantErr: []string{"DATABASE_URL: not a valid URL"},
		},
		{
			name: "all errors reported together",
			env:  map[string]string{"LOG_LEVEL": "loud"},
			wantErr: []string{
				"DATABASE_URL: required",
				"RELAYER_PRIVATE_KEY: required",
				"LOG_LEVEL:",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(envFrom(tt.env))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			for _, want := range tt.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load() error = %q, want it to contain %q", err, want)
				}
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("Load() error = %q leaks the database password", err)
			}
		})
	}
}

func TestLoadAcceptsPrefixedPrivateKey(t *testing.T) {
	env := validEnv()
	env["RELAYER_PRIVATE_KEY"] = "0x" + validPrivateKey
	if _, err := Load(envFrom(env)); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoadInvalidPrivateKeyDoesNotLeak(t *testing.T) {
	bad := "0x" + strings.Repeat("zz", 32)
	env := validEnv()
	env["RELAYER_PRIVATE_KEY"] = bad
	_, err := Load(envFrom(env))
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if strings.Contains(err.Error(), bad) {
		t.Errorf("Load() error = %q leaks the private key", err)
	}
}

func TestPrivateKeyIsRedacted(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	js, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var logs strings.Builder
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("config", slog.Any("config", cfg), slog.Any("key", cfg.RelayerPrivateKey))

	outputs := map[string]string{
		"%v":   fmt.Sprintf("%v", cfg),
		"%+v":  fmt.Sprintf("%+v", cfg),
		"%#v":  fmt.Sprintf("%#v", cfg),
		"%s":   fmt.Sprintf("[%s]", cfg.RelayerPrivateKey),
		"json": string(js),
		"slog": logs.String(),
	}
	for name, out := range outputs {
		if strings.Contains(out, validPrivateKey) {
			t.Errorf("%s output leaks the private key: %s", name, out)
		}
	}
}

func TestLoadChainSettings(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.RPCURL != "https://sepolia.example.org/key" {
		t.Errorf("RPCURL = %q", cfg.RPCURL)
	}
	if cfg.ChainID.String() != "11155111" {
		t.Errorf("ChainID = %v, want 11155111", cfg.ChainID)
	}
	if got := cfg.ForwarderAddress.Hex(); !strings.EqualFold(got, "0x1111111111111111111111111111111111111111") {
		t.Errorf("ForwarderAddress = %s", got)
	}
	if cfg.MaxFeePerGas.String() != "50000000000" {
		t.Errorf("MaxFeePerGas = %v, want 50000000000", cfg.MaxFeePerGas)
	}
	if cfg.MinTip.String() != "1000000000" {
		t.Errorf("MinTip = %v, want the 1 gwei default", cfg.MinTip)
	}
	if cfg.GasBufferPercent != 20 || cfg.Confirmations != 1 || cfg.PollInterval != 2*time.Second {
		t.Errorf("defaults = %d, %d, %v; want 20, 1, 2s", cfg.GasBufferPercent, cfg.Confirmations, cfg.PollInterval)
	}
}

func TestLoadOverridesOptionalSettings(t *testing.T) {
	env := validEnv()
	env["MIN_TIP_WEI"] = "5"
	env["GAS_BUFFER_PERCENT"] = "0"
	env["CONFIRMATIONS"] = "3"
	env["POLL_INTERVAL"] = "500ms"
	cfg, err := Load(envFrom(env))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MinTip.String() != "5" || cfg.GasBufferPercent != 0 || cfg.Confirmations != 3 || cfg.PollInterval != 500*time.Millisecond {
		t.Errorf("got %v, %d, %d, %v", cfg.MinTip, cfg.GasBufferPercent, cfg.Confirmations, cfg.PollInterval)
	}
}

func TestLoadRejectsBadChainSettings(t *testing.T) {
	tests := []struct {
		name    string
		key     string // variable to change; empty value removes it
		value   string
		wantErr string
	}{
		{"missing rpc url", "RPC_URL", "", "RPC_URL: required"},
		{"rpc url scheme", "RPC_URL", "ftp://node", "RPC_URL: scheme must be"},
		{"missing chain id", "CHAIN_ID", "", "CHAIN_ID: required"},
		{"chain id zero", "CHAIN_ID", "0", "CHAIN_ID: must be a positive integer"},
		{"chain id not a number", "CHAIN_ID", "sepolia", "CHAIN_ID: must be a positive integer"},
		{"missing forwarder", "FORWARDER_ADDRESS", "", "FORWARDER_ADDRESS: required"},
		{"forwarder malformed", "FORWARDER_ADDRESS", "0x1234", "FORWARDER_ADDRESS: must be a 0x-prefixed"},
		{"forwarder zero address", "FORWARDER_ADDRESS", "0x0000000000000000000000000000000000000000", "must not be the zero address"},
		{"missing fee ceiling", "MAX_FEE_PER_GAS_WEI", "", "MAX_FEE_PER_GAS_WEI: required"},
		{"fee ceiling negative", "MAX_FEE_PER_GAS_WEI", "-1", "MAX_FEE_PER_GAS_WEI: must be a positive integer"},
		{"tip above ceiling", "MIN_TIP_WEI", "50000000001", "MIN_TIP_WEI: must not exceed"},
		{"gas buffer too large", "GAS_BUFFER_PERCENT", "101", "GAS_BUFFER_PERCENT: must be an integer between 0 and 100"},
		{"confirmations zero", "CONFIRMATIONS", "0", "CONFIRMATIONS: must be an integer between 1 and 64"},
		{"poll interval not a duration", "POLL_INTERVAL", "fast", "POLL_INTERVAL: must be a positive duration"},
		{"poll interval zero", "POLL_INTERVAL", "0s", "POLL_INTERVAL: must be a positive duration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			if tt.value == "" {
				delete(env, tt.key)
			} else {
				env[tt.key] = tt.value
			}
			_, err := Load(envFrom(env))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
