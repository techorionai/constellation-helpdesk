// Package services is the composition root. It makes all adapters and use
// cases and connects them.
package services

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	auditpg "github.com/techorionai/constellation-platform-go/audit/postgres"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/auth/clientcred"
	"github.com/techorionai/constellation-platform-go/auth/introspect"
	"github.com/techorionai/constellation-platform-go/auth/jwt"
	"github.com/techorionai/constellation-platform-go/clientinfo"
	"github.com/techorionai/constellation-platform-go/clients/email"
	"github.com/techorionai/constellation-platform-go/clients/events"
	"github.com/techorionai/constellation-platform-go/clients/identity"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"
	clientvk "github.com/techorionai/constellation-platform-go/clients/valkey"
	"github.com/techorionai/constellation-platform-go/decorators"
	"github.com/techorionai/constellation-platform-go/eventtypes"
	"github.com/techorionai/constellation-platform-go/executor"
	"github.com/techorionai/constellation-platform-go/health"
	healthpg "github.com/techorionai/constellation-platform-go/health/postgres"
	healthvk "github.com/techorionai/constellation-platform-go/health/valkey"
	"github.com/techorionai/constellation-platform-go/manifest"
	"github.com/techorionai/constellation-platform-go/mcpserver"
	"github.com/techorionai/constellation-platform-go/migrate"
	migratepg "github.com/techorionai/constellation-platform-go/migrate/postgres"
	"github.com/techorionai/constellation-platform-go/outbox"
	outboxpg "github.com/techorionai/constellation-platform-go/outbox/postgres"
	"github.com/techorionai/constellation-platform-go/requestid"
	"github.com/techorionai/constellation-platform-go/retention"
	retentionpg "github.com/techorionai/constellation-platform-go/retention/postgres"
	"github.com/techorionai/constellation-platform-go/streams"
	streamsvk "github.com/techorionai/constellation-platform-go/streams/valkey"
	txpg "github.com/techorionai/constellation-platform-go/transaction/postgres"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/techorionai/constellation-helpdesk/api/openapi"
	"github.com/techorionai/constellation-helpdesk/internal/adapters/emailservice"
	"github.com/techorionai/constellation-helpdesk/internal/adapters/postgres"
	valkeyadapter "github.com/techorionai/constellation-helpdesk/internal/adapters/valkey"
	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/app/workers"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	httpapi "github.com/techorionai/constellation-helpdesk/internal/handlers/http"
	mcphandler "github.com/techorionai/constellation-helpdesk/internal/handlers/mcp"
	webui "github.com/techorionai/constellation-helpdesk/internal/handlers/web"
	inboundworker "github.com/techorionai/constellation-helpdesk/internal/handlers/worker/inbound"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/web"
)

// appName is the app key of the service. It is the stream name, the audit app,
// and the name of the service in the telemetry.
const appName = "helpdesk"

// Paths of the MCP endpoint and of its protected resource metadata (RFC 9728).
const (
	MCPPath      = "/mcp"
	MetadataPath = "/.well-known/oauth-protected-resource/mcp"
)

type options struct {
	log     *slog.Logger
	clock   func() time.Time
	version string
	webFS   fs.FS
	webSet  bool
	// inboundGroup and inboundStart are the consumer group of the inbound path and
	// its start ID. The defaults are the group helpdesk and the start ID 0.
	inboundGroup string
	inboundStart string
}

// Option changes the composition. The options are for tests. Production code
// uses the config.
type Option func(*options)

// WithLogger sets the logger of the service.
func WithLogger(l *slog.Logger) Option { return func(o *options) { o.log = l } }

// WithClock sets the clock of the commands.
func WithClock(now func() time.Time) Option { return func(o *options) { o.clock = now } }

// WithVersion sets the version that the MCP server shows to a client.
func WithVersion(v string) Option { return func(o *options) { o.version = v } }

// WithWebFS sets the files of the web UI. Without this option, the service uses
// the UI that is in the binary (nil if the build has no tag webui).
func WithWebFS(f fs.FS) Option { return func(o *options) { o.webFS, o.webSet = f, true } }

// WithInboundGroup sets the consumer group of the inbound email path and the
// start ID of a new group ("0" or "$"). The option is for tests, which share one
// stream. A group name is helpdesk or helpdesk.<name>. Without this option, the
// service uses the group helpdesk with the start ID 0.
func WithInboundGroup(group, startID string) Option {
	return func(o *options) { o.inboundGroup, o.inboundStart = group, startID }
}

// logNoWebUI writes the start log of a binary with no web UI.
func logNoWebUI(log *slog.Logger, files fs.FS) {
	if files == nil {
		log.Warn("the binary has no web UI")
	}
}

func newOptions(opts []Option) options {
	o := options{log: slog.Default(), version: "dev"}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// App is a running service.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	db     *clientpg.Client
	kv     *clientvk.Client
	pgChk  *healthpg.Checker
	state  *health.State
	adminL net.Listener
	admin  *http.Server
	pubL   net.Listener
	pub    *http.Server
	verify *jwt.Verifier

	// stopPublishers stops the publishers of the manifest and of the event
	// types.
	stopPublishers context.CancelFunc
	publisherWG    sync.WaitGroup

	// stopBackground stops the two relays, the retention runner, and the reply
	// worker. bgCtx is the context of these jobs.
	stopBackground context.CancelFunc
	bgCtx          context.Context
	backgroundWG   sync.WaitGroup

	serveWG   sync.WaitGroup
	closeOnce sync.Once
}

