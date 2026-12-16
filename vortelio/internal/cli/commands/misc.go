package commands

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/vortelio/vortelio/internal/config"
	"github.com/vortelio/vortelio/internal/hub"
	vrt "github.com/vortelio/vortelio/internal/runtime"
	"github.com/vortelio/vortelio/internal/server"
)

// ─── LIST ─────────────────────────────────────────────────────────────────────

type ListCommand struct{}

func NewListCommand() *ListCommand  { return &ListCommand{} }
func (c *ListCommand) Name() string { return "list" }
func (c *ListCommand) Run(args []string) error {
	store := hub.NewModelStore()
	models, err := store.List()
	if err != nil {
		return fmt.Errorf("failed to list models: %w", err)
	}
	if len(models) == 0 {
		fmt.Println("No models downloaded yet.")
		fmt.Println("Try: vortelio pull llm/mistral:7b")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAME\tTYPE\tSIZE\tFORMAT\tDOWNLOADED")
	fmt.Fprintln(w, "────\t────\t────\t──────\t─────────")
	for _, m := range models {
		fmt.Fprintf(w, "%s/%s:%s\t%s\t%s\t%s\t%s\n",
			m.Type, m.Name, m.Tag, m.Type, m.SizeHuman(), m.Format,
			m.DownloadedAt.Format("2006-01-02"))
	}
	w.Flush()
	return nil
}

// ─── REMOVE ───────────────────────────────────────────────────────────────────

type RemoveCommand struct{}

func NewRemoveCommand() *RemoveCommand { return &RemoveCommand{} }
func (c *RemoveCommand) Name() string  { return "remove" }
func (c *RemoveCommand) Run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: vortelio remove <model> [model2 ...] [--all]")
	}
	store := hub.NewModelStore()
	if len(args) == 1 && args[0] == "--all" {
		models, err := store.List()
		if err != nil || len(models) == 0 {
			fmt.Println("No models installed.")
			return nil
		}
		fmt.Printf("⚠️   You are about to remove %d models:\n", len(models))
		for _, m := range models {
			fmt.Printf("    • %s/%s:%s (%s)\n", m.Type, m.Name, m.Tag, m.SizeHuman())
		}
		fmt.Print("\nConfermi? [y/N]: ")
		var answer string
		fmt.Scanln(&answer)
		if strings.ToLower(strings.TrimSpace(answer)) != "y" {
			fmt.Println("Cancelled.")
			return nil
		}
		removed := 0
		for _, m := range models {
			ref := &hub.ModelRef{Type: m.Type, Name: m.Name, Tag: m.Tag}
			if err := store.Remove(ref); err != nil {
				fmt.Fprintf(os.Stderr, "❌  %s/%s:%s: %v\n", m.Type, m.Name, m.Tag, err)
			} else {
				fmt.Printf("🗑️   Removed %s/%s:%s\n", m.Type, m.Name, m.Tag)
				removed++
			}
		}
		fmt.Printf("\n✅  %d models removed.\n", removed)
		return nil
	}
	failed := 0
	for _, arg := range args {
		ref, err := hub.ParseModelRef(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌  %s: %v\n", arg, err)
			failed++
			continue
		}
		if err := store.Remove(ref); err != nil {
			fmt.Fprintf(os.Stderr, "❌  %s: %v\n", arg, err)
			failed++
		} else {
			fmt.Printf("🗑️   Removed %s/%s:%s\n", ref.Type, ref.Name, ref.Tag)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d models not removed", failed)
	}
	return nil
}

// ─── INFO ─────────────────────────────────────────────────────────────────────

type InfoCommand struct{}

func NewInfoCommand() *InfoCommand  { return &InfoCommand{} }
func (c *InfoCommand) Name() string { return "info" }
func (c *InfoCommand) Run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: vortelio info <type/model[:tag]>")
	}
	ref, err := hub.ParseModelRef(args[0])
	if err != nil {
		return err
	}
	store := hub.NewModelStore()
	m, err := store.Resolve(ref)
	if err != nil {
		return fmt.Errorf("model not found: %w", err)
	}
	fmt.Printf("📦  Model Info\n")
	fmt.Printf("    Name:        %s/%s:%s\n", m.Type, m.Name, m.Tag)
	fmt.Printf("    Type:        %s\n", m.Type)
	fmt.Printf("    Format:      %s\n", m.Format)
	fmt.Printf("    Size:        %s\n", m.SizeHuman())
	fmt.Printf("    Path:        %s\n", m.LocalPath)
	fmt.Printf("    Source:      %s\n", m.Source)
	fmt.Printf("    Downloaded:  %s\n", m.DownloadedAt.Format("2006-01-02 15:04:05"))
	return nil
}

