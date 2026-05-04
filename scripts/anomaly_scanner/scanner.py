#!/usr/bin/env python3
"""
NOFX 4D Anomaly Scanner
========================
Scans Binance Futures for structural anomalies using a 4-dimensional resonance model:
  1. Volume divergence (futures/spot ratio)
  2. Open Interest stealth accumulation (OI change rate)
  3. Funding rate squeeze fuel (extreme negative funding)
  4. Liquidity sweep wick detection (long lower wicks)

Posts scored signals to http://localhost:8080/api/anomaly/signals

Usage:
  python3 scanner.py                     # One-shot scan, POST results
  python3 scanner.py --loop 300          # Every 300 seconds
  python3 scanner.py --dry-run           # Print only, don't POST
  python3 scanner.py --top 10            # Show top N in console
"""

import argparse
import json
import logging
import os
import re
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from dataclasses import dataclass, field, asdict
from datetime import datetime, timezone
from typing import Optional

import requests

# ─── Config ──────────────────────────────────────────────────────────────────
BINANCE_FAPI = "https://fapi.binance.com"
BINANCE_API  = "https://api.binance.com"
NOFX_API     = os.getenv("NOFX_API_URL", "http://localhost:8080/api/anomaly/signals")

VOL_RATIO_THRESHOLD     = float(os.getenv("VOL_RATIO_THRESHOLD", "5"))
OI_SURGE_THRESHOLD_PCT  = float(os.getenv("OI_SURGE_THRESHOLD", "20"))     # %
FUNDING_RATE_THRESHOLD  = float(os.getenv("FUNDING_RATE_THRESHOLD", "-0.05"))  # %
MAX_AMPLITUDE_PCT       = float(os.getenv("MAX_AMPLITUDE_PCT", "10"))
MAX_FUTURES_VOL_USDT    = float(os.getenv("MAX_FUTURES_VOL", "500000000"))
MIN_FUTURES_VOL_USDT    = float(os.getenv("MIN_FUTURES_VOL", "500000"))
ALERT_SCORE_THRESHOLD   = int(os.getenv("ALERT_SCORE_THRESHOLD", "75"))
EXCLUDE_SYMBOLS_RAW     = os.getenv("EXCLUDE_SYMBOLS", "BNBUSDT,FDUSDUSDT,BTCSTUSDT")
TOP_N                   = int(os.getenv("TOP_N", "10"))
WICK_BODY_RATIO         = float(os.getenv("WICK_BODY_RATIO", "2.5"))

EXCLUDE_SYMBOLS = {s.strip().upper() for s in EXCLUDE_SYMBOLS_RAW.split(",") if s.strip()}

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    datefmt="%H:%M:%S",
)
log = logging.getLogger("anomaly-scanner")

# ─── Data Structures ─────────────────────────────────────────────────────────

@dataclass
class Candidate:
    symbol: str
    last_price: float = 0.0
    quote_volume_24h: float = 0.0        # futures
    spot_quote_volume_24h: float = 0.0
    volatility_ratio: float = 0.0         # futures/spot
    amplitude_pct: float = 0.0            # (high-low)/low %
    # Deep analysis (populated in step 3)
    oi_current: float = 0.0
    oi_change_rate: float = 0.0           # 24h %
    funding_rate: float = 0.0
    wick_detected: bool = False
    wick_low: float = 0.0                 # lowest wick point (for stop loss)
    # Scores
    vol_ratio_score: float = 0.0          # max 30
    oi_score: float = 0.0                 # max 30
    funding_rate_score: float = 0.0       # max 20
    wick_score: float = 0.0               # max 20
    anomaly_score: float = 0.0            # sum of 4 dims
    phase: str = ""
    # Action levels
    entry_low: float = 0.0
    entry_high: float = 0.0
    stop_loss: float = 0.0
    high_24h: float = 0.0
    low_24h: float = 0.0


# ─── HTTP helpers ────────────────────────────────────────────────────────────

SESSION = requests.Session()
SESSION.headers.update({"User-Agent": "NOFX-AnomalyScanner/1.0"})
REQUEST_TIMEOUT = 15


def fapi_get(path: str, params: dict = None) -> dict:
    url = f"{BINANCE_FAPI}{path}"
    r = SESSION.get(url, params=params, timeout=REQUEST_TIMEOUT)
    r.raise_for_status()
    return r.json()


def spot_get(path: str, params: dict = None) -> dict:
    url = f"{BINANCE_API}{path}"
    r = SESSION.get(url, params=params, timeout=REQUEST_TIMEOUT)
    r.raise_for_status()
    return r.json()


def post_nofx(signals: list[dict]) -> dict:
    r = SESSION.post(NOFX_API, json=signals, timeout=REQUEST_TIMEOUT)
    r.raise_for_status()
    return r.json()


