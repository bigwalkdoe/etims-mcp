package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver"
	"github.com/bigwalkdoe/etims-mcp/internal/fiscal"
)

const registerItemTool = "register_etims_item"

// ItemService handles two-phase item registration.
type ItemService struct {
	drv        driver.Driver
	guard      *fiscal.Guard
	driverName string
	env        string
	simulated  bool
}

func NewItem(cfg *config.Config, drv driver.Driver) *ItemService {
	var g *fiscal.Guard
	if len(cfg.HMACSecret) >= 32 {
		g = fiscal.NewGuard(string(cfg.HMACSecret))
	}
	return &ItemService{drv: drv, guard: g, driverName: cfg.Driver, env: cfg.Environment, simulated: cfg.Simulated || cfg.Driver == "simulated"}
}

type ItemPreviewResult struct {
	Status            string         `json:"status"`
	ConfirmationToken string         `json:"confirmation_token"`
	Payload           map[string]any `json:"payload"`
	Simulated         bool           `json:"simulated"`
	NextStep          string         `json:"next_step"`
}

func (s *ItemService) Preview(ctx context.Context, raw []byte) (*ItemPreviewResult, error) {
	if s.guard == nil {
		return nil, fmt.Errorf("HMAC secret required: set ETIMS_HMAC_SECRET to 32+ bytes")
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("invalid payload_json: %w", err)
	}
	canonical, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	token, err := s.guard.IssueToken(registerItemTool, s.driverName, s.env, canonical)
	if err != nil {
		return nil, err
	}
	return &ItemPreviewResult{
		Status:            "DRY_RUN_PREVIEW",
		ConfirmationToken: token,
		Payload:           payload,
		Simulated:         s.simulated,
		NextStep:          "Review, then call register_etims_item with dry_run=false and this confirmation_token.",
	}, nil
}

func (s *ItemService) Submit(ctx context.Context, raw []byte, token string) (any, error) {
	if s.guard == nil {
		return nil, fmt.Errorf("HMAC secret required: set ETIMS_HMAC_SECRET to 32+ bytes")
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("invalid payload_json: %w", err)
	}
	canonical, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if err := s.guard.VerifyToken(token, registerItemTool, s.driverName, s.env, canonical); err != nil {
		return nil, err
	}
	if s.drv == nil {
		return nil, fmt.Errorf("register_etims_item not implemented: no driver configured")
	}
	res, err := s.drv.RegisterItem(ctx, raw)
	if err != nil {
		return nil, err
	}
	return res, nil
}
