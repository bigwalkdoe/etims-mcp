package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"regexp"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver"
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

// Server builds the MCP server with a config and optional driver. A nil driver
// means every fiscal tool fails closed.
func Server(cfg *config.Config, drv driver.Driver) *server.MCPServer {
	s := server.NewMCPServer("etims-mcp", "0.1.0")

	s.AddTool(mcp.NewTool("verify_kra_pin",
		mcp.WithDescription("Validate a Kenyan KRA PIN (fail-closed until a driver is wired)."),
		mcp.WithString("kra_pin", mcp.Required(), mcp.Description("11-character KRA PIN, e.g. P051234567X")),
	), handleVerifyPIN(drv))

	s.AddTool(mcp.NewTool("generate_etims_invoice",
		mcp.WithDescription("Preview or submit a KRA eTIMS fiscal invoice (fail-closed until a driver is wired)."),
		mcp.WithString("payload_json", mcp.Required(), mcp.Description("JSON invoice payload")),
		mcp.WithBoolean("dry_run", mcp.Description("When true (default), preview only")),
		mcp.WithString("confirmation_token", mcp.Description("HMAC token returned by dry_run=true")),
	), handleGenerateInvoice(drv))

	return s
}

// handleVerifyPIN returns the verify_kra_pin tool handler. A nil driver fails
// closed with a not-implemented error.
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
		res, err := drv.VerifyPIN(nil, pin)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("pin verification failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

// handleGenerateInvoice returns the generate_etims_invoice tool handler.
func handleGenerateInvoice(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		raw, ok := arguments["payload_json"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: payload_json"), nil
		}
		var payload InvoicePayload
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("invalid payload_json: %v", err)), nil
		}
		if payload.CustomerPIN != "" && !kraPinRegex.MatchString(payload.CustomerPIN) {
			return mcp.NewToolResultError("invalid customer_pin format"), nil
		}

		dryRun, _ := arguments["dry_run"].(bool)
		if dryRun {
			preview := map[string]any{
				"status":   "DRY_RUN_NOT_IMPLEMENTED",
				"message":  "tax engine and confirmation guard not yet wired",
				"received": payload,
			}
			out, _ := json.MarshalIndent(preview, "", "  ")
			return mcp.NewToolResultText(string(out)), nil
		}

		if drv == nil {
			return mcp.NewToolResultError("generate_etims_invoice not implemented: no driver configured"), nil
		}
		return mcp.NewToolResultError("invoice submission not implemented: no submission path configured"), nil
	}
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

	// No driver is registered yet in this task; fail closed.
	s := Server(cfg, nil)

	if *useStdio {
		if err := server.ServeStdio(s); err != nil {
			log.Fatalf("stdio server error: %v", err)
		}
	}
}
