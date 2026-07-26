package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/setbap/ToMcP/internal/mcp"
	"github.com/setbap/ToMcP/internal/store"
	"github.com/setbap/ToMcP/internal/tui"
)

func main() {
	var dbPath, addr string
	var mcpOnly, altScreen bool
	flag.StringVar(&dbPath, "db-path", defaultDBPath(), "SQLite database path")
	flag.StringVar(&addr, "mcp-addr", "127.0.0.1:8765", "MCP listen address")
	flag.BoolVar(&mcpOnly, "mcp-only", false, "run MCP server without the TUI")
	flag.BoolVar(&altScreen, "alt-screen", false, "use the terminal alternate screen buffer")
	flag.Parse()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	server := mcpserver.New(addr, db)
	listener, err := net.Listen("tcp", addr)
	mcpStatus := ""
	if err != nil {
		mcpStatus = "MCP unavailable: " + err.Error()
		log.Printf("%s", mcpStatus)
	} else {
		mcpStatus = "MCP online · http://" + addr + "/mcp"
		log.Printf("MCP listening at http://%s/mcp", addr)
		go func() {
			if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("MCP server stopped: %v", err)
			}
		}()
	}
	if mcpOnly {
		if listener == nil {
			log.Fatal(mcpStatus)
		}
		waitForSignal()
		shutdown(server)
		return
	}
	// Keep the default terminal mode deliberately conservative. Several embedded
	// terminals render an alternate-screen Bubble Tea app but don't forward keys
	// after its bracketed-paste mode is enabled. Users with a full terminal can
	// opt into the richer alternate screen with --alt-screen.
	options := []tea.ProgramOption{tea.WithInputTTY(), tea.WithoutBracketedPaste()}
	if altScreen {
		options = append(options, tea.WithAltScreen())
	}
	program := tea.NewProgram(tui.New(db, mcpStatus), options...)
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "ToMcP:", err)
	}
	if listener != nil {
		shutdown(server)
	}
}

func defaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "notes.db"
	}
	path := filepath.Join(home, ".tomcp", "notes.db")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		legacy := filepath.Join(home, ".boncp", "notes.db")
		if _, err := os.Stat(legacy); err == nil {
			return legacy
		}
	}
	return path
}
func waitForSignal() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(ch)
	<-ch
}
func shutdown(s *mcpserver.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		log.Printf("MCP shutdown: %v", err)
	}
}
