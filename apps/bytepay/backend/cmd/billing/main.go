package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/admin"
	"nodebytehosting/bytepay-backend/internal/adminapi"
	"nodebytehosting/bytepay-backend/internal/attachments"
	"nodebytehosting/bytepay-backend/internal/auth"
	"nodebytehosting/bytepay-backend/internal/billing"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/catalog"
	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/content"
	"nodebytehosting/bytepay-backend/internal/cron"
	"nodebytehosting/bytepay-backend/internal/db"
	"nodebytehosting/bytepay-backend/internal/discord"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/gateways"
	"nodebytehosting/bytepay-backend/internal/invoicepdf"
	"nodebytehosting/bytepay-backend/internal/jobs"
	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/legacy"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/listeners"
	"nodebytehosting/bytepay-backend/internal/mail"
	"nodebytehosting/bytepay-backend/internal/oauth"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/provision"
	"nodebytehosting/bytepay-backend/internal/ratelimit"
	"nodebytehosting/bytepay-backend/internal/router"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/setup"
	"nodebytehosting/bytepay-backend/internal/signin"
	"nodebytehosting/bytepay-backend/internal/site"
	shop "nodebytehosting/bytepay-backend/internal/store"
	"nodebytehosting/bytepay-backend/internal/support"
	"nodebytehosting/bytepay-backend/internal/ticketmail"
	"nodebytehosting/bytepay-backend/internal/updates"
	"nodebytehosting/bytepay-backend/internal/webpush"
)

var version = "development"

var extensionType = regexp.MustCompile(`^(gateway|server|other)$`)

var settingsGroupName = regexp.MustCompile(`^[a-z-]+$`)

func main() {
	envFile := flag.String("env", ".env", "path to an env file (optional)")
	cronOnce := flag.Bool("cron", false, "run the daily cron job once and exit")
	setupOnly := flag.Bool("setup", false, "prepare the database (load the schema if it is empty) and exit")
	healthOnly := flag.Bool("health", false, "check that the service on ADDR is healthy and exit (for container health checks)")
	listRoutes := flag.Bool("routes", false, "print every route Go serves and exit")
	flag.Parse()

	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	if *healthOnly {
		if err := checkHealth(*envFile); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if *setupOnly {
		if err := runSetup(*envFile, log); err != nil {
			log.Error("setup failed", "error", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*envFile, *cronOnce, *listRoutes, log); err != nil {
		log.Error("billing stopped", "error", err)
		os.Exit(1)
	}
}

func checkHealth(envFile string) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", res.StatusCode)
	}
	return nil
}

func runSetup(envFile string, log *slog.Logger) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	keys := oauth.NewKeys(firstNonEmpty(os.Getenv("PASSPORT_KEY_PATH"), storageRoot(cfg.StoragePath)))
	return setup.Run(ctx, cfg, setup.OptionsFromEnv(keys.Ensure), log)
}

func standaloneProblems(cfg config.Config) []string {
	var problems []string
	if cfg.PanelURL == "" {
		problems = append(problems, "PANEL_URL is empty: password reset, email verification and Discord /link links have nowhere to point")
	}
	if cfg.StoragePath == "" {
		problems = append(problems, "STORAGE_PATH is empty: image uploads, ticket attachments and the invoice logo will fail")
	}
	if !cfg.CronEnabled {
		problems = append(problems, "CRON_ENABLED is off: invoices, suspensions, terminations and the email import will not run")
	}
	if !cfg.Cache.Redis {
		problems = append(problems, "CACHE_STORE is not redis: 2FA challenges and Discord link state are lost on restart and can't be shared between instances")
	}
	return problems
}

