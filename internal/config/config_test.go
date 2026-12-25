package config

import (
	"os"
	"testing"
)

func setenv(t *testing.T, k, v string) {
	t.Helper()
	os.Setenv(k, v)
	t.Cleanup(func() { os.Unsetenv(k) })
}

func TestLoadSandboxDefaults(t *testing.T) {
	setenv(t, "ETIMS_ENV", "sandbox")
	setenv(t, "ETIMS_DRIVER", "simulated")
	setenv(t, "ETIMS_KRA_PIN", "P051234567X")
	setenv(t, "ETIMS_BRANCH_ID", "00")
	setenv(t, "ETIMS_HMAC_SECRET", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() sandbox error: %v", err)
	}
	if cfg.Environment != "sandbox" {
		t.Errorf("environment = %q, want sandbox", cfg.Environment)
	}
	if cfg.Driver != "simulated" {
		t.Errorf("driver = %q, want simulated", cfg.Driver)
	}
}

func TestLoadProductionRequiresAllowProd(t *testing.T) {
	setenv(t, "ETIMS_ENV", "production")
	setenv(t, "ETIMS_ALLOW_PROD", "")
	setenv(t, "ETIMS_ALLOW_PRODUCTION", "")
	setenv(t, "ETIMS_HMAC_SECRET", "01234567890123456789012345678901")
	setenv(t, "ETIMS_KRA_PIN", "P051234567X")
	setenv(t, "ETIMS_BRANCH_ID", "00")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for production without ETIMS_ALLOW_PROD=1")
	}
}

func TestLoadProductionRequiresStrongSecret(t *testing.T) {
	setenv(t, "ETIMS_ENV", "production")
	setenv(t, "ETIMS_ALLOW_PROD", "1")
	setenv(t, "ETIMS_HMAC_SECRET", "short")
	setenv(t, "ETIMS_KRA_PIN", "P051234567X")
	setenv(t, "ETIMS_BRANCH_ID", "00")

	_, err := Load()
	if err != ErrMissingSecret {
		t.Errorf("expected ErrMissingSecret, got %v", err)
	}
}

func TestLoadProductionOKWithStrongSecret(t *testing.T) {
	setenv(t, "ETIMS_ENV", "production")
	setenv(t, "ETIMS_ALLOW_PROD", "1")
	setenv(t, "ETIMS_ALLOW_PRODUCTION", "")
	setenv(t, "ETIMS_HMAC_SECRET", "01234567890123456789012345678901")
	setenv(t, "ETIMS_KRA_PIN", "P051234567X")
	setenv(t, "ETIMS_BRANCH_ID", "00")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if !cfg.AllowProd {
		t.Error("expected AllowProd true")
	}
}

func TestValidateMissingPIN(t *testing.T) {
	cfg := &Config{Environment: "sandbox"}
	if err := cfg.Validate(); err == nil {
		t.Error("expected validation error for missing KRA PIN")
	}
}

func TestValidateInvalidPINFormat(t *testing.T) {
	cfg := &Config{Environment: "sandbox", Driver: "simulated", KRAPIN: "bad", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901")}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for invalid KRA PIN format")
	}
}

func TestValidateInvalidDriver(t *testing.T) {
	cfg := &Config{Environment: "sandbox", Driver: "bogus", KRAPIN: "P051234567X", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901")}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for invalid driver")
	}
}

func TestValidateOSCURequiresDeviceSerial(t *testing.T) {
	cfg := &Config{Environment: "sandbox", Driver: "oscu", KRAPIN: "P051234567X", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901")}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing device serial")
	}
	cfg.DeviceSerial = "SERIAL"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateDigiTaxRequiresAPIKey(t *testing.T) {
	cfg := &Config{Environment: "sandbox", Driver: "digitax", KRAPIN: "P051234567X", BranchID: "00", HMACSecret: []byte("01234567890123456789012345678901")}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for missing digitax api key")
	}
	cfg.DigiTaxAPIKey = "key"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}
