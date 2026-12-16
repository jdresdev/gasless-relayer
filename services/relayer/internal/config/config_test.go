package config

import (
	"log/slog"
	"strings"
	"testing"
)

const validDatabaseURL = "postgres://gasless:gasless@127.0.0.1:5432/gasless"

func envFrom(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"DATABASE_URL": validDatabaseURL}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != validDatabaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, validDatabaseURL)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
}

func TestLoadLogLevel(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"DATABASE_URL": validDatabaseURL,
		"LOG_LEVEL":    "debug",
	}))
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
			env:     map[string]string{},
			wantErr: []string{"DATABASE_URL: required"},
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