// ─── GUI ──────────────────────────────────────────────────────────────────────

type GUICommand struct{}

func NewGUICommand() *GUICommand   { return &GUICommand{} }
func (c *GUICommand) Name() string { return "gui" }
func (c *GUICommand) Run(args []string) error {
	port := "11500"
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--port" || args[i] == "-p" {
			port = args[i+1]
		}
	}
	url := "http://localhost:" + port
	_, err := EnsureServiceRunning(port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌  %v\n", err)
		fmt.Fprintf(os.Stderr, "    Prova: vortelio serve --port %s\n", port)
	}
	fmt.Printf("🌐  Apertura GUI: %s\n", url)
	openDesktopWindow(url)
	return nil
}

// ─── SERVE ────────────────────────────────────────────────────────────────────

type ServeCommand struct{}

func NewServeCommand() *ServeCommand { return &ServeCommand{} }
func (c *ServeCommand) Name() string { return "serve" }
func (c *ServeCommand) Run(args []string) error {
	cfg := config.Load()
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := cfg.Port
	flags.IntVar(&port, "port", port, "server port")
	flags.IntVar(&port, "p", port, "server port")
	host := flags.String("host", "", "address to bind")
	remote := flags.Bool("remote", false, "serve authenticated LAN chat only")
	apiKey := flags.String("api-key", "", "Bearer key (prefer VORTELIO_SERVER_KEY)")
	noGUI := flags.Bool("no-browser", false, "do not open the UI")
	var background bool
	flags.BoolVar(&background, "bg", false, "run in background")
	flags.BoolVar(&background, "background", false, "run in background")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || port < 1 || port > 65535 {
		return fmt.Errorf("usage: vortelio serve [--remote] [--port 1-65535]")
	}
	bind := cfg.BindAddr
	if *host != "" {
		bind = *host
	} else if *remote {
		bind = "0.0.0.0"
	}
	lan := *remote || (bind != "localhost" && !net.ParseIP(bind).IsLoopback())
	key := *apiKey
	if key == "" && lan {
		key = os.Getenv("VORTELIO_SERVER_KEY")
	}
	if key == "" {
		key = cfg.APIKey
	}
	if lan && (strings.TrimSpace(key) == "" || strings.ContainsAny(key, " \r\n\t")) {
		return fmt.Errorf("LAN access requires VORTELIO_SERVER_KEY or --api-key. Generate a key with vortelio remote keygen")
	}
	portStr := strconv.Itoa(port)
	addr := net.JoinHostPort(bind, portStr)
	localURL := "http://localhost:" + portStr
	if background {
		if lan && *apiKey != "" {
			return fmt.Errorf("use VORTELIO_SERVER_KEY for --bg so the key stays out of process arguments")
		}
		bgArgs := []string{"--port", portStr, "--host", bind}
		if lan {
			bgArgs = append(bgArgs, "--remote")
		} else if *apiKey != "" {
			bgArgs = append(bgArgs, "--api-key", key)
		}
		pid, err := LaunchServiceDetachedWithArgs(bgArgs)
		if err != nil {
			return fmt.Errorf("background start failed: %w", err)
		}
		fmt.Printf("Vortelio started in background (PID: %d) on %s\nStop with: vortelio stop --port %d\n", pid, addr, port)
		return nil
	}
	cfg.Port, cfg.BindAddr = port, bind
	noBrowser := *noGUI || lan
	var mux http.Handler
	if lan {
		mux = server.NewRemoteHandler(key)
	} else {
		cfg.APIKey = key
		mux = server.NewMux()
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if !lan && IsServiceRunning(portStr) {
			fmt.Printf("ℹ️   Server already running at %s\n", localURL)
			if !noBrowser {
				fmt.Println("    Apertura GUI...")
				openDesktopWindow(localURL)
			}
			return nil
		}
		return err
	}

	if lan {
		fmt.Println("Vortelio LAN chat | Bearer key required | HTTP: trusted networks only")
		if ip := net.ParseIP(bind); ip != nil && ip.IsUnspecified() {
			addrs, _ := net.InterfaceAddrs()
			for _, a := range addrs {
				if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
					fmt.Println("Connect:", "http://"+net.JoinHostPort(n.IP.String(), portStr))
				}
			}
		} else {
			fmt.Println("Connect: http://" + addr)
		}
	} else {
		fmt.Println("Vortelio Web UI:", localURL)
	}
	fmt.Printf("    Press Ctrl+C to stop.\n\n")
	// Install llama.cpp if missing / keep it current, in the background.
	server.AutoUpdateEngine(func(format string, args ...any) {
		fmt.Printf("⚙️   "+format+"\n", args...)
	})

	// Install new Vortelio versions by itself if auto_update is on.
	server.AutoUpdateVortelio(func(format string, args ...any) {
		fmt.Printf("⬆️   "+format+"\n", args...)
	})

	server.InitLogger("info")

	if !noBrowser {
		go func() {
			time.Sleep(600 * time.Millisecond)
			openDesktopWindow(localURL)
		}()
	}

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}

	// Graceful shutdown su SIGINT/SIGTERM o /api/shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		select {
		case <-quit:
		case <-server.ShutdownCh():
		}
		fmt.Println("\n⏹️   Arresto server...")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			srv.Close()
		}
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	<-drained
	vrt.GlobalModelManager.Shutdown()
	fmt.Println("✅  Server stopped.")
	return nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// ─── STOP ─────────────────────────────────────────────────────────────────────

