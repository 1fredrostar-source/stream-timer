package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"stream-timer/internal/config"
	"stream-timer/internal/donations"
	"stream-timer/internal/timer"
	"stream-timer/internal/widget"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true }, // allow all origins for LAN
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

type Server struct {
	cfg           config.ServerConfig
	timer         *timer.Timer
	donationMgr   *donations.Manager
	widgetRenderer *widget.Renderer

	mu          sync.RWMutex
	wsClients   map[*websocket.Conn]struct{}
	adminWS     map[*websocket.Conn]struct{}
	httpServer  *http.Server
}

//go:embed ../../web/*
var webFS embed.FS

func New(cfg config.ServerConfig, tm *timer.Timer, dm *donations.Manager, wr *widget.Renderer) *Server {
	return &Server{
		cfg:            cfg,
		timer:          tm,
		donationMgr:    dm,
		widgetRenderer: wr,
		wsClients:      make(map[*websocket.Conn]struct{}),
		adminWS:        make(map[*websocket.Conn]struct{}),
	}
}

func (s *Server) Start(addr string) error {
	mux := http.NewServeMux()

	// Static files (admin UI)
	mux.HandleFunc("/", s.handleStatic)

	// Widget endpoint (for OBS Browser Source)
	mux.HandleFunc("/widget", s.handleWidget)
	mux.HandleFunc("/widget/", s.handleWidget)

	// WebSocket for real-time timer updates (widget + admin)
	mux.HandleFunc("/ws", s.handleWS)

	// Admin API
	mux.HandleFunc("/api/timer/state", s.handleTimerState)
	mux.HandleFunc("/api/timer/start", s.handleTimerStart)
	mux.HandleFunc("/api/timer/pause", s.handleTimerPause)
	mux.HandleFunc("/api/timer/toggle", s.handleTimerToggle)
	mux.HandleFunc("/api/timer/reset", s.handleTimerReset)
	mux.HandleFunc("/api/timer/set", s.handleTimerSet)
	mux.HandleFunc("/api/timer/add", s.handleTimerAdd)
	mux.HandleFunc("/api/timer/mode", s.handleTimerMode)
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/donations/test", s.handleDonationTest)
	mux.HandleFunc("/api/donations/trigger", s.handleDonationTrigger)

	s.httpServer = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  time.Duration(s.cfg.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(s.cfg.WriteTimeout) * time.Second,
	}

	// Start WebSocket broadcast loop
	go s.broadcastLoop()

	return s.httpServer.ListenAndServe()
}

func (s *Server) Stop(ctx context.Context) error {
	// Close all WebSocket connections
	s.mu.Lock()
	for conn := range s.wsClients {
		conn.Close()
	}
	for conn := range s.adminWS {
		conn.Close()
	}
	s.mu.Unlock()

	return s.httpServer.Shutdown(ctx)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" || path == "/admin" || path == "/admin/" {
		path = "/web/index.html"
	} else if path == "/widget" || path == "/widget/" {
		path = "/web/widget.html"
	} else {
		path = "/web" + path
	}

	data, err := webFS.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Set content type
	switch {
	case path[len(path)-5:] == ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case path[len(path)-4:] == ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case path[len(path)-3:] == ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case path[len(path)-4:] == ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case path[len(path)-4:] == ".ico":
		w.Header().Set("Content-Type", "image/x-icon")
	}

	w.Write(data)
}

func (s *Server) handleWidget(w http.ResponseWriter, r *http.Request) {
	// Parse theme from query params
	theme := r.URL.Query().Get("theme")
	if theme == "" {
		theme = s.widgetRenderer.DefaultTheme()
	}

	// Allow override via query params
	custom := widget.ThemeOverride{
		BackgroundColor: r.URL.Query().Get("bg"),
		TextColor:       r.URL.Query().Get("color"),
		FontSize:        parseInt(r.URL.Query().Get("size")),
		Format:          r.URL.Query().Get("format"),
		ShowLabels:      r.URL.Query().Get("labels") == "1",
	}

	html := s.widgetRenderer.Render(theme, custom)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(html))
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WS upgrade error: %v", err)
		return
	}

	isAdmin := r.URL.Query().Get("admin") == "1"

	s.mu.Lock()
	if isAdmin {
		s.adminWS[conn] = struct{}{}
	} else {
		s.wsClients[conn] = struct{}{}
	}
	s.mu.Unlock()

	// Send initial state
	state := s.timer.GetState()
	s.sendJSON(conn, map[string]any{
		"type":  "state",
		"data":  state,
		"time":  time.Now().UnixMilli(),
	})

	// Keep connection alive, handle incoming messages (for admin)
	go s.readLoop(conn, isAdmin)
}

