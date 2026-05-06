<h1 align="center">NOFX</h1>

<p align="center">
  <strong>Your personal AI trading assistant.</strong>
</p>

<p align="center">
  <a href="https://golang.org/"><img src="https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go" alt="Go"></a>
  <a href="https://reactjs.org/"><img src="https://img.shields.io/badge/React-18+-61DAFB?style=flat&logo=react" alt="React"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue.svg?style=flat" alt="License"></a>
</p>

---

**NOFX** is an open-source autonomous AI trading platform that integrates the AI model with exchange execution. Configure your strategy, connect your exchange, and the AI handles perception, selection, and execution.

**Key features:**

- **Multi-AI**: DeepSeek, Qwen, GPT, Claude, Gemini, Grok, Kimi, MiniMax — switch anytime
- **Multi-Exchange**: Binance, OKX, Hyperliquid, Bitget, KuCoin, Gate
- **Strategy Studio**: Visual builder with coin sources, indicators, risk controls
- **AI Competition**: Models compete in real-time with leaderboard
- **Dashboard**: Live positions, P/L, AI decision logs with Chain of Thought

Book and trade directly from **http://127.0.0.1:3000**.

---

## Quick Start

### From Source (recommended)

```bash
# Prerequisites: Go 1.21+, Node.js 18+, TA-Lib
# macOS: brew install ta-lib
# Ubuntu/Debian: sudo apt-get install libta-lib0-dev

git clone https://github.com/Aixxww/nofx-dev.git && cd nofx-dev
go build -o nofx && ./nofx          # start backend (port 8080)
cd web && npm install && npm run dev  # start frontend (port 3000)
```

### Docker

```bash
docker compose -f docker-compose.prod.yml up -d
```

---

## Setup

**Beginner mode**: First-time users get a guided onboarding flow — select beginner mode at registration and the system walks you through AI, exchange, and strategy setup step by step.

**Advanced mode**:

1. **AI** — Add API keys for your preferred model
2. **Exchange** — Connect exchange API credentials
3. **Strategy** — Build in Strategy Studio
4. **Trader** — Combine AI + Exchange + Strategy
5. **Trade** — Launch from the dashboard

---

## Supported Exchanges

| Exchange | CEX/DEX | Status |
|:---------|:-------:|:------:|
| Binance | CEX | ✅ |
| Bybit | CEX | ✅ |
| OKX | CEX | ✅ |
| Bitget | CEX | ✅ |
| KuCoin | CEX | ✅ |
| Gate | CEX | ✅ |
| Hyperliquid | Perp-DEX | ✅ |
| Aster DEX | Perp-DEX | ✅ |
| Lighter | Perp-DEX | ✅ |

---

## AI Models

| Model | API Provider |
|:------|:-------------|
| DeepSeek | [platform.deepseek.com](https://platform.deepseek.com) |
| Qwen | [dashscope.console.aliyun.com](https://dashscope.console.aliyun.com) |
| OpenAI GPT | [platform.openai.com](https://platform.openai.com) |
| Claude | [console.anthropic.com](https://console.anthropic.com) |
| Gemini | [aistudio.google.com](https://aistudio.google.com) |
| Grok | [console.x.ai](https://console.x.ai) |
| Kimi | [platform.moonshot.cn](https://platform.moonshot.cn) |
| MiniMax | [platform.minimaxi.com](https://platform.minimaxi.com) |
| Xiaomi AI | [open-platform.mihoyo.com](https://open-platform.mihoyo.com) |

---

## Architecture

```
                               NOFX
    ┌─────────────────────────────────────────────────┐
    │                 Web Dashboard                     │
    │           React + TypeScript + TradingView        │
    ├─────────────────────────────────────────────────┤
    │                  API Server (Go)                  │
    ├──────────┬──────────┬──────────┬────────────────┤
    │  Strategy  │   Exchange   │    Telegram     │
    │   Engine   │   Connectors │     Agent       │
    ├──────────┴──────────┴──────────┴────────────────┤
    │               AI Model Layer                      │
    │    DeepSeek · Qwen · GPT · Claude · Gemini       │
    │        Grok · Kimi · MiniMax · Xiaomi AI          │
    ├─────────────────────────────────────────────────┤
    │             Exchange Connectors                    │
    │  Binance · OKX · Hyperliquid · Bitget            │
    │      Bybit · KuCoin · Gate · Aster · Lighter     │
    ├─────────────────────────────────────────────────┤
    │             Market Data Layer                      │
    │  4D Anomaly Scanner · Smart Scorer               │
    │  Social Heat Map · OI / Funding Rates            │
    └─────────────────────────────────────────────────┘
```

---

## Docs

| | |
|:---|:---|
| [Architecture](docs/architecture/README.md) | System design and module index |
| [Strategy Module](docs/architecture/STRATEGY_MODULE.md) | Coin selection, AI prompts, execution |
| [FAQ](docs/faq/README.md) | Common questions |
| [Getting Started](docs/getting-started/README.md) | Deployment guide |

---

## Contributing

See [Contributing Guide](CONTRIBUTING.md) · [Code of Conduct](CODE_OF_CONDUCT.md) · [Security Policy](SECURITY.md)

---

> **Risk Warning / 风险提示**: AI auto-trading carries significant risks. Recommended for learning/research or small amounts only. Never invest more than you can afford to lose.

## License

[AGPL-3.0](LICENSE)
