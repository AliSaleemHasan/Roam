package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/auth"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/logging"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/transport"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/AliSaleemHasan/roam/internal/webui"
	"github.com/go-chi/chi/v5"
)

const dbFileName = "roam.db"

type upOptions struct {
	lan       bool
	bindLAN   bool
	addr      string
	noPair    bool
	owner     string
	configDir string
	worktree  bool
	devProxy  string
}

type staticWhoIs struct {
	login string
}

func (s staticWhoIs) WhoIs(context.Context, string) (transport.WhoIsIdentity, error) {
	login := strings.TrimSpace(s.login)
	if login == "" {
		return transport.WhoIsIdentity{}, transport.ErrEmptyOwner
	}
	return transport.WhoIsIdentity{LoginName: login}, nil
}

func runUp(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	opts, err, printed := parseUpArgs(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		if !printed {
			writeUpError(stderr, err)
		}
		return 2
	}
	if err := serveUp(ctx, opts, stdout, stderr); err != nil {
		if errors.Is(err, context.Canceled) {
			return 0
		}
		writeUpError(stderr, err)
		return 1
	}
	return 0
}

func parseUpArgs(args []string, stderr io.Writer) (upOptions, error, bool) {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts upOptions
	fs.BoolVar(&opts.lan, "lan", false, "dev-only loopback listener without Tailscale")
	fs.BoolVar(&opts.bindLAN, "bind-lan", false, "with --lan, listen on all interfaces so a phone on the LAN can connect")
	fs.StringVar(&opts.addr, "addr", "", "with --lan, listen address host:port")
	fs.BoolVar(&opts.noPair, "no-pair", false, "do not print a pairing code and reject /api/v1/pair")
	fs.StringVar(&opts.owner, "owner", "", "owner login override")
	fs.StringVar(&opts.configDir, "config-dir", "", "configuration directory")
	fs.BoolVar(&opts.worktree, "worktree", true, "create a git worktree per session")
	fs.StringVar(&opts.devProxy, "dev-web-proxy", "", "reverse-proxy non-API routes to this Vite origin")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: roam up [--lan] [--bind-lan] [--addr host:port] [--no-pair] [--owner login] [--config-dir dir] [--worktree=false] [--dev-web-proxy url]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return upOptions{}, err, true
	}
	if len(fs.Args()) > 0 {
		return upOptions{}, fmt.Errorf("unexpected argument %q", fs.Arg(0)), false
	}
	if opts.bindLAN && !opts.lan {
		return upOptions{}, errors.New("--bind-lan requires --lan"), false
	}
	if strings.TrimSpace(opts.addr) != "" && !opts.lan {
		return upOptions{}, errors.New("--addr requires --lan"), false
	}
	return opts, nil, false
}