// PublicAddr returns the address of the public listener.
func (a *App) PublicAddr() string { return a.pubL.Addr().String() }

// AdminAddr returns the address of the admin listener.
func (a *App) AdminAddr() string { return a.adminL.Addr().String() }

type funcChecker struct {
	name string
	fn   func() error
}

func (c funcChecker) Name() string                { return c.name }
func (c funcChecker) Check(context.Context) error { return c.fn() }

// errorLevel logs an error that the caller caused at the info level.
func errorLevel(err error) slog.Level {
	if _, ok := apperrors.AsValidationError(err); ok {
		return slog.LevelInfo
	}
	if pe, ok := apperrors.AsProblem(err); ok && pe.Status < http.StatusInternalServerError {
		return slog.LevelInfo
	}
	return slog.LevelError
}

// Start runs the startup order of the service and returns when the public
// server runs. On an error it releases everything that it made. The readiness
// stays 503 until the manifest and the event types are published.
func Start(ctx context.Context, cfg config.Config, opts ...Option) (_ *App, err error) {
	o := newOptions(opts)
	log := o.log
	a := &App{cfg: cfg, log: log}
	defer func() {
		if err != nil {
			a.release(context.WithoutCancel(ctx))
		}
	}()

	// 1. The checks of the embedded files stop the start before any connection.
	scopes, err := httpapi.NewScopeTable(openapi.Spec)
	if err != nil {
		return nil, err
	}
	if err := httpapi.CheckAuditRoutes(scopes); err != nil {
		return nil, err
	}
	perms, err := manifest.Load(openapi.Files, openapi.HelpdeskManifestPath)
	if err != nil {
		return nil, fmt.Errorf("own manifest: %w", err)
	}
	reg, err := eventtypes.Load(openapi.Files, openapi.HelpdeskEventTypesPath)
	if err != nil {
		return nil, fmt.Errorf("own event types: %w", err)
	}
	if reg.App != appName {
		return nil, fmt.Errorf("own event types: the app is %q, want %q", reg.App, appName)
	}
	tokens, err := clientcred.New(cfg.Client)
	if err != nil {
		return nil, fmt.Errorf("client credentials: %w", err)
	}
	idc, err := identity.New(cfg.Identity, tokens, []string{"identity:manifest:publish"})
	if err != nil {
		return nil, fmt.Errorf("identity client: %w", err)
	}
	manifestPublisher := manifest.NewPublisher(identity.NewManifestRegistry(idc), perms, manifest.WithLogger(log))
	emailSend, err := email.New(cfg.Email.ClientConfig(), tokens, []string{emailservice.ScopeSend})
	if err != nil {
		return nil, fmt.Errorf("email client (send): %w", err)
	}
	emailRead, err := email.New(cfg.Email.ClientConfig(), tokens, []string{emailservice.ScopeRead})
	if err != nil {
		return nil, fmt.Errorf("email client (read): %w", err)
	}
	evc, err := events.New(cfg.Events, tokens, []string{"events:event_type:register"})
	if err != nil {
		return nil, fmt.Errorf("events client: %w", err)
	}
	typesPublisher := eventtypes.NewPublisher(events.NewEventTypeRegistry(evc), reg, eventtypes.WithLogger(log))
	// The verifiers do not call the network at make time. They are made before
	// the connections, so that a wrong config stops the start early.
	if a.verify, err = jwt.New(cfg.Auth.JWT()); err != nil {
		return nil, fmt.Errorf("make the JWT verifier: %w", err)
	}
	apiVerifier, err := introspect.New(cfg.Auth.IntrospectConfig(), tokens)
	if err != nil {
		return nil, fmt.Errorf("make the API token verifier: %w", err)
	}
	proxies, err := cfg.HTTP.TrustedProxyPrefixes()
	if err != nil {
		return nil, fmt.Errorf("%sHTTP__TRUSTED_PROXIES: %w", config.Prefix, err)
	}
	origins, err := cfg.MCP.OriginList()
	if err != nil {
		return nil, fmt.Errorf("%sMCP__ALLOWED_ORIGINS: %w", config.Prefix, err)
	}
	webOrigins, err := cfg.WebForm.OriginList()
	if err != nil {
		return nil, fmt.Errorf("%sWEBFORM__ALLOWED_ORIGINS: %w", config.Prefix, err)
	}

	// 2. Connect to PostgreSQL and Valkey. Start the admin server. /livez is
	// 200. /readyz is 503.
	if a.db, err = clientpg.New(ctx, cfg.Database); err != nil {
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	if a.kv, err = clientvk.New(ctx, cfg.Valkey); err != nil {
		return nil, fmt.Errorf("connect to Valkey: %w", err)
	}
	if a.pgChk, err = healthpg.NewChecker(ctx, a.db.Pool); err != nil {
		return nil, fmt.Errorf("make PostgreSQL checker: %w", err)
	}
	var migrated atomic.Bool
	a.state = health.NewState(
		a.pgChk,
		healthvk.NewChecker(a.kv.Raw),
		funcChecker{"migrations", func() error {
			if !migrated.Load() {
				return errors.New("migrations are not done")
			}
			return nil
		}},
		manifestPublisher.Checker(),
		typesPublisher.Checker(),
	)
	if a.adminL, err = (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Admin.Addr); err != nil {
		return nil, fmt.Errorf("listen on the admin address: %w", err)
	}
	a.admin = &http.Server{
		Handler:           health.NewHandler(a.state, cfg.Admin),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	a.serve(a.admin, a.adminL, "admin")

	// 3. Run the migrations with the advisory lock: the outbox set, the audit
	// outbox set, and then the own set.
	if err := RunMigrations(ctx, a.db); err != nil {
		return nil, err
	}
	migrated.Store(true)

	// 4. Start the two relays, the retention runner, and the revocation
	// listener. The relays read the outbox tables, thus they start after the
	// migrations.
	eventsRelay, auditRelay, err := a.startBackground(ctx, apiVerifier)
	if err != nil {
		return nil, err
	}

	// 5. Publish the manifest and the event types in the background. A producer
	// gets a token for the audience events only after the registration.
	pubCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	a.stopPublishers = stop
	a.publisherWG.Add(2)
	go func() {
		defer a.publisherWG.Done()
		if err := manifestPublisher.Run(pubCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("the own manifest is not published", "error", err)
		}
	}()
	go func() {
		defer a.publisherWG.Done()
		if err := typesPublisher.Run(pubCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("the own event types are not registered", "error", err)
		}
	}()

	// 6. Make the writers, the commands, and the queries, and start the public
	// server.
	eventWriter, err := outboxpg.NewWriter(a.db.Pool, outbox.Config{App: reg.App, Types: reg.Types()})
	if err != nil {
		return nil, fmt.Errorf("make the event writer: %w", err)
	}
	auditWriter, err := audit.New(auditpg.NewInserter(), audit.Config{App: appName, ClientID: cfg.Client.ID})
	if err != nil {
		return nil, fmt.Errorf("make the audit writer: %w", err)
	}
	tx := txpg.NewTransactor(a.db.Pool)
	repo := postgres.New(a.db.Pool)
	refusals, err := commands.NewRefusals(commands.RefusalsDeps{
		Tx: tx, Writer: auditWriter, Limiter: commands.NewRefusedLimiter(cfg.Audit.RefusedLimitPerMinute, nil),
		NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	ticketRepo := postgres.NewTickets(a.db.Pool)
	slaStore := postgres.NewSLA(a.db.Pool)
	deps := commands.Deps{
		Repo: repo, Tx: tx, Events: eventWriter, Audit: auditWriter, Refusals: refusals,
		NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	}
	createCustomer, err := commands.NewCreateCustomer(deps)
	if err != nil {
		return nil, err
	}
	updateCustomer, err := commands.NewUpdateCustomer(deps)
	if err != nil {
		return nil, err
	}
	ticketDeps := commands.TicketDeps{
		Repo: ticketRepo, SLA: slaStore, ClientID: cfg.Client.ID, Tx: tx, Events: eventWriter, Audit: auditWriter, Refusals: refusals,
		NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	}
	createTicket, err := commands.NewCreateTicket(ticketDeps)
	if err != nil {
		return nil, err
	}
	updateTicket, err := commands.NewUpdateTicket(ticketDeps)
	if err != nil {
		return nil, err
	}
	messageRepo := postgres.NewMessages(a.db.Pool)
	repliesWorker, err := workers.NewRepliesWorker(workers.RepliesDeps{
		Messages: messageRepo, Mailer: emailservice.New(emailSend, emailRead),
		From: cfg.Email.From, FromName: cfg.Email.FromName,
		PollInterval: cfg.Replies.PollInterval, MaxAge: cfg.Replies.MaxAge, Lease: cfg.Replies.Lease,
		BatchSize: cfg.Replies.BatchSize, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	replyToTicket, err := commands.NewReplyToTicket(commands.ReplyDeps{
		Tickets: ticketRepo, Customers: repo, Messages: messageRepo, Tx: tx, Events: eventWriter, Audit: auditWriter,
		Refusals: refusals, ClientID: cfg.Client.ID, NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify,
		NotifyReply: repliesWorker.Notify, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	a.startReplies(repliesWorker)
	slaWorker, err := workers.NewSLAWorker(workers.SLADeps{
		Store: slaStore, Tx: tx, Events: eventWriter, ClientID: cfg.Client.ID, NotifyEvents: eventsRelay.Notify,
		PollInterval: cfg.SLA.PollInterval, BatchSize: cfg.SLA.BatchSize, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	a.startSLA(slaWorker)
	updateSlaPolicy, err := commands.NewUpdateSlaPolicy(commands.SlaPolicyDeps{
		Store: slaStore, Tx: tx, Events: eventWriter, Audit: auditWriter, Refusals: refusals,
		NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	teamStore := postgres.NewTeams(a.db.Pool)
	teamDeps := commands.TeamDeps{
		Teams: teamStore, Tx: tx, Audit: auditWriter, Refusals: refusals, NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	}
	createTeam, err := commands.NewCreateTeam(teamDeps)
	if err != nil {
		return nil, err
	}
	updateTeam, err := commands.NewUpdateTeam(teamDeps)
	if err != nil {
		return nil, err
	}
	deleteTeam, err := commands.NewDeleteTeam(teamDeps)
	if err != nil {
		return nil, err
	}
	addTeamMember, err := commands.NewAddTeamMember(teamDeps)
	if err != nil {
		return nil, err
	}
	removeTeamMember, err := commands.NewRemoveTeamMember(teamDeps)
	if err != nil {
		return nil, err
	}
	assignTicket, err := commands.NewAssignTicket(commands.AssignDeps{
		Repo: ticketRepo, Teams: teamStore, Tx: tx, Events: eventWriter, Audit: auditWriter, Refusals: refusals,
		NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify, Log: log, Now: o.clock,
	})
	if err != nil {
		return nil, err
	}
	if cfg.Inbound.Enabled() {
		inboundDeps := inboundStartDeps{
			group: o.inboundGroup, startID: o.inboundStart,
			tokens: tokens, tx: tx, events: eventWriter, customers: repo, tickets: ticketRepo, messages: messageRepo, sla: slaStore,
			eventsRelay: eventsRelay, auditRelay: auditRelay, clock: o.clock,
		}
		if err := a.startInbound(inboundDeps); err != nil {
			return nil, err
		}
	}
	var webFormUC httpapi.WebFormService
	if cfg.WebForm.Enabled {
		webForm, err := a.makeWebForm(tx, eventWriter, repo, ticketRepo, messageRepo, slaStore, eventsRelay, auditRelay, o.clock)
		if err != nil {
			return nil, err
		}
		webFormUC = webForm
	}
	a.verify.Start(context.WithoutCancel(ctx))
	observe := []decorators.Option{decorators.WithLogger(log), decorators.WithErrorLevel(errorLevel)}
	createCustomerUC := decorators.ApplyTracing(decorators.ApplyLogging(createCustomer, "CreateCustomer", observe...), "CreateCustomer")
	updateCustomerUC := decorators.ApplyTracing(decorators.ApplyLogging(updateCustomer, "UpdateCustomer", observe...), "UpdateCustomer")
	getCustomerUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewGetCustomer(repo), "GetCustomer", observe...), "GetCustomer")
	lookupCustomerUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewLookupCustomer(repo), "LookupCustomer", observe...), "LookupCustomer")
	listCustomersUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListCustomers(repo), "ListCustomers", observe...), "ListCustomers")
	createTicketUC := decorators.ApplyTracing(decorators.ApplyLogging(createTicket, "CreateTicket", observe...), "CreateTicket")
	updateTicketUC := decorators.ApplyTracing(decorators.ApplyLogging(updateTicket, "UpdateTicket", observe...), "UpdateTicket")
	getTicketUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewGetTicket(ticketRepo), "GetTicket", observe...), "GetTicket")
	listTicketsUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListTickets(ticketRepo), "ListTickets", observe...), "ListTickets")
	replyToTicketUC := decorators.ApplyTracing(decorators.ApplyLogging(replyToTicket, "ReplyToTicket", observe...), "ReplyToTicket")
	listTicketMessagesUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListTicketMessages(ticketRepo, messageRepo), "ListTicketMessages", observe...), "ListTicketMessages")
	listSlaPoliciesUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListSlaPolicies(slaStore), "ListSlaPolicies", observe...), "ListSlaPolicies")
	updateSlaPolicyUC := decorators.ApplyTracing(decorators.ApplyLogging(updateSlaPolicy, "UpdateSlaPolicy", observe...), "UpdateSlaPolicy")
	assignTicketUC := decorators.ApplyTracing(decorators.ApplyLogging(assignTicket, "AssignTicket", observe...), "AssignTicket")
	listTeamsUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListTeams(teamStore), "ListTeams", observe...), "ListTeams")
	getTeamUC := decorators.ApplyTracing(decorators.ApplyLogging(queries.NewGetTeam(teamStore), "GetTeam", observe...), "GetTeam")
	createTeamUC := decorators.ApplyTracing(decorators.ApplyLogging(createTeam, "CreateTeam", observe...), "CreateTeam")
	updateTeamUC := decorators.ApplyTracing(decorators.ApplyLogging(updateTeam, "UpdateTeam", observe...), "UpdateTeam")
	deleteTeamUC := decorators.ApplyTracingNoResult(decorators.ApplyLoggingNoResult(
		executor.Executor[commands.DeleteTeam](deleteTeam), "DeleteTeam", observe...), "DeleteTeam")
	listTeamMembersUC := decorators.ApplyTracing(decorators.ApplyLogging(
		queries.NewListTeamMembers(teamStore), "ListTeamMembers", observe...), "ListTeamMembers")
	addTeamMemberUC := decorators.ApplyTracing(decorators.ApplyLogging(addTeamMember, "AddTeamMember", observe...), "AddTeamMember")
	removeTeamMemberUC := decorators.ApplyTracingNoResult(decorators.ApplyLoggingNoResult(
		executor.Executor[commands.RemoveTeamMember](removeTeamMember), "RemoveTeamMember", observe...), "RemoveTeamMember")
	verifier := auth.ByFormat(a.verify, apiVerifier)
	api := httpapi.New(httpapi.Deps{
		AssignTicket: assignTicketUC, ListTeams: listTeamsUC, GetTeam: getTeamUC, CreateTeam: createTeamUC, UpdateTeam: updateTeamUC,
		DeleteTeam: deleteTeamUC, ListTeamMembers: listTeamMembersUC, AddTeamMember: addTeamMemberUC, RemoveTeamMember: removeTeamMemberUC,
		ListSlaPolicies: listSlaPoliciesUC, UpdateSlaPolicy: updateSlaPolicyUC,
		CreateCustomer: createCustomerUC, UpdateCustomer: updateCustomerUC, GetCustomer: getCustomerUC,
		LookupCustomer: lookupCustomerUC, ListCustomers: listCustomersUC,
		CreateTicket: createTicketUC, UpdateTicket: updateTicketUC, GetTicket: getTicketUC, ListTickets: listTicketsUC,
		ListTicketMessages: listTicketMessagesUC, ReplyToTicket: replyToTicketUC,
		Verifier: verifier,
		Scopes:   scopes,
		Log:      log,
		WebForm:  webFormUC, WebFormEnabled: cfg.WebForm.Enabled, WebFormOrigins: webOrigins,
		AuditDenied: func(ctx context.Context, p auth.Principal, action, targetType, targetID string) {
			refusals.Write(ctx, p, commands.Refused{
				Action: action, Result: audit.Denied, TargetType: targetType, TargetID: targetID,
				Code: commands.CodeForbidden, Summary: "Request denied",
			})
		},
		AuditInvalid: func(ctx context.Context, p auth.Principal, action, targetType, targetID, code string) {
			refusals.Write(ctx, p, commands.Refused{
				Action: action, Result: audit.Invalid, TargetType: targetType, TargetID: targetID,
				Code: code, Summary: "Request not valid",
			})
		},
	})
	onRefused, onInvalid := mcphandler.Hooks(refusals.Write)
	mcpSrv, err := mcpserver.New(mcpserver.Config{
		App: appName, Name: appName, Version: o.version, Verifier: verifier,
		ResourceURL:          cfg.PublicBaseURL + MCPPath,
		AuthorizationServers: []string{cfg.Auth.Issuer},
		AllowedOrigins:       origins,
		OnRefused:            onRefused,
		OnInvalid:            onInvalid,
	})
	if err != nil {
		return nil, fmt.Errorf("make the MCP server: %w", err)
	}
	if err := mcphandler.Register(mcpSrv, mcphandler.Deps{
		CreateCustomer: createCustomerUC, UpdateCustomer: updateCustomerUC, GetCustomer: getCustomerUC,
		LookupCustomer: lookupCustomerUC, ListCustomers: listCustomersUC,
		CreateTicket: createTicketUC, UpdateTicket: updateTicketUC, GetTicket: getTicketUC, ListTickets: listTicketsUC,
		ListMessages: listTicketMessagesUC, ReplyToTicket: replyToTicketUC,
		ListSlaPolicies: listSlaPoliciesUC, UpdateSlaPolicy: updateSlaPolicyUC,
		AssignTicket: assignTicketUC, ListTeams: listTeamsUC, GetTeam: getTeamUC, CreateTeam: createTeamUC, UpdateTeam: updateTeamUC,
		DeleteTeam: deleteTeamUC, ListTeamMembers: listTeamMembersUC, AddTeamMember: addTeamMemberUC, RemoveTeamMember: removeTeamMemberUC,
	}); err != nil {
		return nil, fmt.Errorf("add the MCP tools: %w", err)
	}
	if err := mcpSrv.AddLinkTemplates(mcphandler.LinkTemplates(cfg.PublicBaseURL)); err != nil {
		return nil, fmt.Errorf("add the link templates: %w", err)
	}
	// The /mcp route is outside the scope table of the REST server. The mcpserver
	// package checks the scopes of each tool.
	mux := http.NewServeMux()
	mux.Handle(MCPPath, mcpSrv.Handler())
	mux.Handle(MetadataPath, mcpSrv.MetadataHandler())
	webFiles := o.webFS
	if !o.webSet {
		webFiles = web.FS()
	}
	logNoWebUI(o.log, webFiles)
	ui, err := webui.New(webFiles, cfg.Auth.Issuer, cfg.UI.ClientID, cfg.WebFormOrgName())
	if err != nil {
		return nil, fmt.Errorf("make the web UI handler: %w", err)
	}
	// The REST handler owns /v1/ and /v1. Each other path goes to the UI.
	mux.Handle("/v1/", api.Handler())
	mux.Handle("/v1", api.Handler())
	mux.Handle("/", ui)
	handler := otelhttp.NewHandler(
		requestid.Middleware()(clientinfo.Middleware(clientinfo.Config{TrustedProxies: proxies})(mux)), appName)
	if a.pubL, err = (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTP.Addr); err != nil {
		return nil, fmt.Errorf("listen on the public address: %w", err)
	}
	a.pub = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	a.serve(a.pub, a.pubL, "public")
	a.state.MarkStarted()
	return a, nil
}

