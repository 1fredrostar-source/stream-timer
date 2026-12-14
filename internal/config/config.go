package config

import (
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Timer     TimerConfig     `yaml:"timer"`
	Donations DonationsConfig `yaml:"donations"`
	Widget    WidgetConfig    `yaml:"widget"`
}

type ServerConfig struct {
	Port        int    `yaml:"port"`
	Host        string `yaml:"host"`         // bind address, empty = all interfaces
	StaticDir   string `yaml:"static_dir"`   // optional: serve custom static files
	ReadTimeout int    `yaml:"read_timeout"` // seconds
	WriteTimeout int   `yaml:"write_timeout"` // seconds
}

type TimerConfig struct {
	InitialSeconds int    `yaml:"initial_seconds"` // default countdown time
	StateFile      string `yaml:"state_file"`      // where to persist timer state
	MinSeconds     int    `yaml:"min_seconds"`     // minimum timer value (0 = no limit)
	MaxSeconds     int    `yaml:"max_seconds"`     // maximum timer value (0 = no limit)
}

type DonationsConfig struct {
	DonliGG   DonliGGConfig   `yaml:"donli_gg"`
	DonationAlerts DonationAlertsConfig `yaml:"donation_alerts"`
	RateRUBPerMinute float64 `yaml:"rate_rub_per_minute"` // e.g., 50 = 50 RUB per minute
	PollIntervalSeconds int  `yaml:"poll_interval_seconds"`
}

type DonliGGConfig struct {
	Enabled    bool   `yaml:"enabled"`
	APIToken   string `yaml:"api_token"`    // personal token from donli.gg
	PollSince  int64  `yaml:"poll_since"`   // internal: last processed donation timestamp
}

type DonationAlertsConfig struct {
	Enabled    bool   `yaml:"enabled"`
	APIToken   string `yaml:"api_token"`    // OAuth token or API key
	SocketToken string `yaml:"socket_token"` // for Centrifugo socket (optional)
	PollSince  int64  `yaml:"poll_since"`   // internal: last processed donation timestamp
}

type WidgetConfig struct {
	DefaultTheme string `yaml:"default_theme"` // "dark", "light", "custom"
	Themes       map[string]WidgetTheme `yaml:"themes"`
}

type WidgetTheme struct {
	BackgroundColor string `yaml:"background_color"`
	TextColor       string `yaml:"text_color"`
	FontFamily      string `yaml:"font_family"`
	FontSize        int    `yaml:"font_size"`        // base font size in px
	Width           int    `yaml:"width"`            // widget width
	Height          int    `yaml:"height"`           // widget height
	ShowLabels      bool   `yaml:"show_labels"`      // show "часы/минуты/секунды"
	Format          string `yaml:"format"`           // "HH:MM:SS" or "MM:SS" or "custom"
	CustomFormat    string `yaml:"custom_format"`    // Go time format if Format=="custom"
	StrokeWidth     int    `yaml:"stroke_width"`     // text stroke for readability
	StrokeColor     string `yaml:"stroke_color"`
}

func Load(configPath string) (*Config, error) {
	var cfg Config

	// Default config
	cfg = defaultConfig()

	// Determine config file path
	path := configPath
	if path == "" {
		path = findConfigFile()
	}

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, err
		}
		// Save poll_since back if updated (will be done by donation manager)
		_ = saveConfig(path, &cfg)
	}

	// Resolve state file path
	if cfg.Timer.StateFile == "" {
		cfg.Timer.StateFile = defaultStateFile()
	} else if !filepath.IsAbs(cfg.Timer.StateFile) {
		cfg.Timer.StateFile = filepath.Join(filepath.Dir(path), cfg.Timer.StateFile)
	}

	return &cfg, nil
}

func defaultConfig() Config {
	return Config{
		Server: ServerConfig{
			Port:         8080,
			Host:         "",
			ReadTimeout:  15,
			WriteTimeout: 15,
		},
		Timer: TimerConfig{
			InitialSeconds: 3600, // 1 hour
			StateFile:      "",
			MinSeconds:     0,
			MaxSeconds:     86400 * 7, // 1 week max
		},
		Donations: DonationsConfig{
			RateRUBPerMinute:    50.0,
			PollIntervalSeconds: 30,
			DonliGG: DonliGGConfig{
				Enabled: false,
			},
			DonationAlerts: DonationAlertsConfig{
				Enabled: false,
			},
		},
		Widget: WidgetConfig{
			DefaultTheme: "dark",
			Themes: map[string]WidgetTheme{
				"dark": {
					BackgroundColor: "rgba(0,0,0,0.7)",
					TextColor:       "#ffffff",
					FontFamily:      "'JetBrains Mono', 'Fira Code', monospace",
					FontSize:        72,
					Width:           480,
					Height:          140,
					ShowLabels:      true,
					Format:          "HH:MM:SS",
					StrokeWidth:     3,
					StrokeColor:     "#000000",
				},
				"light": {
					BackgroundColor: "rgba(255,255,255,0.9)",
					TextColor:       "#1a1a1a",
					FontFamily:      "'JetBrains Mono', 'Fira Code', monospace",
					FontSize:        72,
					Width:           480,
					Height:          140,
					ShowLabels:      true,
					Format:          "HH:MM:SS",
					StrokeWidth:     0,
					StrokeColor:     "",
				},
				"neon": {
					BackgroundColor: "rgba(10,10,20,0.85)",
					TextColor:       "#00ffcc",
					FontFamily:      "'Orbitron', 'JetBrains Mono', monospace",
					FontSize:        80,
					Width:           520,
					Height:          150,
					ShowLabels:      true,
					Format:          "HH:MM:SS",
					StrokeWidth:     2,
					StrokeColor:     "#003333",
				},
			},
		},
	}
}

func findConfigFile() string {
	// 1. Current directory
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	// 2. APPDATA (Windows) / XDG_CONFIG_HOME (Linux/Mac)
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("APPDATA")
	} else {
		base = os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".config")
		}
	}
	path := filepath.Join(base, "stream-timer", "config.yaml")
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func defaultStateFile() string {
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("APPDATA")
	} else {
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "stream-timer", "timer_state.json")
}

func saveConfig(path string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}