func resolveConfigDir(explicit string) (string, error) {
	dir := strings.TrimSpace(explicit)
	if dir == "" {
		var err error
		dir, err = config.DefaultDir()
		if err != nil {
			return "", err
		}
	}
	if err := config.Bootstrap(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func databasePath(configDir string) string {
	return filepath.Join(configDir, dbFileName)
}

func writeEmptyRootHint(w io.Writer, roots []string) {
	if len(roots) != 0 {
		return
	}
	fmt.Fprintln(w, "Run `roam init` and choose the folder that should hold projects.")
}

func serveUp(ctx context.Context, opts upOptions, stdout, stderr io.Writer) error {
	cfgDir, err := resolveConfigDir(opts.configDir)
	if err != nil {
		return err
	}
	bundle, err := config.LoadDir(cfgDir)
	if err != nil {
		return err
	}
	bundle = syncStartupCatalog(ctx, cfgDir, bundle, nil, stderr)
	writeEmptyRootHint(stdout, bundle.Config.WorkspaceRoots)
	writeStartupCatalogSummary(stdout, bundle)

	st, err := store.Open(ctx, databasePath(cfgDir))
	if err != nil {
		return err
	}
	defer st.Close()

	runCtx, cancelRun := context.WithCancel(ctx)
	sigCtx, stopSig := signal.NotifyContext(runCtx, syscall.SIGINT, syscall.SIGTERM)

	var wg sync.WaitGroup
	var discDone <-chan struct{}
	var eng *session.SessionEngine
	var srv *http.Server
	var serveStopped <-chan struct{}
	var closeTransport func() error

	defer func() {
		cancelRun()
		stopSig()
		if srv != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = srv.Shutdown(shutCtx)
			cancel()
		}
		if serveStopped != nil {
			<-serveStopped
		}
		if discDone != nil {
			<-discDone
		}
		wg.Wait()
		if eng != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = eng.Close(shutCtx)
			cancel()
		}
		if closeTransport != nil {
			_ = closeTransport()
		}
	}()

	logger := logging.NewLogger(stderr, slog.LevelInfo, nil)
	ln, who, ownerLogin, scheme, closeTransport, lanIP, err := listenUp(sigCtx, opts, cfgDir, st, logger, stdout, stderr)
	if err != nil {
		return err
	}

	_ = st.PruneExpired(sigCtx, time.Now())
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-sigCtx.Done():
				return
			case now := <-ticker.C:
				_ = st.PruneExpired(context.Background(), now)
			}
		}
	}()

	pairing, err := auth.NewPairingService(auth.PairingConfig{
		Store:          st,
		InsecureCookie: opts.lan,
	})
	if err != nil {
		return err
	}

	useWorktree := opts.worktree
	eng = session.NewSessionEngine(session.EngineConfig{
		Store:              st,
		Worktrees:          vcs.NewWorktreeManager(filepath.Join(cfgDir, "worktrees")),
		Providers:          sessionProviders(bundle),
		DefaultUseWorktree: &useWorktree,
	})

	catalog := server.NewLiveCatalog(server.CatalogSnapshot{
		Agents:    bundle.Agents,
		Providers: bundle.Providers,
	})
	catalogCtrl := newCatalogController(cfgDir, catalog, eng)

	hostport := ln.Addr().String()
	allowedOrigin, allowedOrigins, err := listenOrigins(hostport, opts.bindLAN, lanIP)
	if err != nil {
		return err
	}
	var hub *server.WSHub
	publishEvent := func(ev store.Event) {
		if hub != nil {
			hub.Publish(ev)
		}
	}
	router, err := server.NewRouter(server.RouterConfig{
		Store:              st,
		WhoIs:              who,
		OwnerLogin:         ownerLogin,
		Pairing:            pairing,
		AllowedOriginHost:  allowedOrigin,
		AllowedOriginHosts: allowedOrigins,
		MountAPI: func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:           st,
				Engine:          eng,
				WorkspaceRoots:  bundle.Config.WorkspaceRoots,
				Git:             vcs.NewGitDriver(),
				Catalog:         catalog,
				Rescan:          catalogCtrl.Rescan,
				ConnectProvider: catalogCtrl.ConnectProvider,
				EventPublisher:  publishEvent,
			})
		},
	})
	if err != nil {
		return err
	}

	web := webui.NewHandler(webui.Config{FS: webui.Dist, DevProxy: opts.devProxy})
	hub = server.NewWSHub(server.WSHubConfig{
		Store:              st,
		Engine:             eng,
		WhoIs:              who,
		OwnerLogin:         ownerLogin,
		Pairing:            pairing,
		AllowedOriginHost:  allowedOrigin,
		AllowedOriginHosts: allowedOrigins,
	})
	eng.SetOnEventsPersisted(func(events []store.Event) {
		for _, ev := range events {
			publishEvent(ev)
		}
	})
	handler := rejectPairing(!opts.noPair, routePublic(router, web, hub))
	srv = &http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return sigCtx },
		ReadHeaderTimeout: 10 * time.Second,
	}

	stopped := make(chan struct{})
	serveStopped = stopped
	errCh := make(chan error, 1)
	go func() {
		defer close(stopped)
		serveErr := srv.Serve(ln)
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	if opts.bindLAN {
		if err := announceBindLAN(sigCtx, pairing, stdout, stderr, hostport, lanIP, opts.noPair); err != nil {
			return err
		}
	} else {
		base, err := absoluteBase(scheme, hostport)
		if err != nil {
			writeUpError(stderr, err)
		} else if err := announceUp(sigCtx, pairing, stdout, stderr, base, opts.noPair); err != nil {
			return err
		}
	}

	discDone = startDiscovery(sigCtx, stderr, cfgDir, bundle.Config.WorkspaceRoots)

	select {
	case <-sigCtx.Done():
		return nil
	case serveErr := <-errCh:
		if sigCtx.Err() != nil {
			return nil
		}
		return serveErr
	}
}

