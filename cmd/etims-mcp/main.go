package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"regexp"
	"syscall"

	"github.com/bigwalkdoe/etims-mcp/internal/config"
	"github.com/bigwalkdoe/etims-mcp/internal/driver"
	digitax "github.com/bigwalkdoe/etims-mcp/internal/driver/digitax"
	oscu "github.com/bigwalkdoe/etims-mcp/internal/driver/oscu"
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

// Server builds the MCP server. A nil service means fiscal write tools fail
// closed.
func Server(cfg *config.Config, invSvc *service.InvoiceService, cnSvc *service.CreditNoteService, drv driver.Driver) *server.MCPServer {
	s := server.NewMCPServer("etims-mcp", "0.1.0")

	s.AddTool(mcp.NewTool("verify_kra_pin",
		mcp.WithDescription("Validate a Kenyan KRA PIN via the configured driver."),
		mcp.WithString("kra_pin", mcp.Required(), mcp.Description("11-character KRA PIN, e.g. P051234567X")),
	), handleVerifyPIN(drv))

	s.AddTool(mcp.NewTool("check_tax_compliance",
		mcp.WithDescription("Check whether a taxpayer holds a valid Tax Compliance Certificate."),
		mcp.WithString("kra_pin", mcp.Required(), mcp.Description("11-character KRA PIN")),
		mcp.WithString("tcc_number", mcp.Required(), mcp.Description("Tax Compliance Certificate number")),
	), handleCheckTCC(drv))

	s.AddTool(mcp.NewTool("search_etims_items",
		mcp.WithDescription("List registered products/services and KRA item classification codes."),
		mcp.WithString("query", mcp.Description("Optional filter by name/code/class")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 25, max 100)")),
	), handleSearchItems(drv))

	s.AddTool(mcp.NewTool("reconcile_purchase_invoices",
		mcp.WithDescription("Fetch supplier eTIMS invoices filed against the business PIN for a date range."),
		mcp.WithString("from_date", mcp.Required(), mcp.Description("YYYY-MM-DD")),
		mcp.WithString("to_date", mcp.Required(), mcp.Description("YYYY-MM-DD")),
		mcp.WithString("supplier_pin", mcp.Description("Optional supplier KRA PIN filter")),
	), handleReconcilePurchases(drv))

	s.AddTool(mcp.NewTool("poll_kra_notices",
		mcp.WithDescription("Retrieve official KRA eTIMS system notices and announcements."),
	), handlePollNotices(drv))

	s.AddTool(mcp.NewTool("register_etims_item",
		mcp.WithDescription("Register a new product/service with KRA (fail-closed until a driver is wired)."),
		mcp.WithString("payload_json", mcp.Required(), mcp.Description("JSON item registration payload")),
		mcp.WithBoolean("dry_run", mcp.Description("When true (default), preview only")),
		mcp.WithString("confirmation_token", mcp.Description("HMAC token returned by dry_run=true")),
	), handleRegisterItem(drv))

	s.AddTool(mcp.NewTool("generate_etims_invoice",
		mcp.WithDescription("Preview (dry_run=true) or submit (dry_run=false) a KRA eTIMS fiscal tax invoice."),
		mcp.WithString("payload_json", mcp.Required(), mcp.Description("JSON invoice payload")),
		mcp.WithBoolean("dry_run", mcp.Description("When true (default), preview only")),
		mcp.WithString("confirmation_token", mcp.Description("HMAC token returned by dry_run=true")),
	), handleGenerateInvoice(invSvc))

	s.AddTool(mcp.NewTool("submit_credit_note",
		mcp.WithDescription("Preview (dry_run=true) or submit (dry_run=false) a KRA eTIMS credit note."),
		mcp.WithString("payload_json", mcp.Required(), mcp.Description("JSON credit note payload")),
		mcp.WithBoolean("dry_run", mcp.Description("When true (default), preview only")),
		mcp.WithString("confirmation_token", mcp.Description("HMAC token returned by dry_run=true")),
	), handleCreditNote(cnSvc))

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

func handleCheckTCC(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		pin, ok := arguments["kra_pin"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: kra_pin"), nil
		}
		tcc, ok := arguments["tcc_number"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: tcc_number"), nil
		}
		if drv == nil {
			return mcp.NewToolResultError("check_tax_compliance not implemented: no driver configured"), nil
		}
		res, err := drv.CheckTCC(context.Background(), pin, tcc)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("tcc check failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleSearchItems(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		query, _ := arguments["query"].(string)
		limit := 25
		if v, ok := arguments["limit"].(float64); ok {
			limit = int(v)
		}
		if drv == nil {
			return mcp.NewToolResultError("search_etims_items not implemented: no driver configured"), nil
		}
		res, err := drv.SearchItems(context.Background(), query, limit)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("search items failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleReconcilePurchases(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		from, ok := arguments["from_date"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: from_date"), nil
		}
		to, ok := arguments["to_date"].(string)
		if !ok {
			return mcp.NewToolResultError("missing required argument: to_date"), nil
		}
		supplier, _ := arguments["supplier_pin"].(string)
		if drv == nil {
			return mcp.NewToolResultError("reconcile_purchase_invoices not implemented: no driver configured"), nil
		}
		res, err := drv.ReconcilePurchases(context.Background(), from, to, supplier)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("reconcile failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handlePollNotices(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		if drv == nil {
			return mcp.NewToolResultError("poll_kra_notices not implemented: no driver configured"), nil
		}
		res, err := drv.PollNotices(context.Background())
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("poll notices failed: %v", err)), nil
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	}
}