func (s *Server) readLoop(conn *websocket.Conn, isAdmin bool) {
	defer func() {
		s.mu.Lock()
		if isAdmin {
			delete(s.adminWS, conn)
		} else {
			delete(s.wsClients, conn)
		}
		s.mu.Unlock()
		conn.Close()
	}()

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}

		if !isAdmin {
			continue // widget clients don't send messages
		}

		var req struct {
			Action string          `json:"action"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := json.Unmarshal(msg, &req); err != nil {
			continue
		}

		s.handleAdminAction(conn, req.Action, req.Payload)
	}
}

func (s *Server) handleAdminAction(conn *websocket.Conn, action string, payload json.RawMessage) {
	switch action {
	case "timer_start":
		s.timer.Start()
	case "timer_pause":
		s.timer.Pause()
	case "timer_toggle":
		s.timer.Toggle()
	case "timer_reset":
		s.timer.Reset()
	case "timer_set":
		var p struct{ Seconds int `json:"seconds"` }
		json.Unmarshal(payload, &p)
		s.timer.SetSeconds(p.Seconds)
	case "timer_add":
		var p struct{ Seconds int `json:"seconds"` }
		json.Unmarshal(payload, &p)
		s.timer.AddSeconds(p.Seconds)
	case "timer_mode":
		var p struct{ Mode string `json:"mode"` }
		json.Unmarshal(payload, &p)
		s.timer.SetMode(p.Mode)
	case "config_update":
		var p struct {
			RateRUBPerMinute float64 `json:"rate_rub_per_minute"`
			DonliGGToken     string  `json:"donli_gg_token"`
			DonliGGEnabled   bool    `json:"donli_gg_enabled"`
			DAToken          string  `json:"da_token"`
			DAEnabled        bool    `json:"da_enabled"`
		}
		json.Unmarshal(payload, &p)
		s.updateConfig(p)
	case "widget_preview":
		var p struct {
			Theme string `json:"theme"`
			widget.ThemeOverride
		}
		json.Unmarshal(payload, &p)
		html := s.widgetRenderer.Render(p.Theme, p.ThemeOverride)
		s.sendJSON(conn, map[string]any{
			"type": "widget_html",
			"html": html,
		})
	}
}

func (s *Server) updateConfig(p struct {
	RateRUBPerMinute float64
	DonliGGToken     string
	DonliGGEnabled   bool
	DAToken          string
	DAEnabled        bool
}) {
	// This would require access to config struct - simplified for now
	// In real implementation, you'd update the config file and reload
	log.Printf("Config update requested: rate=%.2f, donli=%v, da=%v", p.RateRUBPerMinute, p.DonliGGEnabled, p.DAEnabled)
}

func (s *Server) broadcastLoop() {
	// Subscribe to timer updates
	timerCh := s.timer.Subscribe()
	defer s.timer.Unsubscribe(timerCh)

	for state := range timerCh {
		s.broadcastState(state)
	}
}

func (s *Server) broadcastState(state timer.TimerState) {
	msg := map[string]any{
		"type": "state",
		"data": state,
		"time": time.Now().UnixMilli(),
	}

	s.mu.RLock()
	clients := make([]*websocket.Conn, 0, len(s.wsClients)+len(s.adminWS))
	for conn := range s.wsClients {
		clients = append(clients, conn)
	}
	for conn := range s.adminWS {
		clients = append(clients, conn)
	}
	s.mu.RUnlock()

	for _, conn := range clients {
		s.sendJSON(conn, msg)
	}
}

func (s *Server) sendJSON(conn *websocket.Conn, v any) error {
	return conn.WriteJSON(v)
}

// HTTP API handlers
func (s *Server) handleTimerState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.timer.GetState())
}

func (s *Server) handleTimerStart(w http.ResponseWriter, r *http.Request) {
	s.timer.Start()
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerPause(w http.ResponseWriter, r *http.Request) {
	s.timer.Pause()
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerToggle(w http.ResponseWriter, r *http.Request) {
	s.timer.Toggle()
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerReset(w http.ResponseWriter, r *http.Request) {
	s.timer.Reset()
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerSet(w http.ResponseWriter, r *http.Request) {
	var req struct{ Seconds int `json:"seconds"` }
	json.NewDecoder(r.Body).Decode(&req)
	s.timer.SetSeconds(req.Seconds)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerAdd(w http.ResponseWriter, r *http.Request) {
	var req struct{ Seconds int `json:"seconds"` }
	json.NewDecoder(r.Body).Decode(&req)
	s.timer.AddSeconds(req.Seconds)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTimerMode(w http.ResponseWriter, r *http.Request) {
	var req struct{ Mode string `json:"mode"` }
	json.NewDecoder(r.Body).Decode(&req)
	s.timer.SetMode(req.Mode)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	// Return current config (without sensitive tokens in production)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"rate_rub_per_minute": 50.0, // would come from config
		"themes":              s.widgetRenderer.ListThemes(),
	})
}

func (s *Server) handleDonationTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount float64 `json:"amount"`
		Source string  `json:"source"` // "donli" or "da"
	}
	json.NewDecoder(r.Body).Decode(&req)

	if req.Amount > 0 {
		s.timer.AddTimeFromDonation(req.Amount, 50.0) // hardcoded for test
	}
	json.NewEncoder(w).Encode(map[string]any{"status": "ok", "added_seconds": int(req.Amount / 50.0 * 60)})
}

func (s *Server) handleDonationTrigger(w http.ResponseWriter, r *http.Request) {
	// Manual donation trigger for testing
	var req struct {
		Amount float64 `json:"amount"`
		Rubles float64 `json:"rub"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	rub := req.Rubles
	if rub == 0 {
		rub = req.Amount
	}
	s.timer.AddTimeFromDonation(rub, 50.0)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func parseInt(s string) int {
	var v int
	fmt.Sscanf(s, "%d", &v)
	return v
}
