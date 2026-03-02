package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"github.com/mikemackintosh/conductor/internal/events"
	"github.com/mikemackintosh/conductor/internal/wrapper"
	"github.com/rs/zerolog/log"
)

// Server is the HTTP server for the dashboard
type Server struct {
	addr    string
	hub     *Hub
	manager *wrapper.Manager
	bus     *events.Bus
	server  *http.Server
	staticFS fs.FS
}

// Config holds server configuration
type Config struct {
	Address  string
	Bus      *events.Bus
	Manager  *wrapper.Manager
	StaticFS fs.FS
}

// New creates a new HTTP server
func New(cfg Config) *Server {
	s := &Server{
		addr:     cfg.Address,
		bus:      cfg.Bus,
		manager:  cfg.Manager,
		hub:      NewHub(cfg.Bus),
		staticFS: cfg.StaticFS,
	}

	return s
}

// Start starts the HTTP server
func (s *Server) Start() error {
	mux := http.NewServeMux()

	// API routes
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/health", s.handleHealth)

	// WebSocket endpoint
	mux.HandleFunc("/ws", s.hub.ServeWS)

	// Static files (dashboard)
	if s.staticFS != nil {
		mux.Handle("/", http.FileServer(http.FS(s.staticFS)))
	} else {
		// Fallback to a simple status page if no static files
		mux.HandleFunc("/", s.handleIndex)
	}

	s.server = &http.Server{
		Addr:         s.addr,
		Handler:      s.withLogging(s.withCORS(mux)),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start WebSocket hub
	go s.hub.Run()

	log.Info().Str("address", s.addr).Msg("starting HTTP server")
	return s.server.ListenAndServe()
}

// Stop gracefully shuts down the server
func (s *Server) Stop(ctx context.Context) error {
	s.hub.Stop()
	return s.server.Shutdown(ctx)
}

// handleIndex serves a simple status page
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(`<!DOCTYPE html>
<html>
<head>
    <title>Conductor Dashboard</title>
    <style>
        body { font-family: system-ui, sans-serif; max-width: 800px; margin: 50px auto; padding: 20px; }
        h1 { color: #333; }
        .status { padding: 10px; background: #e8f5e9; border-radius: 4px; }
        #events { margin-top: 20px; font-family: monospace; font-size: 12px; }
        .event { padding: 5px; border-bottom: 1px solid #eee; }
    </style>
</head>
<body>
    <h1>Conductor</h1>
    <div class="status">Server running. Dashboard UI coming soon.</div>
    <h3>Live Events</h3>
    <div id="events"></div>
    <script>
        const ws = new WebSocket('ws://' + window.location.host + '/ws');
        const eventsDiv = document.getElementById('events');
        ws.onmessage = (e) => {
            const event = JSON.parse(e.data);
            const div = document.createElement('div');
            div.className = 'event';
            div.textContent = JSON.stringify(event, null, 2);
            eventsDiv.insertBefore(div, eventsDiv.firstChild);
            if (eventsDiv.children.length > 100) {
                eventsDiv.removeChild(eventsDiv.lastChild);
            }
        };
        ws.onerror = (e) => console.error('WebSocket error:', e);
        ws.onclose = () => console.log('WebSocket closed');
    </script>
</body>
</html>`))
}

// handleSessions returns active sessions
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessions := s.manager.List()

	type sessionInfo struct {
		ID        string    `json:"id"`
		Tool      string    `json:"tool"`
		Args      []string  `json:"args"`
		StartTime time.Time `json:"start_time"`
	}

	result := make([]sessionInfo, 0, len(sessions))
	for _, sess := range sessions {
		result = append(result, sessionInfo{
			ID:        sess.ID,
			Tool:      sess.Tool,
			Args:      sess.Args,
			StartTime: sess.StartTime,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// handleHealth returns server health status
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":          "ok",
		"sessions":        s.manager.Count(),
		"websocket_clients": s.hub.ClientCount(),
		"timestamp":       time.Now().Format(time.RFC3339),
	})
}

// withCORS adds CORS headers
func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// withLogging adds request logging
func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Debug().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Dur("duration", time.Since(start)).
			Msg("request")
	})
}
