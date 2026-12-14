# Stream Timer для IRL стримов

Таймер с интеграцией донатов (donli.gg, DonationAlerts), веб-админкой и виджетом для OBS.

## Возможности

- ⏱ **Таймер**: обратный/прямой отсчёт, горячие клавиши (Space — старт/пауза, R — сброс)
- 💰 **Донаты → Время**: настраиваемый курс (например, 50 RUB = 1 минута)
- 🔌 **Интеграции**: поллинг donli.gg и DonationAlerts по API токенам
- 🌐 **Веб-админка**: управление таймером, настройка интеграций, конструктор виджета
- 📺 **Виджет для OBS**: кастомизируемый (цвет, шрифт, формат), работает через WebSocket
- 📦 **Один .exe**: без зависимостей, работает в LAN без HTTPS

## Быстрый старт

### 1. Скачайте готовый .exe
Скачайте `stream-timer.exe` из [Releases](https://github.com/your-repo/releases) или соберите сами (см. ниже).

### 2. Запустите
```cmd
stream-timer.exe
```
По умолчанию слушает порт **8080** на всех интерфейсах.

### 3. Откройте админку
В браузере: `http://localhost:8080` (или `http://<IP-вашего-ПК>:8080` с другого устройства в сети)

### 4. Настройте интеграции
- Вкладка **Настройки → donli.gg**: вставьте Personal Access Token, включите галочку
- Вкладка **Настройки → DonationAlerts**: вставьте OAuth Token, включите галочку
- Вкладка **Донаты → Время**: задайте курс (например, 50 RUB = 1 мин)

### 5. Добавьте виджет в OBS
1. В админке вкладка **Виджет** → настройте внешний вид
2. Скопируйте ссылку «Код для OBS Browser Source»
3. В OBS: `+` → Browser Source → вставьте ссылку → OK

## Сборка из исходников

Требуется **Go 1.21+**.

```powershell
# Клонируйте репозиторий
git clone https://github.com/your-repo/stream-timer
cd stream-timer

# Соберите
.\build.ps1 -Version "1.0.0"
```

Результат: `stream-timer.exe` в текущей папке.

## Конфигурация

При первом запуске создаётся `config.yaml` рядом с .exe (или в `%APPDATA%\stream-timer\config.yaml`).

Основные настройки:
```yaml
server:
  port: 8080

timer:
  initial_seconds: 3600  # 1 час по умолчанию

donations:
  rate_rub_per_minute: 50.0
  poll_interval_seconds: 30

  donli_gg:
    enabled: true
    api_token: "ваш_токен"

  donation_alerts:
    enabled: true
    api_token: "ваш_oauth_токен"
```

## Горячие клавиши (в админке)

| Клавиша | Действие |
|---------|----------|
| `Space` | Старт / Пауза |
| `R` | Сброс |
| `↑` | +1 минута |
| `↓` | -1 минута |

## API Endpoints

| Метод | Путь | Описание |
|-------|------|----------|
| GET | `/ws?admin=1` | WebSocket для админки (real-time) |
| GET | `/ws` | WebSocket для виджета |
| GET | `/widget?theme=dark&...` | HTML виджет для OBS |
| GET | `/api/timer/state` | Текущее состояние таймера (JSON) |
| POST | `/api/timer/start` | Запуск |
| POST | `/api/timer/pause` | Пауза |
| POST | `/api/timer/toggle` | Переключение |
| POST | `/api/timer/reset` | Сброс |
| POST | `/api/timer/set` | `{ "seconds": 3600 }` |
| POST | `/api/timer/add` | `{ "seconds": 60 }` |
| POST | `/api/timer/mode` | `{ "mode": "countdown" }` |
| POST | `/api/donations/test` | `{ "amount": 100, "source": "donli" }` — тест доната |

## Виджет — параметры URL

```
http://<host>:8080/widget?theme=dark&bg=rgba(0,0,0,0.7)&color=#fff&size=72&format=HH:MM:SS&labels=1
```

| Параметр | Описание | По умолчанию |
|----------|----------|--------------|
| `theme` | Тема: `dark`, `light`, `neon`, `minimal` | `dark` |
| `bg` | Цвет фона (CSS) | из темы |
| `color` | Цвет текста | из темы |
| `size` | Размер шрифта (px) | из темы |
| `format` | `HH:MM:SS`, `MM:SS`, или custom Go format | `HH:MM:SS` |
| `labels` | `1` — показывать подписи ч/м/с | `1` |

## Получение токенов

### donli.gg
1. Зайдите на donli.gg → Настройки → API
2. Создайте **Personal Access Token**
3. Скопируйте в админку

### DonationAlerts
1. Зайдите на DonationAlerts → Настройки → API
2. Скопируйте **OAuth Token**
3. (Опционально) Для real-time — Centrifugo Socket Token
4. Вставьте в админку

## Сетевой доступ

Программа слушает `0.0.0.0:8080` — доступна из локальной сети.

**Для доступа из интернета** (вебхуки не нужны, используется поллинг):
- Поднимите туннель: `ngrok http 8080` или `cloudflared tunnel --url http://localhost:8080`
- Используйте полученный HTTPS URL для доступа к админке с телефона

## Лицензия

MIT