# ─── Step 1: Fetch All Data ──────────────────────────────────────────────────

def fetch_futures_24hr() -> list[dict]:
    """GET /fapi/v1/ticker/24hr"""
    return fapi_get("/fapi/v1/ticker/24hr")


def fetch_spot_24hr() -> dict[str, dict]:
    """GET /api/v3/ticker/24hr -> symbol map"""
    raw = spot_get("/api/v3/ticker/24hr")
    return {item["symbol"]: item for item in raw}


def normalize_symbol(contract_name: str) -> str:
    """1000PEPEUSDT -> PEPEUSDT, XRPUSDT -> XRPUSDT"""
    symbol = contract_name.upper()
    # Strip numeric prefixes like 1000PEPE -> PEPE
    symbol = re.sub(r"^\d+", "", symbol)
    # Ensure it ends with USDT
    if not symbol.endswith("USDT"):
        symbol = symbol + "USDT"
    return symbol


# ─── Step 2: Macro Filter ────────────────────────────────────────────────────

def macro_filter(futures: list[dict], spot_map: dict[str, dict]) -> list[Candidate]:
    candidates = []
    for item in futures:
        symbol = item["symbol"].upper()

        # Skip non-perpetual (contains underscore)
        if "_" in symbol:
            continue

        # Skip exclude list
        if symbol in EXCLUDE_SYMBOLS:
            continue

        quote_vol = float(item.get("quoteVolume", 0))

        # Skip whale caps
        if quote_vol > MAX_FUTURES_VOL_USDT:
            continue

        # Skip dead coins
        if quote_vol < MIN_FUTURES_VOL_USDT:
            continue

        # Spot data lookup
        norm = normalize_symbol(symbol)
        spot = spot_map.get(norm)
        if not spot:
            continue

        spot_vol = float(spot.get("quoteVolume", 0))
        if spot_vol <= 0:
            continue

        vol_ratio = quote_vol / spot_vol
        high = float(item.get("highPrice", 0))
        low = float(item.get("lowPrice", 0))
        last = float(item.get("lastPrice", 0))

        if low <= 0 or high <= 0:
            continue

        amplitude = (high - low) / low * 100  # %

        if vol_ratio < VOL_RATIO_THRESHOLD:
            continue
        if amplitude > MAX_AMPLITUDE_PCT:
            continue

        candidates.append(Candidate(
            symbol=symbol,
            last_price=last,
            quote_volume_24h=quote_vol,
            spot_quote_volume_24h=spot_vol,
            volatility_ratio=round(vol_ratio, 2),
            amplitude_pct=round(amplitude, 4),
            high_24h=high,
            low_24h=low,
        ))

    candidates.sort(key=lambda c: c.volatility_ratio, reverse=True)
    return candidates[:50]  # cap work for API calls


# ─── Step 3: Deep Analysis (OI + Funding + Wick) ─────────────────────────────

def fetch_oi_24h(symbol: str) -> tuple[float, float]:
    """Fetch 24h OI history, return (current_oi, oi_change_rate)."""
    try:
        data = fapi_get("/futures/data/openInterestHist", {
            "symbol": symbol,
            "period": "1h",
            "limit": 24,
        })
        if not data or len(data) < 2:
            return 0.0, 0.0
        first_oi = float(data[0]["sumOpenInterestValue"])
        last_oi  = float(data[-1]["sumOpenInterestValue"])
        if first_oi <= 0:
            return last_oi, 0.0
        rate = (last_oi - first_oi) / first_oi  # fractional
        return last_oi, round(rate * 100, 2)     # %
    except Exception as e:
        log.warning(f"[{symbol}] OI fetch failed: {e}")
        return 0.0, 0.0


def fetch_funding_rate(symbol: str) -> float:
    """Fetch latest funding rate (fractional, e.g. -0.0005 = -0.05%)."""
    try:
        data = fapi_get("/fapi/v1/premiumIndex", {"symbol": symbol})
        return float(data.get("lastFundingRate", 0))
    except Exception as e:
        log.warning(f"[{symbol}] Funding rate fetch failed: {e}")
        return 0.0


