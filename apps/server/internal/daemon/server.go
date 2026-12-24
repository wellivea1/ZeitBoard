package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"non24.app/core/recompute"
	"non24.app/server/internal/analysis"
	"non24.app/server/internal/api"
	"non24.app/server/internal/chatgpt"
	"non24.app/server/internal/config"
	"non24.app/server/internal/portal"
	"non24.app/server/internal/portalbridge"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/readmodel"
	"non24.app/server/internal/store"
)

const shutdownTimeout = 15 * time.Second

// DatabaseName is the server's records in its data folder.
const DatabaseName = "zeitboardd.db"

func ValidateConfig(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if _, err := newProvider(cfg); err != nil {
		return err
	}
	if _, err := cfg.TLSConfig(); err != nil {
		return fmt.Errorf("configure TLS: %w", err)
	}
	return nil
}

func newProvider(cfg config.Config) (provider.LLM, error) {
	llm, _, err := provider.New(provider.Config{
		Name:     provider.Name(cfg.Assistant.Provider),
		Model:    cfg.Assistant.Model,
		APIKey:   cfg.Assistant.APIKey,
		Endpoint: cfg.Assistant.Endpoint,
	})
	if err != nil {
		return nil, fmt.Errorf("configure provider: %w", err)
	}
	return llm, nil
}

// Server is everything a ZeitBoard server does, ready for connections. The
// standing zeitboardd and the server inside ZeitBoard are both one of these
// (ADR-0089); they differ in where they listen.
type Server struct {
	Store *store.Store

	http    *http.Server
	closers []func() // run last to first
}

// Open opens the records and builds the server. newHost says how a new device
// finds it.
func Open(cfg config.Config, newHost func(st *store.Store, certificate []byte) (api.Host, error)) (*Server, error) {
	server := &Server{}
	if err := server.open(cfg, newHost); err != nil {
		server.runClosers()
		return nil, err
	}
	return server, nil
}

func (s *Server) open(cfg config.Config, newHost func(*store.Store, []byte) (api.Host, error)) error {
	llm, err := newProvider(cfg)
	if err != nil {
		return err
	}
	tlsConfig, err := cfg.TLSConfig()
	if err != nil {
		return fmt.Errorf("configure TLS: %w", err)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, DatabaseName), cfg.DataKey)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	s.Store = st
	s.closers = append(s.closers, func() { _ = st.Close() })
	host, err := newHost(st, tlsConfig.Certificates[0].Certificate[0])
	if err != nil {
		return err
	}

	options := []api.Option{}
	if provider.OffersChatGPT(provider.Name(cfg.Assistant.Provider)) {
		// The configuration lets the owner sign in to ChatGPT from a device
		// (ADR-0066).
		account, err := chatgpt.Open(context.Background(), st, chatgpt.Options{DefaultModel: cfg.Assistant.Model})
		if err != nil {
			return err
		}
		llm = provider.NewChatGPT(account)
		options = append(options, api.WithChatGPT(account))
	}
	options = append(options, api.WithProvider(llm))
	var publicHandler http.Handler
	closeStreams := func() {}
	if cfg.Portal.Enabled {
		var option api.Option
		if publicHandler, option, closeStreams, err = s.openPortal(cfg, st); err != nil {
			return err
		}
		options = append(options, option)
	}
	s.http = &http.Server{
		Handler:           mountPortal(api.New(st, host, options...).Handler(), publicHandler),
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	// Open availability streams would otherwise hold a graceful shutdown for
	// their whole lifetime.
	s.http.RegisterOnShutdown(closeStreams)
	return nil
}

// openPortal builds the public pages, which are off unless the configuration
// turns them on.
func (s *Server) openPortal(cfg config.Config, st *store.Store) (http.Handler, api.Option, func(), error) {
	portalStore, err := portal.Open(filepath.Join(cfg.DataDir, "zeitboard-portal.db"), cfg.DataKey)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open portal store: %w", err)
	}
	s.closers = append(s.closers, func() { _ = portalStore.Close() })

	materializer := portalbridge.Materializer{
		Sleep:    readmodel.SleepReader{Store: st},
		Doses:    readmodel.MedicationReader{Store: st},
		Statuses: readmodel.StatusReader{Store: st},
		Profiles: portalStore,
		Sink:     portalStore,
	}
	requestBridge := &portalbridge.RequestBridge{Portal: portalStore, Private: st}
	// The configuration was checked when it was read; an entry that does
	// not parse here would trust nothing, which is the safe reading.
	trustedProxies, proxyErr := portal.ParseTrustedProxies(cfg.Portal.TrustedProxies)
	if proxyErr != nil {
		log.Printf("portal: trusted proxies ignored: %v", proxyErr)
		trustedProxies = nil
	}
	pump := func() {
		if err := requestBridge.Pump(context.Background()); err != nil {
			log.Printf("portal: request bridge pump failed: %v", err)
		}
	}
	portalHandler, err := portal.NewHandler(portal.HandlerConfig{
		Store:                portalStore,
		PublicOrigin:         cfg.Portal.PublicOrigin,
		TrustedProxies:       trustedProxies,
		NotifyRequestCreated: pump,
		// A visitor's message becomes a notification event on the same
		// pass that carries requests.
		NotifyMessageAdded: pump,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("configure portal: %w", err)
	}
	// The analysis loop (ADR-0033). It reconciles at startup — so a link
	// opened before the first sync of the day shows today's freshness — and
	// then recomputes both when evidence changes and when the freshness
	// verdict is due to change on its own, which is the case no amount of
	// request-driven materialization ever reached.
	recomputeWorker := &recompute.Worker{
		Orchestrator: recompute.Orchestrator{
			Analysis: analysis.Portal{Materializer: materializer},
			Journal:  store.RecomputeJournal{Store: st},
		},
	}
	// The closers run last to first, so both workers have stopped before the
	// databases they use are closed.
	analysisStop := make(chan struct{})
	analysisDone := recomputeWorker.Start(analysisStop)
	s.closers = append(s.closers, func() {
		close(analysisStop)
		recomputeWorker.Close()
		<-analysisDone
	})
	maintenanceStop := make(chan struct{})
	maintenanceDone := startPortalMaintenance(portalStore, requestBridge, maintenanceStop)
	s.closers = append(s.closers, func() {
		close(maintenanceStop)
		<-maintenanceDone
	})
	log.Printf("zeitboardd portal enabled at %s/p/", cfg.Portal.PublicOrigin)
	return portalHandler.Routes(), api.WithPortal(api.PortalConfig{
		Store:        portalStore,
		PublicOrigin: cfg.Portal.PublicOrigin,
		Materializer: materializer,
		Requests:     requestBridge,
		Recompute:    recomputeWorker,
	}), portalStore.CloseStreams, nil
}