func listenUp(ctx context.Context, opts upOptions, cfgDir string, st *store.SQLiteStore, logger *slog.Logger, stdout, stderr io.Writer) (net.Listener, transport.WhoIsClient, string, string, func() error, string, error) {
	if opts.lan {
		owner, err := lanOwner(ctx, st, opts.owner)
		if err != nil {
			return nil, nil, "", "", nil, "", err
		}
		lan, err := transport.NewLANTransport(transport.LANConfig{
			Addr:    opts.addr,
			BindLAN: opts.bindLAN,
			Logger:  logger,
		})
		if err != nil {
			return nil, nil, "", "", nil, "", err
		}
		ln, err := lan.Listen(ctx)
		if err != nil {
			_ = lan.Close()
			return nil, nil, "", "", nil, "", err
		}
		return ln, staticWhoIs{login: owner}, owner, "http", lan.Close, lan.LANIPv4(), nil
	}

	var printMu sync.Mutex
	ts, err := transport.NewTSNetTransport(transport.TSNetConfig{
		StateDir: cfgDir,
		Logger:   logger,
		AuthURLHandler: func(url string) {
			printMu.Lock()
			defer printMu.Unlock()
			fmt.Fprintln(stdout, "Tailscale login required — open this URL:")
			fmt.Fprintln(stdout, url)
			if qrErr := renderPairingQR(stdout, url); qrErr != nil {
				writeUpPartError(stderr, "qr", qrErr)
			}
		},
	})
	if err != nil {
		return nil, nil, "", "", nil, "", err
	}

	var listenMu sync.Mutex
	listenFinished := false
	started := time.Now()
	stall := time.AfterFunc(15*time.Second, func() {
		listenMu.Lock()
		finished := listenFinished
		listenMu.Unlock()
		hint := transport.FormatAuthStallHint(time.Since(started), finished)
		if hint == "" {
			return
		}
		printMu.Lock()
		fmt.Fprintln(stderr, hint)
		printMu.Unlock()
	})
	defer stall.Stop()

	ln, err := ts.ListenTLS(ctx)
	listenMu.Lock()
	listenFinished = true
	listenMu.Unlock()
	if err != nil {
		_ = ts.Close()
		return nil, nil, "", "", nil, "", err
	}
	who, err := ts.WhoIsClient(ctx)
	if err != nil {
		_ = ts.Close()
		return nil, nil, "", "", nil, "", err
	}
	owner, err := lockOwner(ctx, st, who, opts.owner)
	if err != nil {
		_ = ts.Close()
		return nil, nil, "", "", nil, "", err
	}
	if renamed := tailnetListenAddr(ln.Addr().String(), ts.CertDomains()); renamed != ln.Addr().String() {
		network := "tcp"
		if ln.Addr() != nil && ln.Addr().Network() != "" {
			network = ln.Addr().Network()
		}
		ln = addrListener{Listener: ln, addr: stringAddr{network: network, address: renamed}}
	}
	return ln, who, owner, "https", ts.Close, "", nil
}

func lanOwner(ctx context.Context, st *store.SQLiteStore, override string) (string, error) {
	owner := strings.TrimSpace(override)
	if owner == "" {
		existing, err := st.GetOwner(ctx)
		if err != nil {
			return "", err
		}
		owner = strings.TrimSpace(existing)
	}
	if owner == "" {
		return "", errors.New("roam up --lan requires --owner")
	}
	return lockOwner(ctx, st, staticWhoIs{login: owner}, owner)
}