// startReplies starts the reply worker. It stops with the other background jobs.
func (a *App) startReplies(w *workers.RepliesWorker) {
	a.backgroundWG.Add(1)
	go func() {
		defer a.backgroundWG.Done()
		_ = w.Run(a.bgCtx)
	}()
}

// startSLA starts the SLA worker. It stops with the other background jobs.
func (a *App) startSLA(w *workers.SLAWorker) {
	a.backgroundWG.Add(1)
	go func() {
		defer a.backgroundWG.Done()
		_ = w.Run(a.bgCtx)
	}()
}

// makeWebForm makes the use cases of the public web form. The audit actor of
// its entries is system (plan 014 D10).
func (a *App) makeWebForm(tx *txpg.Transactor, events outbox.Writer, customerRepo *postgres.Customers, ticketRepo *postgres.Tickets,
	messageRepo *postgres.Messages, slaStore *postgres.SLA, eventsRelay, auditRelay *outbox.Relay, clock func() time.Time) (*commands.WebForm, error) {
	w := a.cfg.WebForm
	systemAudit, err := audit.New(auditpg.NewInserter(), audit.Config{App: appName, ClientID: SystemActor})
	if err != nil {
		return nil, fmt.Errorf("make the system audit writer: %w", err)
	}
	limiter, err := valkeyadapter.NewLimiter(a.kv.Raw, a.kv.Keys.Key)
	if err != nil {
		return nil, err
	}
	used, err := valkeyadapter.NewChallenges(a.kv.Raw, a.kv.Keys.Key)
	if err != nil {
		return nil, err
	}
	return commands.NewWebForm(commands.WebFormDeps{
		Key: []byte(w.ChallengeKey.Reveal()), MaxNumber: w.ChallengeMaxNumber, TTL: w.ChallengeTTL,
		ChallengeIPLimit: w.ChallengeIPLimitPerMinute, SubmitIPLimit: w.SubmitIPLimitPerHour,
		MaxNewTicketsPerSender: w.MaxNewTicketsPerSenderPerHour, MaxNewTickets: w.MaxNewTicketsPerHour,
		Limiter: limiter, Challenges: used, Store: postgres.NewWebForm(a.db.Pool),
		Customers: customerRepo, Tickets: ticketRepo, Messages: messageRepo, SLA: slaStore,
		Tx: tx, Events: events, Audit: systemAudit, ClientID: a.cfg.Client.ID,
		NotifyEvents: eventsRelay.Notify, NotifyAudit: auditRelay.Notify, Log: a.log, Now: clock,
	})
}