def detect_wick(symbol: str) -> tuple[bool, float]:
    """
    Fetch 4H klines, detect liquidity sweep wicks.
    Returns (wick_detected, wick_low_price).
    """
    try:
        klines = fapi_get("/fapi/v1/klines", {
            "symbol": symbol,
            "interval": "4h",
            "limit": 42,   # 7 days of 4h candles
        })
        if not klines:
            return False, 0.0

        wick_low = float("inf")
        detected = False

        for k in klines:
            o, h, l, c = float(k[1]), float(k[2]), float(k[3]), float(k[4])
            body = abs(c - o)
            if body <= 0:
                continue
            lower_wick = min(o, c) - l
            if lower_wick / body > WICK_BODY_RATIO:
                # Confirm: close above average of 3 prior candles
                idx = klines.index(k)
                if idx >= 3:
                    prior_avg = sum(
                        float(klines[j][4]) for j in range(idx - 3, idx)
                    ) / 3
                    if c > prior_avg * 0.98:  # close recovered above prior avg
                        detected = True
                        wick_low = min(wick_low, l)

        if not detected:
            wick_low = 0.0

        return detected, wick_low
    except Exception as e:
        log.warning(f"[{symbol}] Wick detection failed: {e}")
        return False, 0.0


def analyze_candidate(c: Candidate) -> Candidate:
    """Run deep analysis on a single candidate."""
    # OI
    c.oi_current, c.oi_change_rate = fetch_oi_24h(c.symbol)
    time.sleep(0.05)

    # Funding rate
    raw_funding = fetch_funding_rate(c.symbol)
    c.funding_rate = round(raw_funding * 100, 4)  # convert to % for display
    time.sleep(0.05)

    # Wick detection
    c.wick_detected, c.wick_low = detect_wick(c.symbol)
    time.sleep(0.05)

    # ── Scoring ──
    # Dim 1: Volume ratio (max 30)
    if c.volatility_ratio >= VOL_RATIO_THRESHOLD * 2:
        c.vol_ratio_score = 30
    elif c.volatility_ratio >= VOL_RATIO_THRESHOLD:
        c.vol_ratio_score = 15

    # Dim 2: OI stealth (max 30)
    if c.oi_change_rate >= OI_SURGE_THRESHOLD_PCT:
        c.oi_score = 30
    elif c.oi_change_rate >= OI_SURGE_THRESHOLD_PCT * 0.6:
        c.oi_score = 18

    # Dim 3: Funding rate squeeze (max 20)
    # funding_rate_threshold is given as % (e.g. -0.05%)
    if c.funding_rate <= FUNDING_RATE_THRESHOLD:
        c.funding_rate_score = 20
    elif c.funding_rate <= FUNDING_RATE_THRESHOLD * 0.5:
        c.funding_rate_score = 10

    # Dim 4: Wick sweep (max 20)
    if c.wick_detected:
        c.wick_score = 20

    c.anomaly_score = (
        c.vol_ratio_score + c.oi_score +
        c.funding_rate_score + c.wick_score
    )

    # ── Phase determination ──
    if c.anomaly_score >= 90 and c.wick_detected:
        c.phase = "拉升前夕"
    elif c.anomaly_score >= 80 and c.oi_change_rate >= OI_SURGE_THRESHOLD_PCT:
        c.phase = "诱空蓄势末期"
    elif c.anomaly_score >= ALERT_SCORE_THRESHOLD:
        c.phase = "底仓潜伏吸筹"
    elif c.anomaly_score >= 50:
        c.phase = "初筛通过"
    else:
        c.phase = "信号不足"

    # ── Action levels ──
    if c.anomaly_score >= ALERT_SCORE_THRESHOLD:
        amp = c.amplitude_pct / 100
        c.entry_low  = round(c.last_price * (1 - amp / 2), 10)
        c.entry_high = round(c.last_price * 1.01, 10)
        if c.wick_low > 0:
            c.stop_loss = round(c.wick_low * 0.98, 10)
        else:
            c.stop_loss = round(c.low_24h * 0.97, 10)

    return c


# ─── Main Scanner Loop ───────────────────────────────────────────────────────