func lockOwner(ctx context.Context, st *store.SQLiteStore, who transport.WhoIsClient, override string) (string, error) {
	owner, err := transport.BootstrapOwner(ctx, st, who, transport.OwnerBootstrapOptions{
		OwnerOverride: override,
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(owner) == "" {
		return "", transport.ErrEmptyOwner
	}
	return owner, nil
}

func listenOrigins(hostport string, bindLAN bool, lanIP string) (string, []string, error) {
	if !bindLAN {
		return originHost(hostport), nil, nil
	}
	_, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return "", nil, fmt.Errorf("listen address %q: %w", hostport, err)
	}
	lanIP = strings.TrimSpace(lanIP)
	if lanIP == "" {
		return "", nil, errors.New("roam up --bind-lan found no private LAN IPv4 address")
	}
	return "", []string{
		net.JoinHostPort("127.0.0.1", port),
		net.JoinHostPort("localhost", port),
		net.JoinHostPort(lanIP, port),
	}, nil
}

func pairTokenURL(base, token string) string {
	return base + "/pair/" + token
}

func announceBindLAN(ctx context.Context, pairing *auth.PairingService, stdout, stderr io.Writer, hostport, lanIP string, noPair bool) error {
	_, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", hostport, err)
	}
	lanIP = strings.TrimSpace(lanIP)
	if lanIP == "" {
		return errors.New("roam up --bind-lan found no private LAN IPv4 address")
	}
	laptopURL := "http://" + net.JoinHostPort("127.0.0.1", port)
	phoneURL := "http://" + net.JoinHostPort(lanIP, port)
	qrPayload := phoneURL
	var out strings.Builder
	fmt.Fprintf(&out, "Laptop: %s\n", laptopURL)
	fmt.Fprintf(&out, "Phone: %s\n", phoneURL)
	if !noPair {
		token, _, err := pairing.GenerateToken(ctx)
		if err != nil {
			return err
		}
		qrPayload = pairTokenURL(phoneURL, token)
		out.WriteString(qrPayload)
		out.WriteByte('\n')
	}
	var qrBuf strings.Builder
	qrErr := renderPairingQR(&qrBuf, qrPayload)
	if qrErr == nil {
		out.WriteString(qrBuf.String())
	}
	_, _ = io.WriteString(stdout, out.String())
	if qrErr != nil {
		writeUpPartError(stderr, "qr", qrErr)
	}
	return nil
}

func announceUp(ctx context.Context, pairing *auth.PairingService, stdout, stderr io.Writer, base string, noPair bool) error {
	if noPair {
		fmt.Fprintln(stdout, base)
		return nil
	}
	token, _, err := pairing.GenerateToken(ctx)
	if err != nil {
		return err
	}
	pairURL := pairTokenURL(base, token)
	var qrBuf strings.Builder
	qrErr := renderPairingQR(&qrBuf, pairURL)
	var out strings.Builder
	if hint := tailnetReachHint(base); hint != "" {
		out.WriteString(hint)
		out.WriteByte('\n')
	}
	out.WriteString(pairURL)
	out.WriteByte('\n')
	if qrErr == nil {
		out.WriteString(qrBuf.String())
	}
	_, _ = io.WriteString(stdout, out.String())
	if qrErr != nil {
		writeUpPartError(stderr, "qr", qrErr)
	}
	return nil
}

func tailnetReachHint(base string) string {
	if !strings.Contains(base, ".ts.net") {
		return ""
	}
	return "On the phone, install Tailscale, sign in as the same user, and turn the VPN on. The name does not resolve until that VPN is connected. Then scan the QR. If the phone is only on the same Wi-Fi, stop and run: roam up --lan --bind-lan"
}

func absoluteBase(scheme, hostport string) (string, error) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return "", fmt.Errorf("listen address %q: %w", hostport, err)
	}
	if unspecifiedHost(host) {
		return "", fmt.Errorf("listen address %q has no reachable host", hostport)
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		return scheme + "://" + host, nil
	}
	return scheme + "://" + host + ":" + port, nil
}

