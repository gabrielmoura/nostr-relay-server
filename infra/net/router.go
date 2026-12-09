package net

import (
	"net/http"
	"strconv"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/gabrielmoura/nostr-relay-server/graph"
	httphandler "github.com/gabrielmoura/nostr-relay-server/infra/handler/http"
	apihttp "github.com/gabrielmoura/nostr-relay-server/infra/handler/http/api"
	httpblossom "github.com/gabrielmoura/nostr-relay-server/infra/handler/http/blossom"
	wshandler "github.com/gabrielmoura/nostr-relay-server/infra/handler/ws"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/infra/net/middleware"
	"github.com/gabrielmoura/nostr-relay-server/infra/ratelimit"
	"github.com/gabrielmoura/nostr-relay-server/internal/dto"
	json "github.com/gabrielmoura/nostr-relay-server/internal/jsonx"
	relaysync "github.com/gabrielmoura/nostr-relay-server/pkg/relaySync"
	relaysyncfiber "github.com/gabrielmoura/nostr-relay-server/pkg/relaySync/fiber"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"go.uber.org/zap"
)

// RouterFactory gerencia a criação das aplicações Fiber
type RouterFactory struct {
	Config            *config.Config
	Logger            *zap.Logger
	RelaySyncAdapter  *relaysync.HTTPAdapter
	RelaySyncServices relaysyncfiber.Services
}

// NewRouter cria uma nova factory.
// Idealmente, config e logger devem ser passados aqui, não acessados globalmente.
func NewRouter() *RouterFactory {
	return &RouterFactory{
		Config: config.Cfg,
		Logger: log.Logger,
	}
}

// Build inicializa e retorna as instâncias interna e externa
func (r *RouterFactory) Build() (internal, external *fiber.App) {
	internal, external, _ = r.BuildWithError()
	return internal, external
}

func (r *RouterFactory) BuildWithError() (internal, external *fiber.App, err error) {
	fiberConf := r.fiberConfig()

	// 1. Setup Internal Server (Admin & Metrics)
	internal = fiber.New(fiberConf)
	r.setupLifecycleHooks(internal, "Internal Server")
	r.setupInternalRoutes(internal)

	// 2. Setup External Server (Public Relay)
	external = fiber.New(fiberConf)
	r.setupLifecycleHooks(external, "Relay Server")
	if err := r.setupExternalRoutes(external); err != nil {
		return nil, nil, err
	}

	return internal, external, nil
}

func (r *RouterFactory) fiberConfig() fiber.Config {
	config := fiber.Config{
		JSONEncoder:           json.Marshal,
		JSONDecoder:           json.Unmarshal,
		AppName:               r.Config.RelayInformation.Name,
		DisableStartupMessage: true,
	}

	trustedProxies := r.Config.Security.TrustedProxies
	if len(trustedProxies) == 0 {
		return config
	}

	config.ProxyHeader = fiber.HeaderXForwardedFor
	config.EnableIPValidation = true
	config.EnableTrustedProxyCheck = true
	config.TrustedProxies = trustedProxies
	return config
}

// setupLifecycleHooks configura logs de inicio e fim
func (r *RouterFactory) setupLifecycleHooks(app *fiber.App, serverName string) {
	app.Hooks().OnListen(func(data fiber.ListenData) error {
		// Verifica se é a porta principal ou interna para logar corretamente
		if data.Port == strconv.Itoa(r.Config.Port) {
			r.Logger.Info("Relay is listening", zap.String("address", data.Port))
		} else {
			r.Logger.Info(serverName+" is listening", zap.String("address", data.Port))
		}
		return nil
	})

	app.Hooks().OnShutdown(func() error {
		r.Logger.Info("Shutting down " + serverName)
		return nil
	})
}

// setupInternalRoutes configura rotas administrativas e métricas
func (r *RouterFactory) setupInternalRoutes(app *fiber.App) {
	p := fasthttpadaptor.NewFastHTTPHandler(promhttp.Handler())
	app.Get("/", httphandler.AdminUILanding())
	app.Get("/todash.css", httphandler.AdminUILandingCSS())

	app.Get("/metrics", func(c *fiber.Ctx) error {
		p(c.Context())
		return nil
	})
	app.Get("/health", httphandler.Readiness())

	// Internal blob previews power the admin panel. Unlike the public listener,
	// this route may serve objects that are still pending or under review.
	internalBlobMW := middleware.BlockIfStoreNotEnabled
	app.Get("/blob/:id", internalBlobMW, httpblossom.ManagementBlobHandler)
	app.Head("/blob/:id", internalBlobMW, httpblossom.ManagementBlobHandler)

	admin := app.Group("/admin", httphandler.AdminTokenMiddleware(r.Config))
	graphqlHandler := fasthttpadaptor.NewFastHTTPHandler(graph.HTTPHandler())
	admin.Post("/graphql", func(c *fiber.Ctx) error {
		graphqlHandler(c.Context())
		return nil
	})
	// Subscriptions use graphql-transport-ws because gqlgen's HTTP transport
	// cannot upgrade through the fasthttp adaptor. The admin token arrives in
	// the connection_init payload (browsers cannot set WebSocket headers), with
	// the X-Admin-Token header still accepted for non-browser clients.
	app.Get("/admin/graphql", func(c *fiber.Ctx) error {
		c.Locals("admin-token", c.Get("X-Admin-Token"))
		return c.Next()
	}, graph.WebSocketHandler(r.Config.AdminToken))
	schemaHandler := fasthttpadaptor.NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sdl, err := graph.SchemaSDL()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(sdl))
	}))
	admin.Get("/graphql/schema", func(c *fiber.Ctx) error {
		schemaHandler(c.Context())
		return nil
	})
	playgroundHandler := fasthttpadaptor.NewFastHTTPHandler(graph.PlaygroundHandler("/admin/graphql"))
	admin.Get("/graphql/playground", func(c *fiber.Ctx) error {
		playgroundHandler(c.Context())
		return nil
	})

	app.Get(httphandler.AdminUIBasePath(), httphandler.AdminUIIndex())
	app.Get(httphandler.AdminUIBasePath()+"/assets/*", httphandler.AdminUIAsset())
	app.Get(httphandler.AdminUIBasePath()+"/*", httphandler.AdminUISPAFallback())
}