func run(envFile string, cronOnce, listRoutes bool, log *slog.Logger) error {
	cfg, err := config.Load(envFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	encrypter, err := laravel.NewEncrypter(cfg.AppKey)
	if err != nil {
		return err
	}

	database, store, loc, err := openDatabase(ctx, cfg, encrypter, log)
	if err != nil {
		return err
	}
	defer database.Close()

	shared, err := cache.New(cfg.Cache)
	if err != nil {
		return err
	}
	if err := shared.Ping(ctx); err != nil {
		return fmt.Errorf("redis cache unreachable: %w", err)
	}
	if shared.Shared() {
		log.Info("sharing laravel's cache through redis", "database", cfg.Cache.Database)
	}

	panel := auth.NewPanel(cfg.PanelKey)
	sessions := auth.NewSessions(database, cfg.SessionLifetime, loc, log)
	signedIn := func(h http.HandlerFunc) http.Handler {
		return laravel.CleanInput(panel.Middleware(lang.Middleware(sessions.Required(h))))
	}
	maybeSignedIn := func(h http.HandlerFunc) http.Handler {
		return laravel.CleanInput(panel.Middleware(lang.Middleware(sessions.Optional(h))))
	}
	events := bridge.New(cfg.LaravelUpstream, cfg.BridgeKey, log)
	signer := laravel.NewSigner(cfg.AppKey)
	panelLinks := links.New(signer, cfg.PanelURL)
	accounts := account.New(database, store, cfg.AppURL, log).WithSessions(cfg.SessionLifetime, loc).WithEvents(events, panelLinks).WithCache(shared).WithTwoFactor(encrypter, cfg.AppName).WithDiscord(cfg.PanelURL).WithFraud(fraud.New(database, store, loc, log))
	invoicesAndServices := billing.New(database, store, cfg.AppURL, log).WithEvents(events, loc)
	serverExtensions := servers.NewCheckout(store, log)
	invoicesAndServices.WithServers(serverExtensions)
	storefront := shop.New(database, store, loc, log).WithEvents(events).WithFraud(fraud.New(database, store, loc, log)).WithServers(serverExtensions)
	siteConfig := site.New(database, store, cfg.AppName, log)
	pages := content.New(database, store, loc, log).WithCache(shared)
	tickets := support.New(database, store, accounts, log).WithEvents(events, loc).WithAttachments(attachments.AppRoot(cfg.StoragePath))
	auths := signin.New(database, store, accounts, events, encrypter, loc, cfg.SessionLifetime, log).WithLinks(signer, panelLinks).WithCache(shared)
	panelOnly := func(h http.HandlerFunc) http.Handler { return laravel.CleanInput(panel.Middleware(lang.Middleware(h))) }
	admins := admin.New(database, store, accounts, loc, log).WithBilling(invoicesAndServices).WithAppURL(cfg.AppURL).WithEvents(events).WithAttachments(attachments.AppRoot(cfg.StoragePath)).WithCache(shared)
	limits := ratelimit.New()
	staff := func(h http.HandlerFunc) http.Handler {
		return signedIn(admins.Middleware(limits.Throttle(240, 1, "panel-admin")(h)).ServeHTTP)
	}

	r, err := router.New(cfg.LaravelUpstream, cfg.RouteModes, log)
	if err != nil {
		return err
	}
	if r.Standalone() {
		log.Warn("LARAVEL_UPSTREAM is empty: running standalone, every route is served by Go and anything still needing Laravel returns 503")
		for _, problem := range standaloneProblems(cfg) {
			log.Error("standalone configuration problem", "problem", problem)
		}
	} else if os.Getenv("EVENTS_IN_GO") != "true" && cfg.BridgeKey == "" {
		log.Error("no BRIDGE_KEY and EVENTS_IN_GO is off: emails, Discord messages and other event listeners will not run")
	}
	r.Handle(router.Route{Group: "admin-dashboard", Pattern: "GET /api/v1/client/admin/dashboard", Handler: staff(admins.Dashboard)})
	r.Handle(router.Route{Group: "admin-users", Pattern: "GET /api/v1/client/admin/users", Handler: staff(admins.Users)})
	r.Handle(router.Route{Group: "admin-users", Pattern: "GET /api/v1/client/admin/users/{user}", Handler: laravel.WhereNumber("user")(staff(admins.User))})
	r.Handle(router.Route{Group: "admin-users", Pattern: "POST /api/v1/client/admin/users", Handler: staff(admins.StoreUser)})
	r.Handle(router.Route{Group: "admin-users", Pattern: "PATCH /api/v1/client/admin/users/{user}", Handler: laravel.WhereNumber("user")(staff(admins.UpdateUser))})
	r.Handle(router.Route{Group: "admin-users", Pattern: "DELETE /api/v1/client/admin/users/{user}", Handler: laravel.WhereNumber("user")(staff(admins.DestroyUser))})
	r.Handle(router.Route{Group: "admin-users", Pattern: "PUT /api/v1/client/admin/users/{user}/credits", Handler: laravel.WhereNumber("user")(staff(admins.UpdateUserCredits))})
	r.Handle(router.Route{Group: "admin-users", Pattern: "POST /api/v1/client/admin/users/{user}/two-factor/reset", Handler: laravel.WhereNumber("user")(staff(admins.ResetUserTwoFactor))})
	r.Handle(router.Route{Group: "admin-users", Pattern: "POST /api/v1/client/admin/users/{user}/password-reset", Handler: laravel.WhereNumber("user")(staff(limits.Throttle(5, 1, "admin-password-reset")(http.HandlerFunc(admins.SendUserPasswordReset)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "GET /api/v1/client/admin/invoices", Handler: staff(admins.Invoices)})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "GET /api/v1/client/admin/invoices/options", Handler: staff(admins.InvoiceOptions)})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "GET /api/v1/client/admin/invoices/{invoice}", Handler: laravel.WhereNumber("invoice")(staff(admins.Invoice))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "POST /api/v1/client/admin/invoices", Handler: staff(admins.StoreInvoice)})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "PATCH /api/v1/client/admin/invoices/{invoice}", Handler: laravel.WhereNumber("invoice")(staff(admins.UpdateInvoice))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "DELETE /api/v1/client/admin/invoices/{invoice}", Handler: laravel.WhereNumber("invoice")(staff(admins.DestroyInvoice))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "POST /api/v1/client/admin/invoices/{invoice}/cancel", Handler: laravel.WhereNumber("invoice")(staff(admins.CancelInvoice))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "POST /api/v1/client/admin/invoices/{invoice}/resend", Handler: laravel.WhereNumber("invoice")(staff(limits.Throttle(5, 1, "admin-invoice-resend")(http.HandlerFunc(admins.ResendInvoice)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "POST /api/v1/client/admin/invoices/{invoice}/refund", Handler: laravel.WhereNumber("invoice")(staff(limits.Throttle(10, 1, "admin-invoice-refund")(http.HandlerFunc(admins.RefundInvoice)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-invoices", Pattern: "POST /api/v1/client/admin/invoices/{invoice}/payments", Handler: laravel.WhereNumber("invoice")(staff(http.HandlerFunc(admins.AddInvoicePayment)))})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "GET /api/v1/client/admin/tickets", Handler: staff(admins.Tickets)})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "GET /api/v1/client/admin/tickets/options", Handler: staff(admins.TicketOptions)})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "GET /api/v1/client/admin/tickets/{ticket}", Handler: laravel.WhereNumber("ticket")(staff(admins.Ticket))})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "POST /api/v1/client/admin/tickets", Handler: staff(admins.StoreTicket)})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "GET /api/v1/client/admin/tickets/{ticket}/attachments/{attachment}", Handler: laravel.WhereNumber("ticket")(laravel.WhereUuid("attachment")(staff(admins.TicketAttachment)))})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "PATCH /api/v1/client/admin/tickets/{ticket}", Handler: laravel.WhereNumber("ticket")(staff(admins.UpdateTicket))})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "DELETE /api/v1/client/admin/tickets/{ticket}", Handler: laravel.WhereNumber("ticket")(staff(admins.DestroyTicket))})
	r.Handle(router.Route{Group: "admin-tickets", Pattern: "POST /api/v1/client/admin/tickets/{ticket}/messages", Handler: laravel.WhereNumber("ticket")(staff(admins.ReplyTicket))})
	r.Handle(router.Route{Group: "admin-orders", Pattern: "GET /api/v1/client/admin/orders", Handler: staff(admins.Orders)})
	r.Handle(router.Route{Group: "admin-orders", Pattern: "GET /api/v1/client/admin/orders/{order}", Handler: laravel.WhereNumber("order")(staff(admins.Order))})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "GET /api/v1/client/admin/currencies", Handler: staff(admins.Currencies)})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "POST /api/v1/client/admin/currencies", Handler: staff(admins.StoreCurrency)})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "PUT /api/v1/client/admin/currencies/{currency}", Handler: admin.WhereCurrency(staff(admins.UpdateCurrency))})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "DELETE /api/v1/client/admin/currencies/{currency}", Handler: admin.WhereCurrency(staff(admins.DestroyCurrency))})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "GET /api/v1/client/admin/tax-rates", Handler: staff(admins.TaxRates)})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "POST /api/v1/client/admin/tax-rates", Handler: staff(admins.StoreTaxRate)})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "PUT /api/v1/client/admin/tax-rates/{taxRate}", Handler: laravel.WhereNumber("taxRate")(staff(admins.UpdateTaxRate))})
	r.Handle(router.Route{Group: "admin-billing-settings", Pattern: "DELETE /api/v1/client/admin/tax-rates/{taxRate}", Handler: laravel.WhereNumber("taxRate")(staff(admins.DestroyTaxRate))})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "GET /api/v1/client/admin/coupons", Handler: staff(admins.Coupons)})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "GET /api/v1/client/admin/coupons/options", Handler: staff(admins.CouponOptions)})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "GET /api/v1/client/admin/coupons/{coupon}", Handler: laravel.WhereNumber("coupon")(staff(admins.Coupon))})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "POST /api/v1/client/admin/coupons", Handler: staff(admins.StoreCoupon)})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "PUT /api/v1/client/admin/coupons/{coupon}", Handler: laravel.WhereNumber("coupon")(staff(admins.UpdateCoupon))})
	r.Handle(router.Route{Group: "admin-coupons", Pattern: "DELETE /api/v1/client/admin/coupons/{coupon}", Handler: laravel.WhereNumber("coupon")(staff(admins.DestroyCoupon))})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "GET /api/v1/client/admin/notification-templates", Handler: staff(admins.NotificationTemplates)})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "GET /api/v1/client/admin/notification-templates/{template}", Handler: laravel.WhereNumber("template")(staff(admins.NotificationTemplate))})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "PUT /api/v1/client/admin/notification-templates/{template}", Handler: laravel.WhereNumber("template")(staff(admins.UpdateTemplate))})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "GET /api/v1/client/admin/custom-properties", Handler: staff(admins.CustomProperties)})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "POST /api/v1/client/admin/custom-properties", Handler: staff(admins.StoreCustomProperty)})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "PUT /api/v1/client/admin/custom-properties/{property}", Handler: laravel.WhereNumber("property")(staff(admins.UpdateCustomProperty))})
	r.Handle(router.Route{Group: "admin-configuration", Pattern: "DELETE /api/v1/client/admin/custom-properties/{property}", Handler: laravel.WhereNumber("property")(staff(admins.DestroyCustomProperty))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/products/options", Handler: staff(admins.ProductOptions)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/products/schema", Handler: staff(limits.Throttle(60, 1, "product-schema")(http.HandlerFunc(admins.ProductSchema)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/products/{product}", Handler: laravel.WhereNumber("product")(staff(admins.Product))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/products", Handler: staff(admins.StoreProduct)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "PUT /api/v1/client/admin/products/{product}", Handler: laravel.WhereNumber("product")(staff(admins.UpdateProduct))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "DELETE /api/v1/client/admin/products/{product}", Handler: laravel.WhereNumber("product")(staff(admins.DestroyProduct))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "PATCH /api/v1/client/admin/products/{product}", Handler: laravel.WhereNumber("product")(staff(admins.PatchProduct))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/categories/{category}", Handler: laravel.WhereNumber("category")(staff(admins.Category))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/config-options", Handler: staff(admins.ConfigOptions)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/config-options/options", Handler: staff(admins.ConfigOptionOptions)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/config-options/{option}", Handler: laravel.WhereNumber("option")(staff(admins.ConfigOption))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/config-options", Handler: staff(admins.StoreConfigOption)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "PUT /api/v1/client/admin/config-options/{option}", Handler: laravel.WhereNumber("option")(staff(admins.UpdateConfigOption))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "DELETE /api/v1/client/admin/config-options/{option}", Handler: laravel.WhereNumber("option")(staff(admins.DestroyConfigOption))})
	r.Handle(router.Route{Group: "admin-cancellations", Pattern: "GET /api/v1/client/admin/cancellations", Handler: staff(admins.Cancellations)})
	r.Handle(router.Route{Group: "admin-cancellations", Pattern: "POST /api/v1/client/admin/services/{service}/cancellation", Handler: laravel.WhereNumber("service")(staff(admins.StoreCancellation))})
	r.Handle(router.Route{Group: "admin-cancellations", Pattern: "PATCH /api/v1/client/admin/cancellations/{cancellation}", Handler: laravel.WhereNumber("cancellation")(staff(admins.UpdateCancellation))})
	r.Handle(router.Route{Group: "admin-cancellations", Pattern: "DELETE /api/v1/client/admin/cancellations/{cancellation}", Handler: laravel.WhereNumber("cancellation")(staff(admins.DestroyCancellation))})
	r.Handle(router.Route{Group: "admin-looking-glass", Pattern: "GET /api/v1/client/admin/looking-glass", Handler: staff(admins.LookingGlass)})
	r.Handle(router.Route{Group: "admin-looking-glass", Pattern: "POST /api/v1/client/admin/looking-glass", Handler: staff(admins.StoreLookingGlass)})
	r.Handle(router.Route{Group: "admin-looking-glass", Pattern: "POST /api/v1/client/admin/looking-glass/sync", Handler: staff(limits.Throttle(6, 1, "looking-glass-sync")(http.HandlerFunc(admins.SyncLookingGlass)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-looking-glass", Pattern: "PUT /api/v1/client/admin/looking-glass/{location}", Handler: laravel.WhereNumber("location")(staff(admins.UpdateLookingGlass))})
	r.Handle(router.Route{Group: "admin-looking-glass", Pattern: "DELETE /api/v1/client/admin/looking-glass/{location}", Handler: laravel.WhereNumber("location")(staff(admins.DestroyLookingGlass))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "GET /api/v1/client/admin/knowledgebase/categories", Handler: staff(admins.KnowledgebaseCategories)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "GET /api/v1/client/admin/knowledgebase/articles", Handler: staff(admins.KnowledgebaseArticles)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "GET /api/v1/client/admin/knowledgebase/articles/{article}", Handler: laravel.WhereNumber("article")(staff(admins.KnowledgebaseArticle))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "POST /api/v1/client/admin/knowledgebase/categories", Handler: staff(admins.StoreKBCategory)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "PUT /api/v1/client/admin/knowledgebase/categories/{category}", Handler: laravel.WhereNumber("category")(staff(admins.UpdateKBCategory))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "DELETE /api/v1/client/admin/knowledgebase/categories/{category}", Handler: laravel.WhereNumber("category")(staff(admins.DestroyKBCategory))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "POST /api/v1/client/admin/knowledgebase/articles", Handler: staff(admins.StoreKBArticle)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "PUT /api/v1/client/admin/knowledgebase/articles/{article}", Handler: laravel.WhereNumber("article")(staff(admins.UpdateKBArticle))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "DELETE /api/v1/client/admin/knowledgebase/articles/{article}", Handler: laravel.WhereNumber("article")(staff(admins.DestroyKBArticle))})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "GET /api/v1/client/admin/free-trials", Handler: staff(admins.FreeTrials)})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "GET /api/v1/client/admin/free-trials/options", Handler: staff(admins.FreeTrialOptions)})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "GET /api/v1/client/admin/free-trials/usages", Handler: staff(admins.FreeTrialUsages)})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "POST /api/v1/client/admin/free-trials", Handler: staff(admins.StoreTrial)})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "PUT /api/v1/client/admin/free-trials/{trial}", Handler: laravel.WhereNumber("trial")(staff(admins.UpdateTrial))})
	r.Handle(router.Route{Group: "admin-free-trials", Pattern: "DELETE /api/v1/client/admin/free-trials/{trial}", Handler: laravel.WhereNumber("trial")(staff(admins.DestroyTrial))})
	r.Handle(router.Route{Group: "admin-affiliates", Pattern: "GET /api/v1/client/admin/affiliates", Handler: staff(admins.Affiliates)})
	r.Handle(router.Route{Group: "admin-affiliates", Pattern: "GET /api/v1/client/admin/affiliates/{affiliate}", Handler: laravel.WhereNumber("affiliate")(staff(admins.Affiliate))})
	r.Handle(router.Route{Group: "admin-affiliates", Pattern: "POST /api/v1/client/admin/affiliates", Handler: staff(admins.StoreAffiliate)})
	r.Handle(router.Route{Group: "admin-affiliates", Pattern: "PUT /api/v1/client/admin/affiliates/{affiliate}", Handler: laravel.WhereNumber("affiliate")(staff(admins.UpdateAffiliate))})
	r.Handle(router.Route{Group: "admin-affiliates", Pattern: "DELETE /api/v1/client/admin/affiliates/{affiliate}", Handler: laravel.WhereNumber("affiliate")(staff(admins.DestroyAffiliate))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "GET /api/v1/client/admin/announcements", Handler: staff(admins.Announcements)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "GET /api/v1/client/admin/announcements/{announcement}", Handler: laravel.WhereNumber("announcement")(staff(admins.Announcement))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "POST /api/v1/client/admin/announcements", Handler: staff(admins.StoreAnnouncement)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "POST /api/v1/client/admin/content/preview", Handler: staff(limits.Throttle(120, 1, "content-preview")(http.HandlerFunc(admins.ContentPreview)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-content", Pattern: "PUT /api/v1/client/admin/announcements/{announcement}", Handler: laravel.WhereNumber("announcement")(staff(admins.UpdateAnnouncement))})
	r.Handle(router.Route{Group: "admin-content", Pattern: "DELETE /api/v1/client/admin/announcements/{announcement}", Handler: laravel.WhereNumber("announcement")(staff(admins.DestroyAnnouncement))})
	r.Handle(router.Route{Group: "admin-cron", Pattern: "GET /api/v1/client/admin/cron", Handler: staff(admins.Cron)})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/audits", Handler: staff(admins.Audits)})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/emails", Handler: staff(admins.Emails)})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/emails/{email}", Handler: laravel.WhereNumber("email")(staff(admins.Email))})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/debug", Handler: staff(admins.Debug)})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/debug/{log}", Handler: laravel.WhereNumber("log")(staff(admins.DebugEntry))})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "GET /api/v1/client/admin/logs/failed-jobs", Handler: staff(admins.FailedJobs)})
	r.Handle(router.Route{Group: "admin-api-keys", Pattern: "GET /api/v1/client/admin/api-keys", Handler: staff(admins.APIKeys)})
	r.Handle(router.Route{Group: "admin-api-keys", Pattern: "POST /api/v1/client/admin/api-keys", Handler: staff(limits.Throttle(10, 1, "api-key-create")(http.HandlerFunc(admins.StoreAPIKey)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-api-keys", Pattern: "PUT /api/v1/client/admin/api-keys/{key}", Handler: laravel.WhereNumber("key")(staff(admins.UpdateAPIKey))})
	r.Handle(router.Route{Group: "admin-api-keys", Pattern: "DELETE /api/v1/client/admin/api-keys/{key}", Handler: laravel.WhereNumber("key")(staff(admins.DestroyAPIKey))})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "POST /api/v1/client/admin/logs/failed-jobs/{job}/retry", Handler: laravel.WhereNumber("job")(staff(admins.RetryFailedJob))})
	r.Handle(router.Route{Group: "admin-logs", Pattern: "DELETE /api/v1/client/admin/logs/failed-jobs/{job}", Handler: laravel.WhereNumber("job")(staff(admins.DeleteFailedJob))})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "GET /api/v1/client/admin/roles", Handler: staff(admins.Roles)})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "GET /api/v1/client/admin/roles/options", Handler: staff(admins.RoleOptions)})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "GET /api/v1/client/admin/roles/{role}", Handler: laravel.WhereNumber("role")(staff(admins.Role))})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "POST /api/v1/client/admin/roles", Handler: staff(admins.StoreRole)})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "PUT /api/v1/client/admin/roles/{role}", Handler: laravel.WhereNumber("role")(staff(admins.UpdateRole))})
	r.Handle(router.Route{Group: "admin-roles", Pattern: "DELETE /api/v1/client/admin/roles/{role}", Handler: laravel.WhereNumber("role")(staff(admins.DestroyRole))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/products", Handler: staff(admins.Products)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/categories", Handler: staff(admins.Categories)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/categories", Handler: staff(admins.StoreCategory)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "PUT /api/v1/client/admin/categories/{category}", Handler: laravel.WhereNumber("category")(staff(admins.UpdateCategory))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "DELETE /api/v1/client/admin/categories/{category}", Handler: laravel.WhereNumber("category")(staff(admins.DestroyCategory))})
	r.Handle(router.Route{Group: "admin-services", Pattern: "GET /api/v1/client/admin/services", Handler: staff(admins.Services)})
	r.Handle(router.Route{Group: "admin-services", Pattern: "GET /api/v1/client/admin/services/options", Handler: staff(admins.ServiceOptions)})
	r.Handle(router.Route{Group: "admin-services", Pattern: "GET /api/v1/client/admin/services/{service}", Handler: laravel.WhereNumber("service")(staff(admins.Service))})
	r.Handle(router.Route{Group: "admin-services", Pattern: "POST /api/v1/client/admin/services/{service}/actions", Handler: laravel.WhereNumber("service")(staff(limits.Throttle(20, 1, "panel-admin-service-action")(http.HandlerFunc(admins.ServiceAction)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-services", Pattern: "PATCH /api/v1/client/admin/services/{service}", Handler: laravel.WhereNumber("service")(staff(admins.UpdateService))})
	r.Handle(router.Route{Group: "admin-services", Pattern: "DELETE /api/v1/client/admin/services/{service}", Handler: laravel.WhereNumber("service")(staff(admins.DestroyService))})
	r.Handle(router.Route{Group: "catalog", Pattern: "GET /api/v1/catalog", Handler: limits.Throttle(60, 1, "public-catalog")(catalog.NewHandler(database, log))})
	queue := jobs.New(database, loc, log, cfg.JobsSync)
	lifecycle := servers.NewLifecycle(database, serverExtensions).WithEncrypter(encrypter)
	provisioner := provision.New(database, store, loc, events, lifecycle, queue, log).WithPricing(storefront)
	storefront.WithProvision(func(ctx context.Context, service int64) error {
		return provisioner.Dispatch(ctx, "createServer", service, true)
	})
	storefront.WithUpgradeCompletion(provisioner.CompleteUpgrade)
	admins.WithReview(admin.ReviewProvisioning{Fraud: fraud.New(database, store, loc, log), Renew: provisioner.Renew, Create: func(ctx context.Context, service int64) error {
		return provisioner.Dispatch(ctx, "createServer", service, true)
	}})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/categories/{category}/image", Handler: laravel.WhereNumber("category")(staff(limits.Throttle(20, 1, "category-image")(http.HandlerFunc(admins.UploadCategoryImage)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "DELETE /api/v1/client/admin/categories/{category}/image", Handler: laravel.WhereNumber("category")(staff(admins.DeleteCategoryImage))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/products/{product}/image", Handler: laravel.WhereNumber("product")(staff(limits.Throttle(20, 1, "product-image")(http.HandlerFunc(admins.UploadProductImage)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "DELETE /api/v1/client/admin/products/{product}/image", Handler: laravel.WhereNumber("product")(staff(admins.DeleteProductImage))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/products/{product}/duplicate", Handler: laravel.WhereNumber("product")(staff(admins.DuplicateProduct))})
	r.Handle(router.Route{Group: "admin-services", Pattern: "POST /api/v1/client/admin/services", Handler: staff(admins.StoreService)})
	extType := func(h http.Handler) http.Handler { return laravel.WhereMatches("type", extensionType)(h) }
	extID := func(h http.Handler) http.Handler { return extType(laravel.WhereNumber("extension")(h)) }
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "GET /api/v1/client/admin/extensions/{type}", Handler: extType(staff(admins.Extensions))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "POST /api/v1/client/admin/extensions/{type}", Handler: extType(staff(admins.StoreExtension))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "POST /api/v1/client/admin/extensions/{type}/schema", Handler: extType(staff(limits.Throttle(60, 1, "extension-schema")(http.HandlerFunc(admins.ExtensionSchema)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "POST /api/v1/client/admin/extensions/{type}/install", Handler: extType(staff(limits.Throttle(10, 1, "extension-install")(http.HandlerFunc(admins.InstallExtension)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "GET /api/v1/client/admin/extensions/{type}/{extension}", Handler: extID(staff(admins.Extension))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "PUT /api/v1/client/admin/extensions/{type}/{extension}", Handler: extID(staff(admins.UpdateExtension))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "DELETE /api/v1/client/admin/extensions/{type}/{extension}", Handler: extID(staff(admins.DestroyExtension))})
	r.Handle(router.Route{Group: "admin-extensions", Pattern: "POST /api/v1/client/admin/extensions/{type}/{extension}/test", Handler: extID(staff(limits.Throttle(10, 1, "extension-test")(http.HandlerFunc(admins.TestExtension)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-orders", Pattern: "POST /api/v1/client/admin/orders/{order}/review", Handler: laravel.WhereNumber("order")(staff(admins.ReviewOrder))})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "GET /api/v1/client/admin/dedicated-import", Handler: staff(limits.Throttle(20, 1, "dedicated-import")(http.HandlerFunc(admins.DedicatedImport)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-catalog", Pattern: "POST /api/v1/client/admin/dedicated-import", Handler: staff(admins.StoreDedicatedImport)})
	pages.WithActivation(content.Activation{Fraud: fraud.New(database, store, loc, log), Events: events, Provision: func(r *http.Request, service int64) error {
		return provisioner.Dispatch(r.Context(), "createServer", service, true)
	}})
	r.Handle(router.Route{Group: "free-trials", Pattern: "POST /api/v1/client/free-trials/{trial}/activate", Handler: signedIn(limits.Throttle(5, 1, "free-trial-activate")(http.HandlerFunc(pages.ActivateFreeTrial)).ServeHTTP)})
	invoicesAndServices.WithObjectStorage(lifecycle, provisioner)
	storage := func(h http.HandlerFunc) http.Handler {
		return billing.NumericRoute(signedIn(limits.Throttle(600, 1, "rustfs")(h).ServeHTTP))
	}
	for _, route := range []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"GET /", invoicesAndServices.StorageOverview},
		{"GET /download-link", invoicesAndServices.StorageDownloadLink},
		{"GET /files", invoicesAndServices.StorageFiles},
		{"POST /folders", invoicesAndServices.StorageCreateFolder},
		{"POST /delete", invoicesAndServices.StorageDelete},
		{"POST /zip", limits.Throttle(10, 1, "rustfs-zip")(http.HandlerFunc(invoicesAndServices.StorageZip)).ServeHTTP},
		{"POST /move", invoicesAndServices.StorageMove},
		{"POST /share", invoicesAndServices.StorageShare},
		{"POST /uploads", invoicesAndServices.StorageStartUpload},
		{"PUT /uploads/part", invoicesAndServices.StorageUploadPart},
		{"POST /uploads/complete", invoicesAndServices.StorageCompleteUpload},
		{"POST /uploads/abort", invoicesAndServices.StorageAbortUpload},
		{"GET /versions", invoicesAndServices.StorageVersions},
		{"POST /versions/restore", invoicesAndServices.StorageRestoreVersion},
		{"POST /versions/delete", invoicesAndServices.StorageDeleteVersion},
		{"GET /deleted", invoicesAndServices.StorageDeleted},
		{"POST /deleted/restore", invoicesAndServices.StorageUndelete},
		{"POST /keys", invoicesAndServices.StorageCreateKey},
		{"PATCH /keys/{accessKey}", invoicesAndServices.StorageUpdateKey},
		{"DELETE /keys/{accessKey}", invoicesAndServices.StorageDeleteKey},
		{"GET /settings", invoicesAndServices.StorageSettings},
		{"PUT /settings/versioning", invoicesAndServices.StorageVersioning},
		{"PUT /settings/public", invoicesAndServices.StoragePublic},
		{"PUT /settings/lifecycle", invoicesAndServices.StorageLifecycle},
		{"PUT /settings/cors", invoicesAndServices.StorageCors},
		{"POST /settings/revoke-shares", invoicesAndServices.StorageRevokeShares},
	} {
		method, suffix, _ := strings.Cut(route.pattern, " ")
		pattern := method + " /api/v1/client/services/{service}/storage" + strings.TrimSuffix(suffix, "/")
		r.Handle(router.Route{Group: "storage", Pattern: pattern, Handler: storage(route.handler)})
	}
	recorder := payments.New(database, store, loc, events, log).WithProcessor(provisioner)
	invoicesAndServices.WithRecorder(recorder).WithStorage(cfg.StoragePath, cfg.PanelURL)
	stripe := gateways.NewStripe(database, store, recorder, cfg.StripeAPIBase, loc, events, log)
	paypal := gateways.NewPayPal(database, store, recorder, cfg.PayPalAPIBase, log)
	invoicesAndServices.WithGateways(stripe, paypal, panelLinks)
	admins.WithPayments(recorder).WithGateways(stripe, paypal).WithLifecycle(lifecycle).WithPricing(storefront).WithQueue(queue)
	mollie := gateways.NewMollie(database, store, recorder, os.Getenv("MOLLIE_API_BASE"), cfg.AppURL, log)
	invoicesAndServices.WithMollie(mollie)
	admins.WithMollie(mollie)
	r.Handle(router.Route{Group: "webhooks", Pattern: "POST /extensions/gateways/mollie/webhook", Handler: laravel.CleanInput(http.HandlerFunc(mollie.Webhook))})
	saved := gateways.NewSaved(database, store, loc, events)
	stripe.WithSaved(saved)
	paypal.WithSaved(saved)
	accounts.WithGateways(stripe, paypal, saved)
	notifier := mail.NewNotifier(database, store, loc, events, queue, cfg.AppURL, cfg.PanelURL, cfg.MailMailer, cfg.BridgeKey, log)
	admins.WithMailer(notifier, cfg.AppName)
	appKey, err := laravel.ParseKey(cfg.AppKey)
	if err != nil {
		return err
	}
	oauthServer := oauth.New(database, oauth.NewKeys(firstNonEmpty(os.Getenv("PASSPORT_KEY_PATH"), storageRoot(cfg.StoragePath))), appKey, loc, log)
	admins.WithOAuth(oauthServer)
	tokenLimit := func(h http.HandlerFunc) http.Handler { return limits.Throttle(60, 1, "")(laravel.CleanInput(h)) }
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /oauth/token", Handler: tokenLimit(oauthServer.Token)})
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /api/oauth/token", Handler: tokenLimit(oauthServer.Token)})
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /oauth/device/code", Handler: tokenLimit(oauthServer.DeviceCode)})
	r.Handle(router.Route{Group: "oauth", Pattern: "GET /api/me", Handler: laravel.CleanInput(http.HandlerFunc(oauthServer.Me))})
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /api/v1/client/oauth/authorize/inspect", Handler: signedIn(limits.Throttle(30, 1, "oauth-authorize")(http.HandlerFunc(oauthServer.Inspect)).ServeHTTP)})
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /api/v1/client/oauth/authorize/approve", Handler: signedIn(limits.Throttle(30, 1, "oauth-authorize")(http.HandlerFunc(oauthServer.Approve)).ServeHTTP)})
	r.Handle(router.Route{Group: "oauth", Pattern: "POST /api/v1/client/oauth/authorize/deny", Handler: signedIn(limits.Throttle(30, 1, "oauth-authorize")(http.HandlerFunc(oauthServer.Deny)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-oauth-clients", Pattern: "GET /api/v1/client/admin/oauth-clients", Handler: staff(admins.OAuthClients)})
	r.Handle(router.Route{Group: "admin-oauth-clients", Pattern: "POST /api/v1/client/admin/oauth-clients", Handler: staff(limits.Throttle(10, 1, "oauth-client-create")(http.HandlerFunc(admins.StoreOAuthClient)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-oauth-clients", Pattern: "PUT /api/v1/client/admin/oauth-clients/{client}", Handler: laravel.WhereUuid("client")(staff(admins.UpdateOAuthClient))})
	r.Handle(router.Route{Group: "admin-oauth-clients", Pattern: "POST /api/v1/client/admin/oauth-clients/{client}/secret", Handler: laravel.WhereUuid("client")(staff(limits.Throttle(10, 1, "oauth-client-secret")(http.HandlerFunc(admins.RegenerateOAuthClientSecret)).ServeHTTP))})
	r.Handle(router.Route{Group: "admin-oauth-clients", Pattern: "DELETE /api/v1/client/admin/oauth-clients/{client}", Handler: laravel.WhereUuid("client")(staff(admins.DestroyOAuthClient))})
	cacheKind := "memory"
	if shared.Shared() {
		cacheKind = "redis"
	}
	mailer := cfg.MailMailer
	if mailer == "" {
		mailer = "smtp"
	}
	admins.WithSystem(admin.SystemInfo{Version: version, Queue: "database", Cache: cacheKind, Mail: mailer,
		Debug: os.Getenv("APP_DEBUG") == "true" || os.Getenv("APP_DEBUG") == "1", Environment: firstNonEmpty(os.Getenv("APP_ENV"), "production"),
		Updates: updates.New(firstNonEmpty(os.Getenv("UPDATE_CHECK_URL"), updates.DefaultURL))})
	r.Handle(router.Route{Group: "admin-system", Pattern: "GET /api/v1/client/admin/system", Handler: staff(admins.System)})
	r.Handle(router.Route{Group: "admin-system", Pattern: "POST /api/v1/client/admin/system/check", Handler: staff(limits.Throttle(6, 1, "system-check")(http.HandlerFunc(admins.System)).ServeHTTP)})
	r.Handle(router.Route{Group: "admin-settings", Pattern: "GET /api/v1/client/admin/settings", Handler: staff(admins.Settings)})
	r.Handle(router.Route{Group: "admin-settings", Pattern: "PUT /api/v1/client/admin/settings/{group}", Handler: laravel.WhereMatches("group", settingsGroupName)(staff(admins.UpdateSettings))})
	r.Handle(router.Route{Group: "admin-settings", Pattern: "POST /api/v1/client/admin/settings/test-email", Handler: staff(limits.Throttle(5, 1, "settings-test-email")(http.HandlerFunc(admins.TestEmail)).ServeHTTP)})
	pusher := webpush.New(database, store, cfg.AppURL, log)
	accounts.WithPush(pusher)
	if cfg.PushFromGo {
		notifier.WithPush(pusher)
	}
	notifier.WithInvoicePDF(func(ctx context.Context, id, owner int64) ([]byte, string, error) {
		doc, ref, err := invoicesAndServices.InvoiceDocument(ctx, id, owner)
		if err != nil || doc == nil {
			return nil, ref, err
		}
		out, err := invoicepdf.Render(*doc)
		return out, ref, err
	})
	bot := discord.New(database, store, shared, loc, cfg.AppURL, cfg.PanelURL, cfg.AppName, log).WithEvents(events)
	admins.WithDiscordCommands(bot.RegisterCommands).WithDiscordUninstall(bot.Uninstall)
	r.Handle(router.Route{Group: "discord", Pattern: "POST /discord/interactions", Handler: http.HandlerFunc(bot.Interactions)})
	if os.Getenv("EVENTS_IN_GO") == "true" || cfg.LaravelUpstream == "" {
		events.WithLocal(listeners.New(database, store, loc, log, listeners.Options{
			Mail:        notifier,
			Provisioner: provisioner,
			Push:        pusher,
			Discord:     bot,
			Verification: func(r *http.Request, user int64, email string) string {
				return accounts.VerificationNotice(r, user, email).Data["url"]
			},
		}))
		notifier.WithPush(pusher)
		log.Info("model events run in go")
	}
	r.Handle(router.Route{Group: "internal-mail", Native: true, Pattern: "POST /api/internal/mail", Handler: http.HandlerFunc(notifier.Endpoint)})
	daily := cron.New(database, store, loc, events, provisioner, recorder, storefront, stripe, paypal, log)
	daily.WithFailureNotice(func(ctx context.Context, req *http.Request, subject, body string) error {
		return notifier.SendSystemNotice(ctx, req, cfg.AppName, subject, body)
	})
	daily.WithMidnight(bot.ExpiryReminders)
	daily.WithEveryFiveMinutes(ticketmail.New(database, store, loc, events, attachments.AppRoot(cfg.StoragePath), log).Run)
	if cronOnce {
		return daily.Run(ctx)
	}
	go queue.Work(ctx)
	if cfg.CronEnabled {
		go daily.Schedule(ctx)
	}
	r.Handle(router.Route{Group: "webhooks", Pattern: "POST /extensions/stripe/webhook", Handler: http.HandlerFunc(stripe.Webhook)})
	r.Handle(router.Route{Group: "webhooks", Pattern: "POST /extensions/paypal/webhook", Handler: http.HandlerFunc(paypal.Webhook)})
	adminAPI := adminapi.New(database, store, loc, events, log).WithPaid(recorder)
	adminAPI.Routes(func(pattern string, handler http.Handler) {
		r.Handle(router.Route{Group: "admin-api", Pattern: pattern, Handler: laravel.CleanInput(handler)})
	})
	legacy.Routes(cfg.PanelURL, func(pattern string, handler http.Handler) {
		r.Handle(router.Route{Group: "legacy-redirects", Pattern: pattern, Handler: handler})
	})
	if r.Standalone() && cfg.StoragePath != "" {
		r.Handle(router.Route{Group: "storage", Native: true, Pattern: "GET /storage/", Handler: attachments.PublicFiles(cfg.StoragePath)})
	}
	r.Handle(router.Route{Group: "api-docs", Native: true, Pattern: "GET /docs/api.json", Handler: adminAPI.DocsJSON(cfg.AppURL)})
	r.Handle(router.Route{Group: "api-docs", Native: true, Pattern: "GET /docs/api", Handler: http.HandlerFunc(adminapi.DocsPage)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/login", Handler: panelOnly(auths.Login)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/oauth/{provider}/redirect", Handler: panelOnly(limits.Throttle(20, 1, "oauth-redirect")(http.HandlerFunc(auths.OAuthRedirect)).ServeHTTP)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/oauth/{provider}/callback", Handler: panelOnly(limits.Throttle(20, 1, "oauth-callback")(http.HandlerFunc(auths.OAuthCallback)).ServeHTTP)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/two-factor", Handler: panelOnly(auths.TwoFactor)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/register", Handler: panelOnly(auths.Register)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/logout", Handler: signedIn(auths.Logout)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/password/forgot", Handler: panelOnly(auths.ForgotPassword)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/password/reset", Handler: panelOnly(auths.ResetPassword)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/email/resend", Handler: signedIn(auths.ResendVerification)})
	r.Handle(router.Route{Group: "auth", Pattern: "POST /api/v1/client/auth/email/verify/{id}/{hash}", Handler: panel.Middleware(lang.Middleware(http.HandlerFunc(auths.VerifyEmail)))})
	r.Handle(router.Route{Group: "config", Pattern: "GET /api/v1/client/config", Handler: laravel.CleanInput(panel.Middleware(lang.Middleware(http.HandlerFunc(siteConfig.Config))))})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/me", Handler: signedIn(accounts.Me)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account", Handler: signedIn(accounts.Account)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/security", Handler: signedIn(accounts.Security)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/credits", Handler: signedIn(accounts.Credits)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/credits", Handler: signedIn(limits.Throttle(10, 1, "credit-deposit")(http.HandlerFunc(accounts.DepositCredit)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/notifications", Handler: signedIn(accounts.NotificationPreferences)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/payment-methods", Handler: signedIn(accounts.PaymentMethods)})
	r.Handle(router.Route{Group: "account", Native: true, Pattern: "GET /api/v1/client/account/export", Handler: signedIn(limits.Throttle(3, 60, "account-export")(http.HandlerFunc(accounts.ExportData)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/payment-methods/setup", Handler: signedIn(limits.Throttle(10, 1, "payment-method-setup")(http.HandlerFunc(accounts.SetupPaymentMethod)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/payment-methods/confirm", Handler: signedIn(limits.Throttle(20, 1, "payment-method-confirm")(http.HandlerFunc(accounts.ConfirmPaymentMethod)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "DELETE /api/v1/client/account/payment-methods/{method}", Handler: laravel.WhereUlid("method")(signedIn(limits.Throttle(10, 1, "payment-method-remove")(http.HandlerFunc(accounts.RemovePaymentMethod)).ServeHTTP))})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/affiliate", Handler: signedIn(accounts.Affiliate)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/affiliate", Handler: signedIn(limits.Throttle(5, 1, "affiliate-join")(http.HandlerFunc(accounts.JoinAffiliates)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/affiliates/visit", Handler: maybeSignedIn(limits.Throttle(30, 1, "affiliate-visit")(http.HandlerFunc(accounts.AffiliateVisit)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "GET /api/v1/client/account/discord", Handler: signedIn(accounts.Discord)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/discord/link", Handler: signedIn(limits.Throttle(10, 1, "discord-link")(http.HandlerFunc(accounts.StartDiscordLink)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/discord/callback", Handler: signedIn(limits.Throttle(10, 1, "discord-callback")(http.HandlerFunc(accounts.CompleteDiscordLink)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "DELETE /api/v1/client/account/discord", Handler: signedIn(accounts.UnlinkDiscord)})
	r.Handle(router.Route{Group: "notifications", Pattern: "POST /api/v1/client/notifications/read-all", Handler: signedIn(accounts.ReadAllNotifications)})
	r.Handle(router.Route{Group: "notifications", Pattern: "POST /api/v1/client/notifications/{notification}/read", Handler: laravel.WhereNumber("notification")(signedIn(accounts.ReadNotification))})
	r.Handle(router.Route{Group: "account", Pattern: "PATCH /api/v1/client/account", Handler: signedIn(accounts.UpdateAccount)})
	r.Handle(router.Route{Group: "account", Pattern: "PUT /api/v1/client/account/password", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.UpdatePassword)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/two-factor/disable", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.DisableTwoFactor)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/two-factor/setup", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.SetupTwoFactor)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "POST /api/v1/client/account/two-factor/enable", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.EnableTwoFactor)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "DELETE /api/v1/client/account/sessions", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.DestroyOtherSessions)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "DELETE /api/v1/client/account/sessions/{session}", Handler: signedIn(limits.Throttle(20, 1, "account-security")(http.HandlerFunc(accounts.DestroySession)).ServeHTTP)})
	r.Handle(router.Route{Group: "notifications", Pattern: "DELETE /api/v1/client/notifications/push/subscriptions", Handler: signedIn(accounts.Unsubscribe)})
	r.Handle(router.Route{Group: "notifications", Pattern: "POST /api/v1/client/notifications/push/subscriptions", Handler: signedIn(limits.Throttle(10, 1, "push-subscribe")(http.HandlerFunc(accounts.Subscribe)).ServeHTTP)})
	r.Handle(router.Route{Group: "account", Pattern: "PUT /api/v1/client/account/notifications", Handler: signedIn(accounts.UpdateNotificationPreferences)})
	r.Handle(router.Route{Group: "notifications", Pattern: "GET /api/v1/client/notifications/push", Handler: signedIn(accounts.Push)})
	r.Handle(router.Route{Group: "notifications", Pattern: "GET /api/v1/client/notifications", Handler: signedIn(accounts.Notifications)})
	r.Handle(router.Route{Group: "notifications", Pattern: "GET /api/v1/client/notifications/summary", Handler: signedIn(accounts.NotificationSummary)})
	r.Handle(router.Route{Group: "knowledgebase", Pattern: "GET /api/v1/client/knowledgebase", Handler: maybeSignedIn(limits.Throttle(120, 1, "kb")(http.HandlerFunc(pages.Knowledgebase)).ServeHTTP)})
	r.Handle(router.Route{Group: "knowledgebase", Pattern: "GET /api/v1/client/knowledgebase/categories/{category}", Handler: maybeSignedIn(pages.KnowledgebaseCategory)})
	r.Handle(router.Route{Group: "knowledgebase", Pattern: "GET /api/v1/client/knowledgebase/articles/{article}", Handler: maybeSignedIn(pages.KnowledgebaseArticle)})
	r.Handle(router.Route{Group: "announcements", Pattern: "GET /api/v1/client/announcements", Handler: maybeSignedIn(pages.Announcements)})
	r.Handle(router.Route{Group: "announcements", Pattern: "GET /api/v1/client/announcements/{announcement}", Handler: maybeSignedIn(pages.Announcement)})
	r.Handle(router.Route{Group: "looking-glass", Pattern: "GET /api/v1/client/looking-glass", Handler: maybeSignedIn(limits.Throttle(60, 1, "looking-glass")(http.HandlerFunc(pages.LookingGlass)).ServeHTTP)})
	r.Handle(router.Route{Group: "free-trials", Pattern: "GET /api/v1/client/free-trials", Handler: maybeSignedIn(pages.FreeTrials)})
	r.Handle(router.Route{Group: "free-trials", Pattern: "GET /api/v1/client/free-trials/{trial}", Handler: maybeSignedIn(pages.FreeTrial)})
	r.Handle(router.Route{Group: "tickets", Pattern: "GET /api/v1/client/tickets", Handler: signedIn(tickets.Tickets)})
	r.Handle(router.Route{Group: "tickets", Pattern: "GET /api/v1/client/tickets/options", Handler: signedIn(tickets.Options)})
	r.Handle(router.Route{Group: "tickets", Pattern: "POST /api/v1/client/tickets", Handler: signedIn(tickets.CreateTicket)})
	r.Handle(router.Route{Group: "tickets", Pattern: "POST /api/v1/client/tickets/{ticket}/messages", Handler: laravel.WhereNumber("ticket")(signedIn(limits.Throttle(20, 1, "ticket-reply")(http.HandlerFunc(tickets.ReplyTicket)).ServeHTTP))})
	r.Handle(router.Route{Group: "tickets", Pattern: "POST /api/v1/client/tickets/{ticket}/close", Handler: laravel.WhereNumber("ticket")(signedIn(tickets.CloseTicket))})
	r.Handle(router.Route{Group: "tickets", Pattern: "GET /api/v1/client/tickets/{ticket}", Handler: billing.NumericRoute(signedIn(tickets.Ticket))})
	r.Handle(router.Route{Group: "tickets", Pattern: "GET /api/v1/client/tickets/{ticket}/attachments/{attachment}", Handler: laravel.WhereNumber("ticket")(laravel.WhereUuid("attachment")(signedIn(tickets.Attachment)))})
	r.Handle(router.Route{Group: "cart", Pattern: "GET /api/v1/client/cart", Handler: maybeSignedIn(storefront.Cart)})
	r.Handle(router.Route{Group: "cart", Pattern: "POST /api/v1/client/cart/items", Handler: maybeSignedIn(storefront.AddCartItem)})
	r.Handle(router.Route{Group: "cart", Pattern: "PATCH /api/v1/client/cart/items/{item}", Handler: laravel.WhereNumber("item")(maybeSignedIn(storefront.UpdateCartItem))})
	r.Handle(router.Route{Group: "cart", Pattern: "DELETE /api/v1/client/cart/items/{item}", Handler: laravel.WhereNumber("item")(maybeSignedIn(storefront.RemoveCartItem))})
	r.Handle(router.Route{Group: "cart", Pattern: "POST /api/v1/client/cart/coupon", Handler: maybeSignedIn(storefront.ApplyCoupon)})
	r.Handle(router.Route{Group: "cart", Pattern: "DELETE /api/v1/client/cart/coupon", Handler: maybeSignedIn(storefront.RemoveCoupon)})
	r.Handle(router.Route{Group: "checkout", Pattern: "POST /api/v1/client/cart/checkout", Handler: maybeSignedIn(limits.Throttle(10, 1, "cart-checkout")(http.HandlerFunc(storefront.Checkout)).ServeHTTP)})
	r.Handle(router.Route{Group: "store", Pattern: "GET /api/v1/bytepanel/products", Handler: laravel.CleanInput(lang.Middleware(limits.Throttle(120, 1, "bytepanel-products")(http.HandlerFunc(storefront.BytePanelProducts))))})
	r.Handle(router.Route{Group: "store", Pattern: "GET /api/v1/client/store/categories", Handler: maybeSignedIn(storefront.Categories)})
	r.Handle(router.Route{Group: "store", Pattern: "GET /api/v1/client/store/categories/{category}", Handler: maybeSignedIn(storefront.Category)})
	r.Handle(router.Route{Group: "store", Pattern: "GET /api/v1/client/store/products/{category}/{product}", Handler: maybeSignedIn(storefront.Product)})
	r.Handle(router.Route{Group: "store", Pattern: "POST /api/v1/client/store/products/{category}/{product}/configure", Handler: maybeSignedIn(limits.Throttle(60, 1, "store-configure")(http.HandlerFunc(storefront.Configure)).ServeHTTP)})
	r.Handle(router.Route{Group: "dashboard", Pattern: "GET /api/v1/client/dashboard", Handler: signedIn(invoicesAndServices.Dashboard)})
	r.Handle(router.Route{Group: "invoices", Pattern: "GET /api/v1/client/invoices", Handler: signedIn(invoicesAndServices.ListInvoices)})
	r.Handle(router.Route{Group: "invoices", Pattern: "GET /api/v1/client/invoices/{invoice}", Handler: billing.NumericRoute(signedIn(invoicesAndServices.ShowInvoice))})
	r.Handle(router.Route{Group: "invoices", Pattern: "POST /api/v1/client/invoices/{invoice}/pay", Handler: billing.NumericRoute(signedIn(limits.Throttle(10, 1, "invoice-pay")(http.HandlerFunc(invoicesAndServices.PayInvoice)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "GET /api/v1/client/services/{service}", Handler: billing.NumericRoute(signedIn(invoicesAndServices.ShowService))})
	r.Handle(router.Route{Group: "services", Pattern: "PATCH /api/v1/client/services/{service}", Handler: billing.NumericRoute(signedIn(invoicesAndServices.RenameService))})
	r.Handle(router.Route{Group: "services", Pattern: "GET /api/v1/client/services/{service}/panel", Handler: billing.NumericRoute(signedIn(limits.Throttle(60, 1, "service-panel")(http.HandlerFunc(invoicesAndServices.ServicePanel)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/panel/power", Handler: billing.NumericRoute(signedIn(limits.Throttle(12, 1, "service-power")(http.HandlerFunc(invoicesAndServices.ServicePower)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/panel/console", Handler: billing.NumericRoute(signedIn(limits.Throttle(20, 1, "service-console")(http.HandlerFunc(invoicesAndServices.ServiceConsole)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/panel/actions/{action}", Handler: billing.NumericRoute(panelActionName(signedIn(limits.Throttle(6, 1, "service-panel-action")(http.HandlerFunc(invoicesAndServices.ServicePanelAction)).ServeHTTP)))})
	r.Handle(router.Route{Group: "invoices", Pattern: "GET /api/v1/client/invoices/{invoice}/payment-options", Handler: billing.NumericRoute(signedIn(invoicesAndServices.PaymentOptions))})
	r.Handle(router.Route{Group: "invoice-pdf", Pattern: "GET /api/v1/client/invoices/{invoice}/pdf", Handler: billing.NumericRoute(signedIn(invoicesAndServices.InvoicePDF))})
	r.Handle(router.Route{Group: "invoices", Pattern: "POST /api/v1/client/invoices/{invoice}/confirm", Handler: billing.NumericRoute(signedIn(limits.Throttle(60, 1, "invoice-confirm")(http.HandlerFunc(invoicesAndServices.ConfirmInvoice)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/cancel", Handler: laravel.WhereNumber("service")(signedIn(invoicesAndServices.CancelService))})
	r.Handle(router.Route{Group: "services", Pattern: "GET /api/v1/client/services/{service}/upgrade", Handler: billing.NumericRoute(signedIn(storefront.UpgradeOptions))})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/upgrade", Handler: billing.NumericRoute(signedIn(limits.Throttle(10, 1, "service-upgrade")(http.HandlerFunc(storefront.RequestUpgrade)).ServeHTTP))})
	r.Handle(router.Route{Group: "services", Pattern: "GET /api/v1/client/services", Handler: signedIn(invoicesAndServices.ListServices)})
	r.Handle(router.Route{Group: "services", Pattern: "POST /api/v1/client/services/{service}/actions/{function}", Handler: billing.NumericRoute(functionName(signedIn(limits.Throttle(10, 1, "service-action")(http.HandlerFunc(invoicesAndServices.ServiceFunction)).ServeHTTP)))})
	r.Handle(router.Route{Group: "services", Pattern: "PUT /api/v1/client/services/{service}/payment-method", Handler: billing.NumericRoute(signedIn(invoicesAndServices.AssignPaymentMethod))})

	if listRoutes {
		for _, route := range r.Routes() {
			fmt.Printf("%s\t%s\t%t\n", route.Pattern, route.Group, route.Native)
		}
		return nil
	}

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		log.Info("billing listening", "addr", cfg.Addr, "upstream", cfg.LaravelUpstream, "modes", cfg.RouteModes, "timezone", loc.String())
		errs <- server.ListenAndServe()
	}()

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

func openDatabase(ctx context.Context, cfg config.Config, encrypter *laravel.Encrypter, log *slog.Logger) (*sql.DB, *settings.Store, *time.Location, error) {
	timezone := cfg.DB.Timezone
	if timezone == "" {
		bootstrap, err := db.Open(ctx, cfg.DB)
		if err != nil {
			return nil, nil, nil, err
		}
		probe := settings.New(bootstrap, encrypter, log)
		if err := probe.Load(ctx); err != nil {
			bootstrap.Close()
			return nil, nil, nil, err
		}
		timezone = probe.String(ctx, "timezone", "UTC")
		bootstrap.Close()
	}

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, nil, nil, err
	}
	cfg.DB.Timezone = timezone

	database, err := db.Open(ctx, cfg.DB)
	if err != nil {
		return nil, nil, nil, err
	}
	store := settings.New(database, encrypter, log).WithTTL(time.Duration(cfg.SettingsTTL) * time.Second)
	if err := store.Load(ctx); err != nil {
		database.Close()
		return nil, nil, nil, err
	}
	return database, store, loc, nil
}

var panelAction = regexp.MustCompile(`^[a-z_]+$`)

var functionPattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func functionName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !functionPattern.MatchString(r.PathValue("function")) {
			laravel.WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func panelActionName(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !panelAction.MatchString(r.PathValue("action")) {
			laravel.WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func storageRoot(publicStorage string) string {
	app := attachments.AppRoot(publicStorage)
	if app == "" {
		return ""
	}
	return filepath.Dir(app)
}