func tailnetListenAddr(hostport string, domains []string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil || !unspecifiedHost(host) {
		return hostport
	}
	name := ""
	for _, domain := range domains {
		domain = strings.TrimSuffix(strings.TrimSpace(domain), ".")
		if domain == "" || strings.Contains(domain, " ") || strings.HasPrefix(domain, "*.") {
			continue
		}
		name = domain
		break
	}
	if name == "" {
		return hostport
	}
	if port == "" {
		port = "443"
	}
	return net.JoinHostPort(name, port)
}

type stringAddr struct {
	network string
	address string
}

func (s stringAddr) Network() string { return s.network }
func (s stringAddr) String() string  { return s.address }

type addrListener struct {
	net.Listener
	addr net.Addr
}

func (a addrListener) Addr() net.Addr { return a.addr }

func originHost(hostport string) string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil || unspecifiedHost(host) {
		return ""
	}
	if port == "443" || port == "80" {
		return host
	}
	return hostport
}

func unspecifiedHost(host string) bool {
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		return true
	default:
		return false
	}
}

func rejectPairing(enabled bool, next http.Handler) http.Handler {
	if enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPairPath(r.URL.Path) {
			http.Error(w, "pairing disabled", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isPairPath(path string) bool {
	return path == "/api/v1/pair" || strings.HasPrefix(path, "/api/v1/pair/")
}

func routePublic(api http.Handler, web http.Handler, hub http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/ws" && hub != nil:
			hub.ServeHTTP(w, r)
		case path == "/healthz" || strings.HasPrefix(path, "/api/"):
			api.ServeHTTP(w, r)
		case web != nil:
			web.ServeHTTP(w, r)
		default:
			api.ServeHTTP(w, r)
		}
	})
}

func sessionProviders(bundle config.Bundle) map[string]agent.AgentProvider {
	out := agentProviders(bundle.Agents)
	vault := config.NewSecretVault(nil)
	for _, spec := range bundle.Providers {
		id := strings.TrimSpace(spec.ID)
		if id == "" {
			continue
		}
		if _, exists := out[id]; exists {
			continue
		}
		apiKey, _ := vault.ResolveProviderKey(spec)
		model := ""
		if len(spec.Models) > 0 {
			model = spec.Models[0]
		}
		out[id] = agent.NewOpenAIAdapter(agent.OpenAIAdapterConfig{
			BaseURL:       spec.BaseURL,
			APIKey:        apiKey,
			DefaultModel:  model,
			SupportsAudio: spec.SupportsAudio,
		})
	}
	return out
}

func agentProviders(agents []config.AgentSpec) map[string]agent.AgentProvider {
	out := make(map[string]agent.AgentProvider, len(agents))
	for _, spec := range agents {
		switch spec.Protocol {
		case config.ProtocolACP:
			out[spec.ID] = agent.NewACPAdapter(agent.ACPConfig{Agent: spec})
		case config.ProtocolPTY:
			out[spec.ID] = agent.NewPTYAdapter(agent.PTYConfig{Agent: spec, StripANSI: false})
		}
	}
	return out
}

func startDiscovery(ctx context.Context, stderr io.Writer, cfgDir string, roots []string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		cache, err := discovery.NewDiscoveryCache(ctx, discovery.CacheOptions{
			WorkspaceRoots: roots,
			ConfigDirs:     []string{cfgDir},
		})
		if err != nil || cache == nil {
			if err != nil && ctx.Err() == nil {
				writeUpPartError(stderr, "discovery", err)
			}
			return
		}
		<-ctx.Done()
		_ = cache.Close()
	}()
	return done
}

func openConfigStore(ctx context.Context, configDir string) (*store.SQLiteStore, string, error) {
	dir, err := resolveConfigDir(configDir)
	if err != nil {
		return nil, "", err
	}
	st, err := store.Open(ctx, databasePath(dir))
	if err != nil {
		return nil, dir, err
	}
	return st, dir, nil
}
