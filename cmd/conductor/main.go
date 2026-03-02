package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/mikemackintosh/conductor/internal/config"
	"github.com/mikemackintosh/conductor/internal/events"
	"github.com/mikemackintosh/conductor/internal/logging"
	"github.com/mikemackintosh/conductor/internal/server"
	"github.com/mikemackintosh/conductor/internal/wrapper"
	"github.com/mikemackintosh/conductor/web"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: conductor run <tool> [args...]")
			os.Exit(1)
		}
		runTool(os.Args[2], os.Args[3:])

	case "dashboard":
		runDashboard()

	case "version":
		fmt.Println("conductor v0.1.0")

	case "help", "-h", "--help":
		printUsage()

	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Conductor - AI Agent Wrapper & Monitor

Usage:
  conductor run <tool> [args...]   Run a wrapped AI agent
  conductor dashboard              Start the dashboard server only
  conductor version                Show version information
  conductor help                   Show this help message

Tools:
  claude    Claude Code CLI
  gemini    Google Gemini CLI (coming soon)
  codex     OpenAI Codex CLI (coming soon)

Examples:
  conductor run claude
  conductor run claude "explain this code"
  conductor dashboard

Dashboard will be available at http://localhost:18080`)
}

func runTool(tool string, args []string) {
	// Set up file-only logging (no console output to avoid mixing with PTY)
	logFile, err := logging.SetupFileOnly(".")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to setup logging: %v\n", err)
	} else {
		defer logFile.Close()
		// Print log location before entering raw mode
		fmt.Fprintf(os.Stderr, "Conductor: logs -> %s\n", logFile.Name())
	}

	// Load configuration
	cfg, err := config.LoadDefault()
	if err != nil {
		log.Warn().Err(err).Msg("failed to load config, using defaults")
		cfg = config.DefaultConfig()
	}

	// Create event bus
	bus := events.NewBus(1000)
	defer bus.Close()

	// Create session manager
	manager := wrapper.NewManager(bus)

	// Start HTTP server in background
	srv := server.New(server.Config{
		Address:  cfg.Server.Address,
		Bus:      bus,
		Manager:  manager,
		StaticFS: web.DistFS(),
	})

	go func() {
		if err := srv.Start(); err != nil {
			log.Debug().Err(err).Msg("server stopped")
		}
	}()

	log.Info().Str("address", cfg.Server.Address).Msg("dashboard available")
	dashboardURL := fmt.Sprintf("http://%s", cfg.Server.Address)
	fmt.Fprintf(os.Stderr, "Conductor: dashboard -> %s\n", dashboardURL)

	// Enable EndpointSecurity monitoring (file + exec + process)
	if err := manager.EnableESMonitoring(); err != nil {
		log.Warn().Err(err).Msg("EndpointSecurity not available")
		fmt.Fprintf(os.Stderr, "Conductor: ES monitoring -> disabled (%v)\n", err)
	} else {
		fmt.Fprintf(os.Stderr, "Conductor: ES monitoring -> enabled (file/exec blocking)\n")
	}

	// Enable network content filter (TCP/UDP flows)
	if err := manager.EnableNetworkFilter(); err != nil {
		log.Warn().Err(err).Msg("network filter not available")
		fmt.Fprintf(os.Stderr, "Conductor: network filter -> disabled (%v)\n", err)
	} else {
		fmt.Fprintf(os.Stderr, "Conductor: network filter -> enabled (flow blocking)\n")
	}

	// Open browser automatically
	go openBrowser(dashboardURL)

	// Create session for the tool
	toolCfg := cfg.GetToolConfig(tool)
	toolPath := tool
	if toolCfg != nil && toolCfg.Path != "" {
		toolPath = toolCfg.Path
	}

	// Get terminal size before creating session
	rows, cols := 24, 80
	if term.IsTerminal(int(os.Stdin.Fd())) {
		if c, r, err := term.GetSize(int(os.Stdin.Fd())); err == nil {
			rows, cols = r, c
		}
	}

	session, err := manager.CreateWithSize(wrapper.Config{
		Tool:        toolPath,
		Args:        args,
		EnableProxy: true, // Enable PTY proxy for differential rendering
	}, rows, cols)
	if err != nil {
		log.Fatal().Err(err).Str("tool", tool).Msg("failed to create session")
	}

	// Set terminal to raw mode for interactive use
	var oldState *term.State
	if term.IsTerminal(int(os.Stdin.Fd())) {
		oldState, err = term.MakeRaw(int(os.Stdin.Fd()))
		if err != nil {
			log.Warn().Err(err).Msg("failed to set raw mode")
		} else {
			defer term.Restore(int(os.Stdin.Fd()), oldState)
		}

		// Handle terminal resize
		go handleResize(session)
	}

	// Run proxy if enabled, otherwise use traditional stdin forwarding
	if session.HasProxy() {
		// Proxy handles stdin/stdout directly
		go func() {
			if err := session.RunProxy(os.Stdin, os.Stdout); err != nil {
				log.Debug().Err(err).Msg("proxy exited")
			}
		}()
	} else {
		// Forward stdin to the session using WriteInput for proper event buffering
		go func() {
			buf := make([]byte, 1024)
			for {
				n, err := os.Stdin.Read(buf)
				if err != nil {
					return
				}
				if n > 0 {
					session.WriteInput(buf[:n])
				}
			}
		}()
	}

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Wait for process or signal
	done := make(chan error, 1)
	go func() {
		done <- session.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			log.Debug().Err(err).Msg("session ended")
		}
	case sig := <-sigChan:
		log.Info().Str("signal", sig.String()).Msg("received signal")
		session.Stop()
	}

	// Restore terminal before cleanup logging
	if oldState != nil {
		term.Restore(int(os.Stdin.Fd()), oldState)
	}

	// Cleanup
	ctx, cancel := context.WithTimeout(context.Background(), 5)
	defer cancel()
	srv.Stop(ctx)

	os.Exit(session.ExitCode)
}

