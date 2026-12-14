package widget

import (
	"fmt"
	"html/template"
	"strings"

	"stream-timer/internal/config"
)

type ThemeOverride struct {
	BackgroundColor string
	TextColor       string
	FontSize        int
	Format          string
	ShowLabels      bool
}

type Renderer struct {
	defaultTheme string
	themes       map[string]config.WidgetTheme
	tmpl         *template.Template
}

func NewRenderer(cfg config.WidgetConfig) *Renderer {
	r := &Renderer{
		defaultTheme: cfg.DefaultTheme,
		themes:       cfg.Themes,
	}

	// Parse widget template
	tmpl, err := template.New("widget").Parse(widgetHTML)
	if err != nil {
		panic("widget template: " + err.Error())
	}
	r.tmpl = tmpl

	return r
}

func (r *Renderer) DefaultTheme() string {
	return r.defaultTheme
}

func (r *Renderer) ListThemes() []string {
	names := make([]string, 0, len(r.themes))
	for k := range r.themes {
		names = append(names, k)
	}
	return names
}

func (r *Renderer) Render(themeName string, override ThemeOverride) string {
	theme, ok := r.themes[themeName]
	if !ok {
		theme = r.themes[r.defaultTheme]
	}

	// Apply overrides
	if override.BackgroundColor != "" {
		theme.BackgroundColor = override.BackgroundColor
	}
	if override.TextColor != "" {
		theme.TextColor = override.TextColor
	}
	if override.FontSize > 0 {
		theme.FontSize = override.FontSize
	}
	if override.Format != "" {
		theme.Format = override.Format
	}
	if override.ShowLabels {
		theme.ShowLabels = true
	}

	data := struct {
		Theme       config.WidgetTheme
		ThemeName   string
		WSUrl       string
		InitialTime string
	}{
		Theme:     theme,
		ThemeName: themeName,
		WSUrl:     "/ws", // relative, will connect to same host
		InitialTime: "00:00:00",
	}

	var buf strings.Builder
	if err := r.tmpl.Execute(&buf, data); err != nil {
		return "<html><body>Template error</body></html>"
	}
	return buf.String()
}

const widgetHTML = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Stream Timer</title>
<style>
	* { margin: 0; padding: 0; box-sizing: border-box; }
	html, body { width: 100%; height: 100%; overflow: hidden; background: transparent; }
	body {
		display: flex;
		align-items: center;
		justify-content: center;
		font-family: {{.Theme.FontFamily}};
		background: {{.Theme.BackgroundColor}};
		color: {{.Theme.TextColor}};
		width: {{.Theme.Width}}px;
		height: {{.Theme.Height}}px;
	}
	.timer-container {
		display: flex;
		align-items: baseline;
		gap: 4px;
		text-align: center;
	}
	.time-segment {
		display: flex;
		flex-direction: column;
		align-items: center;
	}
	.time-value {
		font-size: {{.Theme.FontSize}}px;
		font-weight: 700;
		line-height: 1;
		font-variant-numeric: tabular-nums;
		{{if .Theme.StrokeWidth}}text-stroke: {{.Theme.StrokeWidth}}px {{.Theme.StrokeColor}};{{end}}
		-webkit-text-stroke: {{.Theme.StrokeWidth}}px {{.Theme.StrokeColor}};
		white-space: nowrap;
	}
	.time-label {
		font-size: {{div .Theme.FontSize 3}}px;
		opacity: 0.7;
		text-transform: uppercase;
		letter-spacing: 1px;
		margin-top: 2px;
		{{if .Theme.StrokeWidth}}text-stroke: 1px {{.Theme.StrokeColor}};{{end}}
		-webkit-text-stroke: 1px {{.Theme.StrokeColor}};
		display: {{if .Theme.ShowLabels}}block{{else}}none{{end}};
	}
	.separator {
		font-size: {{.Theme.FontSize}}px;
		font-weight: 700;
		line-height: 1;
		opacity: 0.8;
		{{if .Theme.StrokeWidth}}text-stroke: {{.Theme.StrokeWidth}}px {{.Theme.StrokeColor}};{{end}}
		-webkit-text-stroke: {{.Theme.StrokeWidth}}px {{.Theme.StrokeColor}};
	}
	@media (prefers-reduced-motion: reduce) {
		.time-value { transition: none !important; }
	}
</style>
</head>
<body>
<div class="timer-container" id="timer">
	<div class="time-segment">
		<div class="time-value" id="hours">00</div>
		<div class="time-label">ЧАСОВ</div>
	</div>
	<div class="separator">:</div>
	<div class="time-segment">
		<div class="time-value" id="minutes">00</div>
		<div class="time-label">МИНУТ</div>
	</div>
	<div class="separator">:</div>
	<div class="time-segment">
		<div class="time-value" id="seconds">00</div>
		<div class="time-label">СЕКУНД</div>
	</div>
</div>

<script>
(function() {
	const wsUrl = "{{.WSUrl}}";
	let ws = null;
	let reconnectDelay = 1000;
	const maxReconnectDelay = 30000;

	const elHours = document.getElementById('hours');
	const elMinutes = document.getElementById('minutes');
	const elSeconds = document.getElementById('seconds');

	function connect() {
		ws = new WebSocket(wsUrl.replace(/^http/, 'ws'));
		ws.binaryType = 'arraybuffer';

		ws.onopen = () => {
			reconnectDelay = 1000;
			console.log('WS connected');
		};

		ws.onmessage = (event) => {
			try {
				const msg = JSON.parse(event.data);
				if (msg.type === 'state' && msg.data) {
					updateDisplay(msg.data);
				}
			} catch (e) {
				console.error('WS message parse error', e);
			}
		};

		ws.onclose = () => {
			console.log('WS closed, reconnecting in', reconnectDelay, 'ms');
			setTimeout(connect, reconnectDelay);
			reconnectDelay = Math.min(reconnectDelay * 2, maxReconnectDelay);
		};

		ws.onerror = (err) => {
			console.error('WS error', err);
		};
	}

	function updateDisplay(state) {
		let secs = state.seconds;
		if (secs < 0) secs = 0;

		const h = Math.floor(secs / 3600);
		const m = Math.floor((secs % 3600) / 60);
		const s = secs % 60;

		elHours.textContent = String(h).padStart(2, '0');
		elMinutes.textContent = String(m).padStart(2, '0');
		elSeconds.textContent = String(s).padStart(2, '0');

		// Visual feedback for running/paused
		document.body.style.opacity = state.running ? '1' : '0.6';
	}

	// Initial display
	updateDisplay({seconds: 0, running: false});

	connect();
})();
</script>
</body>
</html>`