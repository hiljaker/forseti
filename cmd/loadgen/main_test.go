package main

import (
	"testing"

	"github.com/hiljaker/forsetti/internal/platform/config"
)

func TestValidateLoadgenEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		appEnv  config.AppEnv
		allow   string
		dbURL   string
		wantErr bool
	}{
		{name: "development", appEnv: config.AppEnvDevelopment},
		{name: "production blocked", appEnv: config.AppEnvProduction, wantErr: true},
		{name: "production allow without database", appEnv: config.AppEnvProduction, allow: "true", wantErr: true},
		{name: "production allow with database", appEnv: config.AppEnvProduction, allow: "true", dbURL: "postgres://example", wantErr: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("ALLOW_LOADGEN", test.allow)
			t.Setenv("DATABASE_URL", test.dbURL)
			err := validateLoadgenEnvironment(test.appEnv)
			if test.wantErr && err == nil {
				t.Fatal("validateLoadgenEnvironment() error = nil, want error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("validateLoadgenEnvironment() error = %v, want nil", err)
			}
		})
	}
}
