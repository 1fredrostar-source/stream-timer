// Stream Timer Admin Panel
(function() {
	'use strict';

	// State
	let ws = null;
	let reconnectDelay = 1000;
	const maxReconnectDelay = 30000;
	let currentState = null;
	let themes = [];

	// DOM Elements
	const els = {
		connStatus: document.getElementById('connStatus'),
		modeSelect: document.getElementById('modeSelect'),
		h: document.getElementById('h'),
		m: document.getElementById('m'),
		s: document.getElementById('s'),
		btnStart: document.getElementById('btnStart'),
		btnPause: document.getElementById('btnPause'),
		btnReset: document.getElementById('btnReset'),
		rateInput: document.getElementById('rateInput'),
		testAmount: document.getElementById('testAmount'),
		testSource: document.getElementById('testSource'),
		btnTestDonation: document.getElementById('btnTestDonation'),
		testResult: document.getElementById('testResult'),
		donliStatus: document.getElementById('donliStatus'),
		daStatus: document.getElementById('daStatus'),
		lastPoll: document.getElementById('lastPoll'),
		pollInterval: document.getElementById('pollInterval'),
		widgetPreview: document.getElementById('widgetPreview'),
		themeSelect: document.getElementById('themeSelect'),
		bgColor: document.getElementById('bgColor'),
		textColor: document.getElementById('textColor'),
		fontSize: document.getElementById('fontSize'),
		fontSizeVal: document.getElementById('fontSizeVal'),
		formatSelect: document.getElementById('formatSelect'),
		customFormatGroup: document.getElementById('customFormatGroup'),
		customFormat: document.getElementById('customFormat'),
		showLabels: document.getElementById('showLabels'),
		embedUrl: document.getElementById('embedUrl'),
		btnCopyUrl: document.getElementById('btnCopyUrl'),
		donliToken: document.getElementById('donliToken'),
		donliEnabled: document.getElementById('donliEnabled'),
		btnSaveDonli: document.getElementById('btnSaveDonli'),
		daToken: document.getElementById('daToken'),
		daSocketToken: document.getElementById('daSocketToken'),
		daEnabled: document.getElementById('daEnabled'),
		btnSaveDA: document.getElementById('btnSaveDA'),
		pollIntervalInput: document.getElementById('pollIntervalInput'),
		btnSaveGeneral: document.getElementById('btnSaveGeneral'),
		customSeconds: document.getElementById('customSeconds'),
		btnCustomAdd: document.getElementById('btnCustomAdd'),
		versionInfo: document.getElementById('versionInfo'),
	};

	// Initialize
	document.addEventListener('DOMContentLoaded', init);

	function init() {
		setupEventListeners();
		connectWS();
		loadConfig();
		updateEmbedUrl();
	}

	function setupEventListeners() {
		// Timer controls
		els.btnStart.addEventListener('click', () => sendAction('timer_start'));
		els.btnPause.addEventListener('click', () => sendAction('timer_pause'));
		els.btnReset.addEventListener('click', () => sendAction('timer_reset'));
		els.modeSelect.addEventListener('change', () => sendAction('timer_mode', { mode: els.modeSelect.value }));

		// Quick add buttons
		document.querySelectorAll('[data-add]').forEach(btn => {
			btn.addEventListener('click', () => sendAction('timer_add', { seconds: parseInt(btn.dataset.add) }));
		});

		els.btnCustomAdd.addEventListener('click', () => {
			const sec = parseInt(els.customSeconds.value);
			if (sec > 0) sendAction('timer_add', { seconds: sec });
		});

		// Keyboard shortcuts
		document.addEventListener('keydown', (e) => {
			if (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.tagName === 'SELECT') return;
			switch (e.code) {
				case 'Space': e.preventDefault(); sendAction('timer_toggle'); break;
				case 'KeyR': sendAction('timer_reset'); break;
				case 'ArrowUp': sendAction('timer_add', { seconds: 60 }); break;
				case 'ArrowDown': sendAction('timer_add', { seconds: -60 }); break;
			}
		});

		// Donation test
		els.btnTestDonation.addEventListener('click', testDonation);

		// Widget builder
		els.themeSelect.addEventListener('change', updateWidgetPreview);
		els.bgColor.addEventListener('input', updateWidgetPreview);
		els.textColor.addEventListener('input', updateWidgetPreview);
		els.fontSize.addEventListener('input', () => {
			els.fontSizeVal.textContent = els.fontSize.value;
			updateWidgetPreview();
		});
		els.formatSelect.addEventListener('change', () => {
			els.customFormatGroup.style.display = els.formatSelect.value === 'custom' ? 'block' : 'none';
			updateWidgetPreview();
		});
		els.customFormat.addEventListener('input', updateWidgetPreview);
		els.showLabels.addEventListener('change', updateWidgetPreview);

		els.btnCopyUrl.addEventListener('click', copyEmbedUrl);

		// Settings tabs
		document.querySelectorAll('.tab-btn').forEach(btn => {
			btn.addEventListener('click', () => switchTab(btn.dataset.tab));
		});

		// Save buttons
		els.btnSaveDonli.addEventListener('click', () => saveConfig('donli'));
		els.btnSaveDA.addEventListener('click', () => saveConfig('da'));
		els.btnSaveGeneral.addEventListener('click', () => saveConfig('general'));
	}

	// WebSocket connection
	function connectWS() {
		const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
		const url = `${proto}//${location.host}/ws?admin=1`;

		ws = new WebSocket(url);

		ws.onopen = () => {
			setConnectionStatus(true);
			reconnectDelay = 1000;
			console.log('Admin WS connected');
		};

		ws.onmessage = (event) => {
			try {
				const msg = JSON.parse(event.data);
				handleWSMessage(msg);
			} catch (e) {
				console.error('WS parse error', e);
			}
		};

		ws.onclose = () => {
			setConnectionStatus(false);
			console.log('Admin WS closed, reconnecting...');
			setTimeout(connectWS, reconnectDelay);
			reconnectDelay = Math.min(reconnectDelay * 2, maxReconnectDelay);
		};

		ws.onerror = (err) => {
			console.error('Admin WS error', err);
		};
	}

	function sendAction(action, payload = {}) {
		if (ws && ws.readyState === WebSocket.OPEN) {
			ws.send(JSON.stringify({ action, payload }));
		}
	}

	function handleWSMessage(msg) {
		switch (msg.type) {
			case 'state':
				currentState = msg.data;
				updateTimerDisplay(msg.data);
				break;
			case 'widget_html':
				// Widget preview updated via iframe reload
				break;
			case 'config':
				// Config response
				break;
		}
	}

	function setConnectionStatus(connected) {
		const dot = els.connStatus.querySelector('.dot');
		const text = els.connStatus.querySelector('span:last-child');
		if (connected) {
			dot.classList.add('connected');
			text.textContent = 'Подключено';
		} else {
			dot.classList.remove('connected');
			text.textContent = 'Отключено';
		}
	}

	function updateTimerDisplay(state) {
		let secs = state.seconds;
		if (secs < 0) secs = 0;

		const h = Math.floor(secs / 3600);
		const m = Math.floor((secs % 3600) / 60);
		const s = secs % 60;

		els.h.textContent = String(h).padStart(2, '0');
		els.m.textContent = String(m).padStart(2, '0');
		els.s.textContent = String(s).padStart(2, '0');

		// Running state visual
		document.getElementById('timerDisplay').classList.toggle('running', state.running);
		document.getElementById('timerDisplay').classList.toggle('paused', !state.running);

		// Mode select sync
		if (els.modeSelect.value !== state.mode) {
			els.modeSelect.value = state.mode;
		}
	}

	// Donation test
	async function testDonation() {
		const amount = parseFloat(els.testAmount.value);
		const source = els.testSource.value;
		if (!amount || amount <= 0) return;

		els.btnTestDonation.disabled = true;
		els.btnTestDonation.textContent = 'Отправка...';
		els.testResult.classList.add('hidden');

		try {
			const res = await fetch('/api/donations/test', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ amount, source })
			});
			const data = await res.json();
			showTestResult(`✅ Добавлено ${data.added_seconds} сек (${amount} RUB)`, true);
		} catch (e) {
			showTestResult(`❌ Ошибка: ${e.message}`, false);
		} finally {
			els.btnTestDonation.disabled = false;
			els.btnTestDonation.textContent = 'Отправить тест';
		}
	}

	function showTestResult(msg, success) {
		els.testResult.textContent = msg;
		els.testResult.className = 'test-result ' + (success ? 'success' : 'error');
		els.testResult.classList.remove('hidden');
	}

	// Widget preview
	function updateWidgetPreview() {
		const params = new URLSearchParams();
		const theme = els.themeSelect.value;
		params.set('theme', theme);

		const bg = els.bgColor.value;
		const color = els.textColor.value;
		const size = els.fontSize.value;
		const format = els.formatSelect.value === 'custom' ? els.customFormat.value : els.formatSelect.value;
		const labels = els.showLabels.checked;

		if (bg) params.set('bg', bg);
		if (color) params.set('color', color);
		if (size) params.set('size', size);
		if (format) params.set('format', format);
		if (labels) params.set('labels', '1');

		els.widgetPreview.src = `/widget?${params.toString()}`;
		updateEmbedUrl();
	}

	function updateEmbedUrl() {
		const base = location.origin;
		const params = new URLSearchParams();
		const theme = els.themeSelect.value;
		params.set('theme', theme);

		const bg = els.bgColor.value;
		const color = els.textColor.value;
		const size = els.fontSize.value;
		const format = els.formatSelect.value === 'custom' ? els.customFormat.value : els.formatSelect.value;
		const labels = els.showLabels.checked;

		if (bg && bg !== '#000000') params.set('bg', bg);
		if (color && color !== '#ffffff') params.set('color', color);
		if (size && size !== '72') params.set('size', size);
		if (format && format !== 'HH:MM:SS') params.set('format', format);
		if (!labels) params.set('labels', '0');

		els.embedUrl.value = `${base}/widget?${params.toString()}`;
	}

	async function copyEmbedUrl() {
		await navigator.clipboard.writeText(els.embedUrl.value);
		const btn = els.btnCopyUrl;
		const orig = btn.textContent;
		btn.textContent = 'Скопировано!';
		setTimeout(() => btn.textContent = orig, 1500);
	}

	// Settings
	function switchTab(tab) {
		document.querySelectorAll('.tab-btn').forEach(b => b.classList.toggle('active', b.dataset.tab === tab));
		document.querySelectorAll('.tab-content').forEach(c => c.classList.toggle('hidden', c.id !== `tab${tab.charAt(0).toUpperCase() + tab.slice(1)}`));
	}

	async function loadConfig() {
		try {
			const res = await fetch('/api/config');
			const data = await res.json();
			if (data.themes) {
				themes = data.themes;
				els.themeSelect.innerHTML = themes.map(t => `<option value="${t}">${t}</option>`).join('');
			}
			if (data.rate_rub_per_minute) {
				els.rateInput.value = data.rate_rub_per_minute;
			}
		} catch (e) {
			console.error('Load config error', e);
		}
	}

	async function saveConfig(section) {
		const payload = {};

		if (section === 'donli') {
			payload.donli_gg_token = els.donliToken.value;
			payload.donli_gg_enabled = els.donliEnabled.checked;
		} else if (section === 'da') {
			payload.da_token = els.daToken.value;
			payload.da_socket_token = els.daSocketToken.value;
			payload.da_enabled = els.daEnabled.checked;
		} else if (section === 'general') {
			payload.rate_rub_per_minute = parseFloat(els.rateInput.value);
			payload.poll_interval_seconds = parseInt(els.pollIntervalInput.value);
		}

		try {
			await fetch('/api/config', {
				method: 'POST',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify(payload)
			});
			showToast('Настройки сохранены');
		} catch (e) {
			showToast('Ошибка сохранения: ' + e.message, true);
		}
	}

	function showToast(msg, error = false) {
		const toast = document.createElement('div');
		toast.className = `toast ${error ? 'error' : ''}`;
		toast.textContent = msg;
		document.body.appendChild(toast);
		setTimeout(() => toast.classList.add('show'), 10);
		setTimeout(() => {
			toast.classList.remove('show');
			setTimeout(() => toast.remove(), 300);
		}, 3000);
	}
})();