// SystemActor is the client ID of the audit writer of the inbound email path. A
// change that an inbound email makes has no principal.
const SystemActor = "system"

// EmailStream is the app of the stream that the inbound path reads.
const EmailStream = "email"

// inboundStartDeps are the parts of the composition that the inbound path
// uses.
type inboundStartDeps struct {
	tokens      auth.TokenSource
	tx          *txpg.Transactor
	events      outbox.Writer
	customers   *postgres.Customers
	tickets     *postgres.Tickets
	messages    *postgres.Messages
	sla         *postgres.SLA
	eventsRelay *outbox.Relay
	auditRelay  *outbox.Relay
	clock       func() time.Time
	// group and startID are the consumer group and its start ID. Empty values
	// mean the group helpdesk and the start ID 0.
	group, startID string
}

// startInbound makes the consumer of the stream of the email service and starts
// it in the background. The consumer group reads the retained events from the
// start of the stream at the first start. The consumer never drops a message, so
// an event stays pending while PostgreSQL is not available (plan 033 D2). The
// consumer stops with the other background jobs.
func (a *App) startInbound(d inboundStartDeps) error {
	if d.sla == nil {
		return errors.New("start the inbound email: the SLA store is required")
	}
	cfg := a.cfg
	addresses, err := cfg.Inbound.AddressList()
	if err != nil {
		return fmt.Errorf("%sINBOUND__ADDRESSES: %w", config.Prefix, err)
	}
	readCfg := cfg.Email.ClientConfig()
	readCfg.Timeout = cfg.Inbound.ReadTimeout
	emailInbound, err := email.New(readCfg, d.tokens, []string{emailservice.ScopeInboundRead}, email.WithMaxResponseBytes(inboundMaxResponse))
	if err != nil {
		return fmt.Errorf("email client (inbound read): %w", err)
	}
	systemAudit, err := audit.New(auditpg.NewInserter(), audit.Config{App: appName, ClientID: SystemActor})
	if err != nil {
		return fmt.Errorf("make the system audit writer: %w", err)
	}
	cmd, err := commands.NewReceiveInboundEmail(commands.InboundDeps{
		Reader: emailservice.NewInboundReader(emailInbound), Store: postgres.NewInbound(a.db.Pool),
		Customers: d.customers, Tickets: d.tickets, Messages: d.messages, SLA: d.sla, Tx: d.tx, Events: d.events, Audit: systemAudit,
		ClientID: cfg.Client.ID, Policy: domain.InboundPolicy{Addresses: addresses, FromAddress: cfg.Email.From},
		MaxNewTicketsPerSender: cfg.Inbound.MaxNewTicketsPerSenderPerHour, MaxNewUnverifiedTickets: cfg.Inbound.MaxNewUnverifiedTicketsPerHour,
		NotifyEvents: d.eventsRelay.Notify, NotifyAudit: d.auditRelay.Notify, Log: a.log, Now: d.clock,
	})
	if err != nil {
		return err
	}
	// The logging decorator is not used: a stop of the service gives a canceled
	// context, and the handler decides what to log (plan 033 D13).
	handler, err := inboundworker.New(decorators.ApplyTracing(executor.ExecutorWithReturn[commands.ReceiveInboundEmail, string](cmd), "ReceiveInboundEmail"), a.log)
	if err != nil {
		return err
	}
	groupName, startID := d.group, d.startID
	if groupName == "" {
		groupName, startID = appName, "0"
	}
	group, err := streamsvk.NewGroup(a.kv.Raw, streamsvk.GroupConfig{App: appName, Stream: EmailStream, Group: groupName, StartID: startID})
	if err != nil {
		return fmt.Errorf("make the inbound consumer group: %w", err)
	}
	consumer, err := streams.NewConsumer(group, handler.Handle, streams.ConsumerOptions{
		NeverDrop: true, ClaimIdle: cfg.Inbound.ClaimIdle, Logger: a.log,
	})
	if err != nil {
		return fmt.Errorf("make the inbound consumer: %w", err)
	}
	a.backgroundWG.Add(1)
	go func() {
		defer a.backgroundWG.Done()
		_ = consumer.Run(a.bgCtx)
	}()
	return nil
}

