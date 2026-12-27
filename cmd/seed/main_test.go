package main

import (
	"testing"

	"github.com/hiljaker/forsetti/internal/platform/config"
)

func TestShouldSeedDemoData(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{value: "", want: true},
		{value: "true", want: true},
		{value: "false", want: false},
		{value: "invalid", want: true},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			t.Setenv("SEED_DEMO_DATA", test.value)
			if got := shouldSeedDemoData(); got != test.want {
				t.Errorf("shouldSeedDemoData(%q) = %v, want %v", test.value, got, test.want)
			}
		})
	}
}

func TestValidateSeedEnvironment(t *testing.T) {
	tests := []struct {
		name     string
		appEnv   config.AppEnv
		allow    string
		password string
		wantErr  bool
	}{
		{name: "development", appEnv: config.AppEnvDevelopment},
		{name: "production blocked", appEnv: config.AppEnvProduction, wantErr: true},
		{name: "production explicit allow without password", appEnv: config.AppEnvProduction, allow: "true", wantErr: true},
		{name: "production explicit allow with password", appEnv: config.AppEnvProduction, allow: "true", password: "secret", wantErr: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("ALLOW_DEMO_SEED", test.allow)
			t.Setenv("SEED_PASSWORD", test.password)

			err := validateSeedEnvironment(test.appEnv)
			if test.wantErr && err == nil {
				t.Fatal("validateSeedEnvironment() error = nil, want error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("validateSeedEnvironment() error = %v, want nil", err)
			}
		})
	}
}