type StopCommand struct{}

func NewStopCommand() *StopCommand  { return &StopCommand{} }
func (c *StopCommand) Name() string { return "stop" }
func (c *StopCommand) Run(args []string) error {
	flags := flag.NewFlagSet("stop", flag.ContinueOnError)
	port := config.Get().Port
	flags.IntVar(&port, "port", port, "server port")
	flags.IntVar(&port, "p", port, "server port")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || port < 1 || port > 65535 {
		return fmt.Errorf("invalid stop arguments")
	}
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/shutdown", port), nil)
	key := os.Getenv("VORTELIO_SERVER_KEY")
	if key == "" {
		key = config.Get().APIKey
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("shutdown refused (HTTP %d). Check port and VORTELIO_SERVER_KEY", resp.StatusCode)
		}
		fmt.Println("Vortelio stopped.")
		return nil
	}
	if flags.NFlag() > 0 {
		return fmt.Errorf("server unavailable on port %d: %w", port, err)
	}
	// Fallback: PID file
	pidPath := filepath.Join(config.HomeDir(), "vortelio.pid")
	data, err := os.ReadFile(pidPath)
	if err != nil {
		return fmt.Errorf("server not running (PID file not found)")
	}
	var pid int
	fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &pid)
	if pid == 0 {
		return fmt.Errorf("invalid PID in file %s", pidPath)
	}
	if err := killProcess(pid); err != nil {
		return fmt.Errorf("could not stop process (PID %d): %w", pid, err)
	}
	os.Remove(pidPath)
	fmt.Printf("Vortelio stopped (PID %d)\n", pid)
	return nil
}

func openDesktopWindow(url string) {
	if runtime.GOOS != "windows" {
		openBrowser(url)
		return
	}
	edgePaths := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
	}
	chromePaths := []string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	home, _ := os.UserHomeDir()
	// Bumped to a fresh profile so Edge/Chrome re-derives the window/taskbar icon
	// from the now-served favicon (the old profile had cached "no favicon").
	profileDir := filepath.Join(home, ".vortelio", "app-profile2")
	os.MkdirAll(profileDir, 0755)
	appArgs := func(exe string) *exec.Cmd {
		return exec.Command(exe,
			"--app="+url,
			"--user-data-dir="+profileDir,
			"--window-size=1280,820",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-extensions",
		)
	}
	for _, p := range append(edgePaths, chromePaths...) {
		if _, err := os.Stat(p); err == nil {
			if err := appArgs(p).Start(); err == nil {
				return
			}
		}
	}
	openBrowser(url)
}