// inboundMaxResponse is the response size limit of the client that reads
// inbound messages. A message can be about 30 MiB (platform-go usage guide).
const inboundMaxResponse = 64 << 20

func (a *App) serve(srv *http.Server, l net.Listener, name string) {
	a.serveWG.Add(1)
	go func() {
		defer a.serveWG.Done()
		if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.log.Error("server stopped", "server", name, "error", err)
		}
	}()
}

// Shutdown stops the service in the order of the platform-go guide: drain the
// admin server, stop the public server, stop the publishers, the relays, and
// the retention runner, close the clients, and stop the admin server last.
func (a *App) Shutdown(ctx context.Context) error {
	var errs []error
	if a.state != nil {
		a.state.MarkDraining()
		t := time.NewTimer(a.cfg.Admin.DrainDelay)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
		}
	}
	if a.pub != nil {
		errs = append(errs, a.pub.Shutdown(ctx))
	}
	a.release(ctx)
	return errors.Join(errs...)
}

// release stops everything that Start made. It is safe to call it more than
// one time.
func (a *App) release(ctx context.Context) {
	a.closeOnce.Do(func() {
		if a.pub != nil {
			_ = a.pub.Close()
		}
		if a.stopPublishers != nil {
			a.stopPublishers()
			a.publisherWG.Wait()
		}
		if a.stopBackground != nil {
			a.stopBackground()
			a.backgroundWG.Wait()
		}
		if a.verify != nil {
			a.verify.Close()
		}
		if a.pgChk != nil {
			a.pgChk.Close()
		}
		if a.kv != nil {
			a.kv.Close()
		}
		if a.db != nil {
			a.db.Close()
		}
		if a.admin != nil {
			sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = a.admin.Shutdown(sctx)
			cancel()
		}
		if a.adminL != nil {
			_ = a.adminL.Close()
		}
		if a.pubL != nil {
			_ = a.pubL.Close()
		}
		a.serveWG.Wait()
	})
}

