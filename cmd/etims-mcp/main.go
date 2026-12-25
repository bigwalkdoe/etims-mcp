package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"regexp"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver"
	"github.com/bigwalkdoe/etims-mcp/internal/driver/simulated"
	"github.com/bigwalkdoe/etims-mcp/internal/service"
	"github.com/bigwalkdoe/etims-mcp/internal/store"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var kraPinRegex = regexp.MustCompile(`^[AP][0-9]{9}[A-Z]$`)

type InvoicePayload struct {
	IdempotencyKey string `json:"idempotency_key"`
	CustomerPIN    string `json:"customer_pin,omitempty"`
	CustomerName   string `json:"customer_name,omitempty"`
	PaymentType    string `json:"payment_type"`
}

// Server builds the MCP server with a service. A nil service means every fiscal
// write tool fails closed.
func Server(cfg *config.Config, svc *service.InvoiceService, drv driver.Driver) *server.MCPServer {
	s := server.NewMCPServer("etims-mcp", "0.1.0")

	s.AddTool(mcp.NewTool("verify_kra_pin",
		mcp.WithDescription("Validate a Kenyan KRA PIN via the configured driver."),
		mcp.WithString("kra_pin", mcp.Required(), mcp.Description("11-character KRA PIN, e.g. P051234567X")),
	), handleVerifyPIN(drv))

	s.AddTool(mcp.NewTool("generate_etims_invoice",
		mcp.WithDescription("Preview (dry_run=true) or submit (dry_run=false) a KRA eTIMS fiscal tax invoice."),
		mcp.WithString("payload_json", mcp.Required(), mcp.Description("JSON invoice payload")),
		mcp.WithBoolean("dry_run", mcp.Description("When true (default), preview only")),
		mcp.WithString("confirmation_token", mcp.Description("HMAC token returned by dry_run=true")),
	), handleGenerateInvoice(svc))

	return s
}

func handleVerifyPIN(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		pin, ok := arguments["kra_pin"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: kra_pin"), nil
		}
		if !kraPinRegex.MatchString(pin) {
			return mcp.NewToolResultError("invalid KRA PIN format: expected ^[AP][0-9]{9}[A-Z]$"), nil
		}
		if drv == nil {
			return mcp.NewToolResultError("verify_kra_pin not implemented: no driver configured"), nil
		}
		res, err := drv.VerifyPIN(context.Background(), pin)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("pin verification failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleGenerateInvoice(svc *service.InvoiceService) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		if svc == nil {
			return mcp.NewToolResultError("generate_etims_invoice not implemented: no service configured"), nil
		}
		raw, ok := arguments["payload_json"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: payload_json"), nil
		}
		dryRun := true
		if v, ok := arguments["dry_run"].(bool); ok {
			dryRun = v
		}
		token, _ := arguments["confirmation_token"].(string)

		if dryRun {
			res, err := svc.Preview(context.Background(), []byte(raw))
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			out, _ := json.MarshalIndent(res, "", "  ")
			return mcp.NewToolResultText(string(out)), nil
		}

		res, err := svc.Submit(context.Background(), []byte(raw), token)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func newDriver(cfg *config.Config) driver.Driver {
	switch cfg.Driver {
	case "simulated":
		return simulated.New()
	default:
		// kra_oscu and digitax are not wired yet (Task 6); fail closed.
		return nil
	}
}

func openStore(cfg *config.Config) store.Store {
	path := cfg.DBPath
	if path == "" {
		path = "etims.db"
	}
	st, err := store.Open(context.Background(), path)
	if err != nil {
		log.Fatalf("store open error: %v", err)
	}
	return st
}

func main() {
	useStdio := flag.Bool("stdio", true, "Run MCP server over stdio")
	allowProd := flag.Bool("allow-prod", false, "Allow live KRA production submissions")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}
	if *allowProd {
		cfg.AllowProd = true
	}
	if err := cfg.Validate(); err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	drv := newDriver(cfg)
	st := openStore(cfg)
	defer st.Close()

	svc := service.New(cfg, drv, st)
	s := Server(cfg, svc, drv)

	if *useStdio {
		if err := server.ServeStdio(s); err != nil {
			log.Fatalf("stdio server error: %v", err)
		}
	}
}
