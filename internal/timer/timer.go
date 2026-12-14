package timer

import (
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"
)

type TimerState struct {
	Seconds       int       `json:"seconds"`
	Running       bool      `json:"running"`
	Mode          string    `json:"mode"`           // "countdown" or "countup"
	TargetSeconds int       `json:"target_seconds"` // for countdown: original target
	UpdatedAt     time.Time `json:"updated_at"`
}

type Timer struct {
	mu           sync.RWMutex
	state        TimerState
	config       TimerConfig
	subscribers  map[chan TimerState]struct{}
	subMu        sync.Mutex
	ticker       *time.Ticker
	tickerStop   chan struct{}
	lastTick     time.Time
}

type TimerConfig struct {
	InitialSeconds int
	StateFile      string
	MinSeconds     int
	MaxSeconds     int
}

func New(cfg TimerConfig) *Timer {
	t := &Timer{
		config:      cfg,
		subscribers: make(map[chan TimerState]struct{}),
		tickerStop:  make(chan struct{}),
		state: TimerState{
			Seconds:       cfg.InitialSeconds,
			Running:       false,
			Mode:          "countdown",
			TargetSeconds: cfg.InitialSeconds,
			UpdatedAt:     time.Now(),
		},
	}
	return t
}

func (t *Timer) LoadState() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	data, err := os.ReadFile(t.config.StateFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // first run, use defaults
		}
		return err
	}

	var saved TimerState
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}

	// Validate loaded state
	if saved.Seconds < 0 {
		saved.Seconds = 0
	}
	if t.config.MaxSeconds > 0 && saved.Seconds > t.config.MaxSeconds {
		saved.Seconds = t.config.MaxSeconds
	}
	if t.config.MinSeconds > 0 && saved.Seconds < t.config.MinSeconds {
		saved.Seconds = t.config.MinSeconds
	}

	t.state = saved
	t.state.UpdatedAt = time.Now()
	log.Printf("Loaded timer state: %ds, running=%v, mode=%s", t.state.Seconds, t.state.Running, t.state.Mode)
	return nil
}

func (t *Timer) SaveState() error {
	t.mu.RLock()
	state := t.state
	t.mu.RUnlock()

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	// Atomic write: write to temp file then rename
	tmpFile := t.config.StateFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpFile, t.config.StateFile)
}

func (t *Timer) GetState() TimerState {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.state
}

func (t *Timer) Subscribe() chan TimerState {
	ch := make(chan TimerState, 1)
	t.subMu.Lock()
	t.subscribers[ch] = struct{}{}
	t.subMu.Unlock()

	// Send current state immediately
	t.mu.RLock()
	ch <- t.state
	t.mu.RUnlock()

	return ch
}

func (t *Timer) Unsubscribe(ch chan TimerState) {
	t.subMu.Lock()
	delete(t.subscribers, ch)
	t.subMu.Unlock()
	close(ch)
}

func (t *Timer) broadcast() {
	t.subMu.Lock()
	defer t.subMu.Unlock()
	for ch := range t.subscribers {
		select {
		case ch <- t.state:
		default:
			// subscriber slow, skip
		}
	}
}

func (t *Timer) Start() {
	t.mu.Lock()
	if t.state.Running {
		t.mu.Unlock()
		return
	}
	t.state.Running = true
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()

	t.startTicker()
	t.broadcast()
}

func (t *Timer) Pause() {
	t.mu.Lock()
	if !t.state.Running {
		t.mu.Unlock()
		return
	}
	t.state.Running = false
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()

	t.stopTicker()
	t.broadcast()
}

func (t *Timer) Toggle() {
	t.mu.RLock()
	running := t.state.Running
	t.mu.RUnlock()
	if running {
		t.Pause()
	} else {
		t.Start()
	}
}

func (t *Timer) Reset() {
	t.mu.Lock()
	t.state.Seconds = t.config.InitialSeconds
	t.state.TargetSeconds = t.config.InitialSeconds
	t.state.Mode = "countdown"
	t.state.Running = false
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()

	t.stopTicker()
	t.broadcast()
}

func (t *Timer) SetMode(mode string) {
	t.mu.Lock()
	if mode != "countdown" && mode != "countup" {
		t.mu.Unlock()
		return
	}
	t.state.Mode = mode
	if mode == "countdown" {
		t.state.TargetSeconds = t.state.Seconds
	} else {
		t.state.TargetSeconds = 0
	}
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()
	t.broadcast()
}

func (t *Timer) SetSeconds(seconds int) {
	t.mu.Lock()
	if t.config.MinSeconds > 0 && seconds < t.config.MinSeconds {
		seconds = t.config.MinSeconds
	}
	if t.config.MaxSeconds > 0 && seconds > t.config.MaxSeconds {
		seconds = t.config.MaxSeconds
	}
	t.state.Seconds = seconds
	if t.state.Mode == "countdown" {
		t.state.TargetSeconds = seconds
	}
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()
	t.broadcast()
}

func (t *Timer) AddSeconds(delta int) {
	t.mu.Lock()
	newSeconds := t.state.Seconds + delta
	if t.config.MinSeconds > 0 && newSeconds < t.config.MinSeconds {
		newSeconds = t.config.MinSeconds
	}
	if t.config.MaxSeconds > 0 && newSeconds > t.config.MaxSeconds {
		newSeconds = t.config.MaxSeconds
	}
	t.state.Seconds = newSeconds
	if t.state.Mode == "countdown" {
		t.state.TargetSeconds = newSeconds
	}
	t.state.UpdatedAt = time.Now()
	t.mu.Unlock()
	t.broadcast()
}

func (t *Timer) AddMinutes(minutes int) {
	t.AddSeconds(minutes * 60)
}

func (t *Timer) SetRate(rubPerMinute float64) {
	// Rate is stored in config, not timer state
	// This is a no-op here, config handles it
}

func (t *Timer) startTicker() {
	t.ticker = time.NewTicker(1 * time.Second)
	t.tickerStop = make(chan struct{})
	t.lastTick = time.Now()

	go func() {
		for {
			select {
			case <-t.ticker.C:
				t.tick()
			case <-t.tickerStop:
				return
			}
		}
	}()
}

func (t *Timer) stopTicker() {
	if t.ticker != nil {
		t.ticker.Stop()
		close(t.tickerStop)
		t.ticker = nil
	}
}

func (t *Timer) tick() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.state.Running {
		return
	}

	now := time.Now()
	elapsed := now.Sub(t.lastTick).Seconds()
	t.lastTick = now

	// Handle fractional seconds accumulation
	// For simplicity, we tick once per second
	if t.state.Mode == "countdown" {
		t.state.Seconds -= int(elapsed)
		if t.state.Seconds <= 0 {
			t.state.Seconds = 0
			t.state.Running = false // auto-pause at zero
			t.stopTicker()
		}
	} else { // countup
		t.state.Seconds += int(elapsed)
		if t.config.MaxSeconds > 0 && t.state.Seconds >= t.config.MaxSeconds {
			t.state.Seconds = t.config.MaxSeconds
			t.state.Running = false
			t.stopTicker()
		}
	}
	t.state.UpdatedAt = now
	t.broadcast()
}

// For donation integration: add time based on rubles
func (t *Timer) AddTimeFromDonation(rub float64, rateRUBPerMinute float64) {
	if rateRUBPerMinute <= 0 {
		return
	}
	minutes := rub / rateRUBPerMinute
	seconds := int(minutes * 60)
	if seconds > 0 {
		t.AddSeconds(seconds)
	}
}