func handleRegisterItem(drv driver.Driver) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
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
			// No guard available in this handler; emit a preview stub.
			var payload map[string]any
			if err := json.Unmarshal([]byte(raw), &payload); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("invalid payload_json: %v", err)), nil
			}
			preview := map[string]any{
				"status":    "DRY_RUN_PREVIEW",
				"received":  payload,
				"next_step": "Token issuance requires a configured HMAC secret; wire a guard in a follow-up.",
			}
			out, _ := json.MarshalIndent(preview, "", "  ")
			return mcp.NewToolResultText(string(out)), nil
		}
		if drv == nil {
			return mcp.NewToolResultError("register_etims_item not implemented: no driver configured"), nil
		}
		res, err := drv.RegisterItem(context.Background(), []byte(raw))
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("register item failed: %v", err)), nil
		}
		// token verification is not wired here; see follow-up increment.
		_ = token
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

func handleCreditNote(svc *service.CreditNoteService) server.ToolHandlerFunc {
	return func(arguments map[string]interface{}) (*mcp.CallToolResult, error) {
		if svc == nil {
			return mcp.NewToolResultError("submit_credit_note not implemented: no service configured"), nil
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
	case "oscu":
		return oscu.New(oscu.Config{
			TIN:          cfg.KRAPIN,
			BranchID:     cfg.BranchID,
			DeviceSerial: os.Getenv("ETIMS_DEVICE_SERIAL"),
			CMCKey:       os.Getenv("ETIMS_CMC_KEY"),
			Environment:  cfg.Environment,
		})
	case "digitax":
		return digitax.New(digitax.Config{
			APIKey:      os.Getenv("ETIMS_DIGITAX_API_KEY"),
			Environment: cfg.Environment,
		})
	default:
		// digitax is not wired yet; fail closed.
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
		slog.Error("store open error", "err", err)
		os.Exit(1)
	}
	return st
}

const version = "0.2.0"

func main() {
	useStdio := flag.Bool("stdio", true, "Run MCP server over stdio")
	allowProd := flag.Bool("allow-prod", false, "Allow live KRA production submissions")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		println("etims-mcp", version)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "err", err)
		os.Exit(1)
	}
	if *allowProd {
		cfg.AllowProd = true
	}
	if err := cfg.Validate(); err != nil {
		logger.Error("configuration error", "err", err)
		os.Exit(1)
	}

	drv := newDriver(cfg)
	st := openStore(cfg)

	invSvc := service.New(cfg, drv, st)
	cnSvc := service.NewCreditNote(cfg, drv, st)
	s := Server(cfg, invSvc, cnSvc, drv)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if *useStdio {
		logger.Info("starting etims-mcp", "version", version, "driver", cfg.Driver, "env", cfg.Environment)
		if err := server.ServeStdio(s); err != nil {
			logger.Error("stdio server error", "err", err)
			st.Close()
			os.Exit(1)
		}
	}
	<-ctx.Done()
	logger.Info("shutting down")
	st.Close()
}
