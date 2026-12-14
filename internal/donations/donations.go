package donations

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"stream-timer/internal/config"
	"stream-timer/internal/timer"
)

type Manager struct {
	cfg      config.DonationsConfig
	timer    *timer.Timer
	client   *http.Client
	mu       sync.Mutex
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewManager(cfg config.DonationsConfig, tm *timer.Timer) *Manager {
	return &Manager{
		cfg:    cfg,
		timer:  tm,
		client: &http.Client{Timeout: 15 * time.Second},
		stopCh: make(chan struct{}),
	}
}

func (m *Manager) Start(ctx context.Context) {
	if m.cfg.DonliGG.Enabled {
		m.wg.Add(1)
		go m.pollDonliGG(ctx)
	}
	if m.cfg.DonationAlerts.Enabled {
		m.wg.Add(1)
		go m.pollDonationAlerts(ctx)
	}
	log.Printf("Donation polling started (interval: %ds)", m.cfg.PollIntervalSeconds)
}

func (m *Manager) Stop() {
	close(m.stopCh)
	m.wg.Wait()
	log.Println("Donation polling stopped")
}

func (m *Manager) pollDonliGG(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(time.Duration(m.cfg.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()

	// Initial poll
	m.fetchDonliGG()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.fetchDonliGG()
		}
	}
}

func (m *Manager) fetchDonliGG() {
	m.mu.Lock()
	token := m.cfg.DonliGG.APIToken
	since := m.cfg.DonliGG.PollSince
	m.mu.Unlock()

	if token == "" {
		return
	}

	// donli.gg API: GET https://api.donli.gg/v1/donations?since=<timestamp>&limit=100
	// Returns: { "data": [{"id": "...", "amount": 100, "currency": "RUB", "created_at": "2024-01-01T12:00:00Z", ...}], "meta": {...} }
	url := "https://api.donli.gg/v1/donations"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("donli.gg request error: %v", err)
		return
	}
	q := req.URL.Query()
	q.Add("since", time.Unix(since, 0).Format(time.RFC3339))
	q.Add("limit", "100")
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		log.Printf("donli.gg fetch error: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("donli.gg API error: %s", resp.Status)
		return
	}

	var result struct {
		Data []struct {
			ID        string  `json:"id"`
			Amount    float64 `json:"amount"`
			Currency  string  `json:"currency"`
			CreatedAt string  `json:"created_at"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("donli.gg decode error: %v", err)
		return
	}

	var maxSince int64 = since
	for _, d := range result.Data {
		if d.Currency != "RUB" {
			continue // only RUB for now
		}
		t, err := time.Parse(time.RFC3339, d.CreatedAt)
		if err != nil {
			continue
		}
		ts := t.Unix()
		if ts > maxSince {
			maxSince = ts
		}
		m.timer.AddTimeFromDonation(d.Amount, m.cfg.RateRUBPerMinute)
		log.Printf("donli.gg: +%.0f RUB -> +%ds", d.Amount, int(d.Amount/m.cfg.RateRUBPerMinute*60))
	}

	if maxSince > since {
		m.mu.Lock()
		m.cfg.DonliGG.PollSince = maxSince
		m.mu.Unlock()
	}
}

func (m *Manager) pollDonationAlerts(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(time.Duration(m.cfg.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()

	m.fetchDonationAlerts()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.fetchDonationAlerts()
		}
	}
}

func (m *Manager) fetchDonationAlerts() {
	m.mu.Lock()
	token := m.cfg.DonationAlerts.APIToken
	since := m.cfg.DonationAlerts.PollSince
	m.mu.Unlock()

	if token == "" {
		return
	}

	// DonationAlerts API: GET https://www.donationalerts.com/api/v1/alerts/donations?page=1&limit=100
	// Returns: { "data": [{"id": "...", "amount": "100.00", "currency": "RUB", "created_at": "2024-01-01 12:00:00", ...}] }
	url := "https://www.donationalerts.com/api/v1/alerts/donations"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("DA request error: %v", err)
		return
	}
	q := req.URL.Query()
	q.Add("page", "1")
	q.Add("limit", "100")
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		log.Printf("DA fetch error: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("DA API error: %s", resp.Status)
		return
	}

	var result struct {
		Data []struct {
			ID        string `json:"id"`
			Amount    string `json:"amount"`
			Currency  string `json:"currency"`
			CreatedAt string `json:"created_at"` // "2024-01-01 12:00:00"
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("DA decode error: %v", err)
		return
	}

	var maxSince int64 = since
	for _, d := range result.Data {
		if d.Currency != "RUB" {
			continue
		}
		var amount float64
		_, _ = fmt.Sscanf(d.Amount, "%f", &amount)
		if amount <= 0 {
			continue
		}
		t, err := time.Parse("2006-01-02 15:04:05", d.CreatedAt)
		if err != nil {
			continue
		}
		ts := t.Unix()
		if ts > maxSince {
			maxSince = ts
		}
		m.timer.AddTimeFromDonation(amount, m.cfg.RateRUBPerMinute)
		log.Printf("DA: +%.2f RUB -> +%ds", amount, int(amount/m.cfg.RateRUBPerMinute*60))
	}

	if maxSince > since {
		m.mu.Lock()
		m.cfg.DonationAlerts.PollSince = maxSince
		m.mu.Unlock()
	}
}