// setupExternalRoutes configura as rotas públicas do Relay
func (r *RouterFactory) setupExternalRoutes(app *fiber.App) error {
	negentropyRateLimit := r.Config.NegentropyRateLimit
	negentropyLimiter := ratelimit.NewFromConfig(
		negentropyRateLimit.Enabled,
		negentropyRateLimit.RequestsPerSec,
		negentropyRateLimit.Burst,
		negentropyRateLimit.MaxClients,
		negentropyRateLimit.IdleTTLSeconds,
	)
	dmImportRateLimit := r.Config.DMImport.RateLimit
	dmImportLimiter := ratelimit.NewFromConfig(
		dmImportRateLimit.Enabled && r.Config.DMImport.Enabled,
		dmImportRateLimit.RequestsPerSec,
		dmImportRateLimit.Burst,
		dmImportRateLimit.MaxClients,
		dmImportRateLimit.IdleTTLSeconds,
	)
	// Middlewares Globais
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowMethods: "GET,POST,OPTIONS",
		AllowHeaders: "Accept,Authorization,Content-Type",
	}))
	app.Use(compress.New())

	app.Get("/nostr.png", httphandler.NostrIcon())
	// Public UI assets are a separate Vite bundle. Do not reuse /panel assets
	// here: the external listener must never expose admin application code.
	app.Get("/assets/*", httphandler.PublicUIAsset())

	// Rotas Auxiliares
	app.Get("/terms-of-service", httphandler.TermsOfService(r.Config))

	// Well-Known Handlers (NIPs)
	r.setupWellKnownRoutes(app)

	// Blossom / Upload Handlers
	r.setupBlossomRoutes(app)

	// NIP-FE is an opt-in finite HTTP transport. It must precede RootUpgrade,
	// whose fallback intentionally rejects non-WebSocket traffic.
	app.Post("/", apihttp.NIPFE(r.Config))

	// The public API exists only on the external listener. It is registered
	// before the root fallback, which otherwise intentionally returns 426.
	apihttp.New(r.Config).Register(app.Group("/api/v1"))
	if r.RelaySyncAdapter != nil {
		if err := RegisterRelaySync(app, r.Config.RelaySync, r.RelaySyncAdapter, r.RelaySyncServices); err != nil {
			return err
		}
	}

	// DM inbox: anonymous clients may publish private-message envelopes, while
	// reads require NIP-42 and are scoped to the authenticated user.
	app.Get("/inbox", httphandler.InboxUpgrade(r.Config), websocket.New(r.handleWebSocketConnection))

	// Rota Raiz: Lida com NIP-11 (Info) e Upgrade para WebSocket
	app.Use("/", httphandler.RootUpgradeWithPublicUI(r.Config, httphandler.PublicUIIndex(), negentropyLimiter, dmImportLimiter))
	app.Get("/", websocket.New(r.handleWebSocketConnection))
	return nil
}

func (r *RouterFactory) setupWellKnownRoutes(app *fiber.App) {
	wellKnown := app.Group("/.well-known")

	// NIP-96
	wellKnown.Get("/nostr/nip96.json", httphandler.NIP96(r.Config))

	// NIP-05 / Nostr.json
	wellKnown.Get("/nostr.json", httphandler.NostrJSON(r.Config))
}

func (r *RouterFactory) setupBlossomRoutes(app *fiber.App) {
	// Middleware específico para bloquear se o Store estiver desabilitado
	// Assumindo que middleware.BlockIfStoreNotEnabled é um fiber.Handler
	mw := middleware.BlockIfStoreNotEnabled

	app.Post("/upload", mw, httpblossom.UploadHandler)
	app.Put("/upload", mw, httpblossom.UploadHandler)
	app.Put("/mirror", mw, httpblossom.MirrorHandler)
	app.Put("/media", mw, httpblossom.MediaHandler)
	app.Head("/media", mw, httpblossom.MediaHandler)
	app.Get("/blob/:id", mw, httpblossom.BlobHandler)
	app.Head("/blob/:id", mw, httpblossom.BlobHandler)
	app.Put("/report", mw, httpblossom.ReportHandler)
	app.Get("/list/:id", mw, httpblossom.ListHandler)
}

// handleWebSocketConnection é o callback final do WebSocket
func (r *RouterFactory) handleWebSocketConnection(c *websocket.Conn) {
	wss, ok := c.Locals("wss").(*dto.WsServer)
	if !ok {
		// Logar erro caso o contexto não tenha sido setado corretamente
		return
	}
	wss.Conn = c
	wshandler.HandleConnection(wss)
}

// Router Função de entrada (Entrypoint) para manter compatibilidade com a chamada original
func Router() (internal, external *fiber.App) {
	factory := NewRouter()
	return factory.Build()
}
