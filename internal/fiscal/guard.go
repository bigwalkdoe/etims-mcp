package fiscal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	tokenVersion = "v1"
	defaultTTL   = 10 * time.Minute
)

// Guard issues and verifies short-lived HMAC confirmation tokens bound to a
// tool, driver, environment, and the canonical invoice payload.
type Guard struct {
	secret []byte
	ttl    time.Duration
}

// NewGuard creates a guard with a 10-minute TTL.
func NewGuard(secret string) *Guard {
	return NewGuardWithTTL(secret, defaultTTL)
}

// NewGuardWithTTL creates a guard with an explicit TTL (negative TTL yields
// tokens that are immediately expired, useful for tests).
func NewGuardWithTTL(secret string, ttl time.Duration) *Guard {
	return &Guard{secret: []byte(secret), ttl: ttl}
}

type claims struct {
	V             int64  `json:"v"`
	Tool           string `json:"tool"`
	Driver         string `json:"driver"`
	Environment    string `json:"env"`
	PayloadSHA256 string `json:"payload_sha256"`
	Exp            int64  `json:"exp"`
}

// IssueToken signs a confirmation token for the given context and canonical
// payload bytes.
func (g *Guard) IssueToken(tool, driver, env string, canonicalPayload []byte) (string, error) {
	if len(g.secret) == 0 {
		return "", fmt.Errorf("HMAC secret is required to issue tokens")
	}
	sum := sha256.Sum256(canonicalPayload)
	c := claims{
		V:             1,
		Tool:           tool,
		Driver:         driver,
		Environment:    env,
		PayloadSHA256: hex.EncodeToString(sum[:]),
		Exp:            time.Now().Add(g.ttl).Unix(),
	}
	claimsJSON, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	mac := g.sign(claimsJSON)
	token := tokenVersion + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON) + "." +
		base64.RawURLEncoding.EncodeToString(mac)
	return token, nil
}

// VerifyToken checks expiry, signature, context binding, and payload hash.
// It returns an error for any mismatch or malformed token.
func (g *Guard) VerifyToken(token, tool, driver, env string, canonicalPayload []byte) error {
	if len(g.secret) == 0 {
		return fmt.Errorf("HMAC secret is required to verify tokens")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != tokenVersion {
		return fmt.Errorf("malformed confirmation_token")
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("malformed confirmation_token: bad claims encoding")
	}
	mac, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("malformed confirmation_token: bad signature encoding")
	}
	expected := g.sign(claimsJSON)
	if !hmac.Equal(mac, expected) {
		return fmt.Errorf("confirmation_token signature mismatch")
	}

	var c claims
	if err := json.Unmarshal(claimsJSON, &c); err != nil {
		return fmt.Errorf("malformed confirmation_token: bad claims")
	}
	if time.Now().Unix() > c.Exp {
		return fmt.Errorf("confirmation_token expired; re-run with dry_run=true")
	}
	if c.Tool != tool || c.Driver != driver || c.Environment != env {
		return fmt.Errorf("confirmation_token does not match tool/driver/environment")
	}
	sum := sha256.Sum256(canonicalPayload)
	if c.PayloadSHA256 != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("confirmation_token does not match invoice payload")
	}
	return nil
}

func (g *Guard) sign(claimsJSON []byte) []byte {
	mac := hmac.New(sha256.New, g.secret)
	mac.Write(claimsJSON)
	return mac.Sum(nil)
}
