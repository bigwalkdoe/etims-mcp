package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
)

var kraPinRe = regexp.MustCompile(`^[AP][0-9]{9}[A-Z]$`)

func validKRAPIN(pin string) bool { return kraPinRe.MatchString(pin) }

// Config holds runtime configuration for etims-mcp.
type Config struct {
	Driver        string
	Environment   string // sandbox | production
	KRAPIN        string
	BranchID      string
	DeviceSerial  string
	CMCKey        string
	DigiTaxAPIKey string
	DBPath        string
	HMACSecret    []byte
	Simulated     bool
	AllowProd     bool
}

// ErrMissingSecret is returned when production mode requires a secret that is
// absent or too weak.
var ErrMissingSecret = errors.New("production mode requires a 32+ byte ETIMS_HMAC_SECRET")

// Load reads configuration from environment variables with safe defaults for
// sandbox operation. It never invents secrets.
func Load() (*Config, error) {
	env := os.Getenv("ETIMS_ENV")
	if env == "" {
		env = "sandbox"
	}
	if env != "sandbox" && env != "production" {
		return nil, fmt.Errorf("invalid ETIMS_ENV %q: expected sandbox or production", env)
	}

	allowProd := os.Getenv("ETIMS_ALLOW_PROD") == "1" || os.Getenv("ETIMS_ALLOW_PRODUCTION") == "1"

	secret := os.Getenv("ETIMS_HMAC_SECRET")
	if env == "production" {
		if !allowProd {
			return nil, errors.New("refusing to start in production mode without ETIMS_ALLOW_PROD=1")
		}
		if len(secret) < 32 {
			return nil, ErrMissingSecret
		}
	}

	driver := os.Getenv("ETIMS_DRIVER")
	if driver == "" {
		if os.Getenv("ETIMS_SIMULATED") == "1" {
			driver = "simulated"
		} else {
			driver = "none"
		}
	}

	return &Config{
		Driver:        driver,
		Environment:   env,
		KRAPIN:        os.Getenv("ETIMS_KRA_PIN"),
		BranchID:      os.Getenv("ETIMS_BRANCH_ID"),
		DeviceSerial:  os.Getenv("ETIMS_DEVICE_SERIAL"),
		CMCKey:        os.Getenv("ETIMS_CMC_KEY"),
		DigiTaxAPIKey: os.Getenv("ETIMS_DIGITAX_API_KEY"),
		DBPath:        os.Getenv("ETIMS_DB_PATH"),
		HMACSecret:    []byte(secret),
		Simulated:     os.Getenv("ETIMS_SIMULATED") == "1" || driver == "simulated",
		AllowProd:     allowProd,
	}, nil
}

// RequireSecret returns an error if no HMAC secret is configured. Every write
// tool must have a non-empty secret in production; sandbox simulations may
// run without one but are explicitly labeled.
func (c *Config) RequireSecret() error {
	if len(c.HMACSecret) == 0 {
		return errors.New("ETIMS_HMAC_SECRET is required")
	}
	return nil
}

// Validate enforces cross-field constraints.
func (c *Config) Validate() error {
	if c.Environment == "production" && !c.AllowProd {
		return errors.New("production mode requires ETIMS_ALLOW_PROD=1")
	}
	if c.Environment == "production" && len(c.HMACSecret) < 32 {
		return ErrMissingSecret
	}
	if c.KRAPIN == "" {
		return errors.New("ETIMS_KRA_PIN is required")
	}
	if !validKRAPIN(c.KRAPIN) {
		return fmt.Errorf("ETIMS_KRA_PIN %q is invalid: expected ^[AP][0-9]{9}[A-Z]$", c.KRAPIN)
	}
	if c.BranchID == "" {
		return errors.New("ETIMS_BRANCH_ID is required")
	}
	switch c.Driver {
	case "simulated", "oscu", "digitax", "none", "":
		// ok
	default:
		return fmt.Errorf("invalid ETIMS_DRIVER %q: expected simulated, oscu, digitax, or none", c.Driver)
	}
	if c.Driver == "oscu" && c.DeviceSerial == "" {
		return errors.New("ETIMS_DEVICE_SERIAL is required for oscu driver")
	}
	if c.Driver == "digitax" && c.DigiTaxAPIKey == "" {
		return errors.New("ETIMS_DIGITAX_API_KEY is required for digitax driver")
	}
	return nil
}