// RunMigrations runs the migrations of the service with the advisory lock. The
// order is the outbox set, the audit outbox set, and then the own set.
func RunMigrations(ctx context.Context, db *clientpg.Client) error {
	outboxMigrator, err := migratepg.NewMigrator(db.Pool, outboxpg.Migrations(),
		migratepg.MigratorOptions{MigrationsTable: outboxpg.MigrationsTable})
	if err != nil {
		return fmt.Errorf("make the outbox migrator: %w", err)
	}
	if _, err := migrate.Run(ctx, migratepg.NewLocker(db.Pool, outboxpg.MigrationsTable), outboxMigrator,
		migrate.Options{Name: outboxpg.MigrationsTable}); err != nil {
		return fmt.Errorf("run the outbox migrations: %w", err)
	}
	auditMigrator, err := migratepg.NewMigrator(db.Pool, auditpg.Migrations(),
		migratepg.MigratorOptions{MigrationsTable: auditpg.MigrationsTable})
	if err != nil {
		return fmt.Errorf("make the audit outbox migrator: %w", err)
	}
	if _, err := migrate.Run(ctx, migratepg.NewLocker(db.Pool, auditpg.MigrationsTable), auditMigrator,
		migrate.Options{Name: auditpg.MigrationsTable}); err != nil {
		return fmt.Errorf("run the audit outbox migrations: %w", err)
	}
	migrator, err := migratepg.NewMigrator(db.Pool, migrations.Files, migratepg.MigratorOptions{})
	if err != nil {
		return fmt.Errorf("make the migrator: %w", err)
	}
	if _, err := migrate.Run(ctx, migratepg.NewLocker(db.Pool, ""), migrator, migrate.Options{}); err != nil {
		return fmt.Errorf("run the migrations: %w", err)
	}
	return nil
}