def run_scan(dry_run=False) -> list[Candidate]:
    start = time.time()

    log.info("📡 Fetching Binance 24hr futures data...")
    futures_raw = fetch_futures_24hr()
    log.info(f"   → {len(futures_raw)} futures contracts")

    log.info("📡 Fetching Binance 24hr spot data...")
    spot_map = fetch_spot_24hr()
    log.info(f"   → {len(spot_map)} spot symbols")

    # Step 2: Macro filter
    candidates = macro_filter(futures_raw, spot_map)
    log.info(f"🔍 Macro filter: {len(candidates)} candidates (vol_ratio≥{VOL_RATIO_THRESHOLD}, amp≤{MAX_AMPLITUDE_PCT}%)")

    if not candidates:
        log.info("⚠️  No candidates passed macro filter")
        return []

    # Step 3-5: Deep analysis (parallelized, max 5 workers to be nice to API)
    log.info(f"🔬 Running deep analysis on {len(candidates)} candidates...")
    analyzed = []
    with ThreadPoolExecutor(max_workers=5) as pool:
        futures_dict = {pool.submit(analyze_candidate, c): c for c in candidates}
        for f in as_completed(futures_dict):
            try:
                result = f.result()
                analyzed.append(result)
            except Exception as e:
                sym = futures_dict[f].symbol
                log.error(f"[{sym}] Analysis failed: {e}")

    # Sort by score
    analyzed.sort(key=lambda c: c.anomaly_score, reverse=True)

    elapsed = time.time() - start

    # Console summary
    high_risk = [c for c in analyzed if c.anomaly_score >= ALERT_SCORE_THRESHOLD]
    log.info(f"✅ Scan complete in {elapsed:.1f}s | {len(analyzed)} analyzed | {len(high_risk)} high-risk signals")

    # Print top N
    for i, c in enumerate(analyzed[:TOP_N]):
        risk = "🔴" if c.anomaly_score >= ALERT_SCORE_THRESHOLD else "🟡" if c.anomaly_score >= 50 else "⚪"
        log.info(
            f"  {risk} #{i+1} {c.symbol:<12} "
            f"score={c.anomaly_score:5.1f}  "
            f"V={c.vol_ratio_score:2.0f} O={c.oi_score:2.0f} F={c.funding_rate_score:2.0f} W={c.wick_score:2.0f}  "
            f"vol_ratio={c.volatility_ratio:.1f}x  "
            f"oi={c.oi_change_rate:+.1f}%  "
            f"funding={c.funding_rate:.4f}%  "
            f"phase={c.phase}"
        )

    return analyzed


def build_signal_payload(analyzed: list[Candidate]) -> list[dict]:
    """Convert analyzed candidates to POST payload (signals with score > 0)."""
    signals = []
    for c in analyzed:
        if c.anomaly_score <= 0:
            continue
        signals.append({
            "symbol":        c.symbol,
            "anomaly_score": c.anomaly_score,
            "phase":         c.phase,
            "vol_ratio_score": c.vol_ratio_score,
            "oi_score":      c.oi_score,
            "funding_rate_score": c.funding_rate_score,
            "wick_score":    c.wick_score,
            "vol_ratio":     c.volatility_ratio,
            "oi_change_rate": c.oi_change_rate,
            "funding_rate":  c.funding_rate,
            "wick_detected": c.wick_detected,
            "entry_low":     c.entry_low,
            "entry_high":    c.entry_high,
            "stop_loss":     c.stop_loss,
        })
    return signals


def post_signals(signals: list[dict]) -> bool:
    if not signals:
        log.info("⚪ No signals to POST")
        return True

    log.info(f"📤 POSTing {len(signals)} anomaly signals to {NOFX_API}")
    try:
        result = post_nofx(signals)
        log.info(f"   → Response: {json.dumps(result)}")
        return True
    except Exception as e:
        log.error(f"❌ POST failed: {e}")
        return False


# ─── CLI ─────────────────────────────────────────────────────────────────────

def main():
    parser = argparse.ArgumentParser(description="NOFX 4D Anomaly Scanner")
    parser.add_argument("--loop", type=int, default=0,
                        help="Run every N seconds (0 = one-shot)")
    parser.add_argument("--dry-run", action="store_true",
                        help="Print signals but don't POST to NOFX")
    parser.add_argument("--top", type=int, default=TOP_N,
                        help=f"Show top N in console (default {TOP_N})")
    parser.add_argument("--no-post", action="store_true",
                        help="Analyze but don't POST (alias for --dry-run)")
    args = parser.parse_args()

    no_post = args.dry_run or args.no_post
    top_n = args.top

    log.info("🚀 NOFX 4D Anomaly Scanner starting...")
    log.info(f"   Config: vol_ratio≥{VOL_RATIO_THRESHOLD}x  "
             f"oi≥{OI_SURGE_THRESHOLD_PCT}%  "
             f"funding≤{FUNDING_RATE_THRESHOLD}%  "
             f"amp≤{MAX_AMPLITUDE_PCT}%")
    log.info(f"   NOFX endpoint: {NOFX_API}")
    log.info(f"   Mode: {'DRY-RUN' if no_post else 'LIVE'} | loop={args.loop}s")

    while True:
        try:
            analyzed = run_scan(dry_run=no_post)
            signals = build_signal_payload(analyzed)

            if not no_post and signals:
                post_signals(signals)

        except KeyboardInterrupt:
            log.info("🛑 Interrupted, shutting down")
            sys.exit(0)
        except Exception as e:
            log.error(f"❌ Scan iteration failed: {e}", exc_info=True)

        if args.loop <= 0:
            break

        log.info(f"💤 Sleeping {args.loop}s until next scan...")
        try:
            time.sleep(args.loop)
        except KeyboardInterrupt:
            log.info("🛑 Interrupted during sleep, shutting down")
            sys.exit(0)


if __name__ == "__main__":
    main()