// Serve answers connections on a listener until the listener or the server is
// closed. A server may serve on another one afterwards, or on two at once.
func (s *Server) Serve(listener net.Listener) error {
	err := s.http.Serve(tls.NewListener(listener, s.http.TLSConfig))
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

// Close stops answering, waits for what is being answered until the context
// ends, and closes the records.
func (s *Server) Close(ctx context.Context) error {
	err := s.http.Shutdown(ctx)
	if err != nil {
		_ = s.http.Close() // Shutdown leaves connections open when its time is up.
		err = fmt.Errorf("shutdown: %w", err)
	}
	s.runClosers()
	return err
}

func (s *Server) runClosers() {
	for i := len(s.closers) - 1; i >= 0; i-- {
		s.closers[i]()
	}
	s.closers = nil
}

func Serve(configPath string, stop <-chan struct{}) error {
	return serve(configPath, stop, nil)
}

// serve runs a standing server until stop is closed.
func serve(configPath string, stop <-chan struct{}, ready chan<- struct{}) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	var host *standing
	server, err := Open(cfg, func(st *store.Store, certificate []byte) (api.Host, error) {
		host, err = newStanding(context.Background(), cfg, st, certificate)
		return host, err
	})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.ListenAddress)
	if err != nil {
		server.runClosers()
		return fmt.Errorf("listen: %w", err)
	}
	log.Printf("zeitboardd listening on %s", cfg.ListenAddress)
	answering := host.answerSearches(listener.Addr())
	defer answering()
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	if ready != nil {
		close(ready)
	}
	select {
	case err = <-served:
	case <-stop: // Never, when there is no such channel.
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return errors.Join(err, server.Close(ctx))
}

const (
	portalMaintenanceInterval = time.Hour

	// portalBridgeInterval is the recovery path, not the happy path: a
	// request is pumped as soon as it is created and a decision as soon as it
	// is made. This timer exists so a request that arrived while the bridge
	// was failing still reaches the owner without anyone intervening.
	portalBridgeInterval = time.Minute
)

// startPortalMaintenance expires sessions and rate buckets, enforces the
// access-audit retention window, and drains the request outbox in both
// directions. Retention that nothing enforces is not retention, and an outbox
// nothing drains is a queue that silently stops. The returned channel closes
// once the worker has stopped.
func startPortalMaintenance(store *portal.Store, bridge *portalbridge.RequestBridge, stop <-chan struct{}) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		sweep := time.NewTicker(portalMaintenanceInterval)
		defer sweep.Stop()
		pump := time.NewTicker(portalBridgeInterval)
		defer pump.Stop()

		drain := func() {
			if bridge == nil {
				return
			}
			if err := bridge.Pump(context.Background()); err != nil {
				// A failure here leaves requests in their honest `queued`
				// state; the next tick retries.
				log.Printf("portal: request bridge pump failed: %v", err)
			}
		}
		purge := func() {
			if err := store.PurgeExpired(context.Background(), time.Now().UTC()); err != nil {
				log.Printf("portal: maintenance sweep failed: %v", err)
			}
			if bridge != nil && bridge.Private != nil {
				if err := bridge.Private.PurgeNotifications(context.Background(), time.Now().UTC()); err != nil {
					log.Printf("notifications: retention sweep failed: %v", err)
				}
			}
		}
		purge()
		drain()
		for {
			select {
			case <-sweep.C:
				purge()
			case <-pump.C:
				drain()
			case <-stop:
				return
			}
		}
	}()
	return done
}

// mountPortal routes /p/ to the public handler and everything else to the
// device API. When the portal is disabled publicHandler is nil and the private
// handler is returned unchanged, so no /p/ path exists at all.
func mountPortal(private http.Handler, publicHandler http.Handler) http.Handler {
	if publicHandler == nil {
		return private
	}
	mux := http.NewServeMux()
	mux.Handle("/", private)
	mux.Handle("/p/", publicHandler)
	return mux
}