// startBackground starts the event relay, the audit relay, the retention
// runner, and the revocation listener in goroutines. It returns the relays, so
// that a commit can tell them about a new row.
func (a *App) startBackground(ctx context.Context, apiVerifier *introspect.Verifier) (eventsRelay, auditRelay *outbox.Relay, err error) {
	eventsRelay, err = outbox.NewRelay(outboxpg.NewStore(a.db.Pool), streamsvk.NewPublisher(a.kv.Raw, appName),
		outbox.RelayOptions{Name: "events", Logger: a.log})
	if err != nil {
		return nil, nil, fmt.Errorf("make the event relay: %w", err)
	}
	auditStore, err := outboxpg.NewStoreFor(a.db.Pool, auditpg.Table)
	if err != nil {
		return nil, nil, fmt.Errorf("make the audit outbox store: %w", err)
	}
	auditRelay, err = outbox.NewRelay(auditStore, streamsvk.NewPublisher(a.kv.Raw, appName, streamsvk.WithFamily(streams.Audit)),
		outbox.RelayOptions{Name: "audit", Logger: a.log})
	if err != nil {
		return nil, nil, fmt.Errorf("make the audit relay: %w", err)
	}
	outboxPurger, err := retentionpg.NewTablePurger(a.db.Pool, retentionpg.TableSpec{Table: outboxpg.Table, TimeColumn: "published_at"})
	if err != nil {
		return nil, nil, fmt.Errorf("make the outbox purger: %w", err)
	}
	auditPurger, err := retentionpg.NewTablePurger(a.db.Pool, retentionpg.TableSpec{Table: auditpg.Table, TimeColumn: "published_at"})
	if err != nil {
		return nil, nil, fmt.Errorf("make the audit outbox purger: %w", err)
	}
	locker, err := retentionpg.NewLocker(a.db.Pool)
	if err != nil {
		return nil, nil, fmt.Errorf("make the retention locker: %w", err)
	}
	inboundPurger, err := retentionpg.NewTablePurger(a.db.Pool, retentionpg.TableSpec{
		Table: "inbound_emails", TimeColumn: "processed_at", KeyColumn: "inbound_message_id",
	})
	if err != nil {
		return nil, nil, fmt.Errorf("make the inbound log purger: %w", err)
	}
	r := a.cfg.Retention
	runner, err := retention.NewRunner(locker, []retention.Job{
		{Name: "inbound_log", Config: r.InboundLog, DefaultPeriod: config.DefaultInboundLogPeriod, Purger: inboundPurger},
		{Name: "outbox", Config: r.Outbox, DefaultPeriod: config.DefaultEventRetentionPeriod, Purger: outboxPurger},
		{
			Name: "event_stream", Config: r.EventStream, DefaultPeriod: config.DefaultEventRetentionPeriod,
			Purger: streamsvk.NewTrimPurger(a.kv.Raw, appName),
		},
		{Name: "audit_outbox", Config: r.AuditOutbox, DefaultPeriod: config.DefaultAuditRetentionPeriod, Purger: auditPurger},
		{
			Name: "audit_stream", Config: r.AuditStream, DefaultPeriod: config.DefaultAuditRetentionPeriod,
			Purger: streamsvk.NewTrimPurger(a.kv.Raw, appName, streamsvk.WithFamily(streams.Audit)),
		},
	}, retention.RunnerOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("make the retention runner: %w", err)
	}
	revocation, err := introspect.NewRevocationListener(apiVerifier, a.kv.Raw, a.cfg.Auth.Introspect.Revocation,
		introspect.WithRevocationLogger(a.log))
	if err != nil {
		return nil, nil, fmt.Errorf("make the revocation listener: %w", err)
	}
	bgCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	a.stopBackground, a.bgCtx = stop, bgCtx
	a.backgroundWG.Add(4)
	go func() {
		defer a.backgroundWG.Done()
		_ = revocation.Run(bgCtx)
	}()
	go func() {
		defer a.backgroundWG.Done()
		_ = eventsRelay.Run(bgCtx)
	}()
	go func() {
		defer a.backgroundWG.Done()
		_ = auditRelay.Run(bgCtx)
	}()
	go func() {
		defer a.backgroundWG.Done()
		_ = runner.Run(bgCtx)
	}()
	return eventsRelay, auditRelay, nil
}