func runDashboard() {
	// Set up logging with console output (no PTY to interfere)
	logFile, err := logging.Setup(logging.Config{
		Dir:     ".",
		Console: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to setup logging: %v\n", err)
	} else {
		defer logFile.Close()
	}

	// Load configuration
	cfg, cfgErr := config.LoadDefault()
	if cfgErr != nil {
		log.Warn().Err(cfgErr).Msg("failed to load config, using defaults")
		cfg = config.DefaultConfig()
	}

	// Create event bus
	bus := events.NewBus(1000)
	defer bus.Close()

	// Create session manager
	manager := wrapper.NewManager(bus)

	// Start HTTP server
	srv := server.New(server.Config{
		Address:  cfg.Server.Address,
		Bus:      bus,
		Manager:  manager,
		StaticFS: web.DistFS(),
	})

	dashboardURL := fmt.Sprintf("http://%s", cfg.Server.Address)
	log.Info().Str("address", cfg.Server.Address).Msg("starting dashboard")
	fmt.Printf("Dashboard: %s\n", dashboardURL)

	// Open browser automatically
	go openBrowser(dashboardURL)

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Info().Msg("shutting down...")
		ctx, cancel := context.WithTimeout(context.Background(), 5)
		defer cancel()
		srv.Stop(ctx)
		os.Exit(0)
	}()

	if err := srv.Start(); err != nil {
		log.Fatal().Err(err).Msg("server error")
	}
}

func handleResize(session *wrapper.Session) {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGWINCH)

	// Initial resize
	if cols, rows, err := term.GetSize(int(os.Stdin.Fd())); err == nil {
		session.Resize(uint16(rows), uint16(cols))
	}

	for range sigChan {
		if cols, rows, err := term.GetSize(int(os.Stdin.Fd())); err == nil {
			session.Resize(uint16(rows), uint16(cols))
		}
	}
}

// openBrowser opens the specified URL in the default browser
func openBrowser(url string) {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		log.Debug().Str("os", runtime.GOOS).Msg("unsupported OS for browser open")
		return
	}

	if err := cmd.Start(); err != nil {
		log.Debug().Err(err).Msg("failed to open browser")
	}
}
