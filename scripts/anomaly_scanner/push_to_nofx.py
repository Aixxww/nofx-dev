#!/usr/bin/env python3
"""
push_to_nofx.py - BSM → NOFX bridge
Reads BSM database, transforms scores into NOFX anomaly signal format, and POSTs.

Usage:
  python3 push_to_nofx.py                          # One-shot from BSM DB
  python3 push_to_nofx.py --loop 300               # Every 300s
"""

import argparse
import json
import os
import sqlite3
import time

import requests

NOFX_API  = os.getenv("NOFX_API_URL", "http://localhost:8080/api/anomaly/signals")
BSM_DB    = os.getenv("BSM_DB_PATH", os.path.expanduser("~/.openclaw/workspace/bsm.db"))

SESSION = requests.Session()
SESSION.headers.update({"User-Agent": "NOFX-BSMBridge/1.0"})

def fetch_bsm_heat_scores(min_score: float = 30) -> list[dict]:
    """Read square_heat_scores from BSM database."""
    if not os.path.exists(BSM_DB):
        return []
    conn = sqlite3.connect(BSM_DB)
    conn.row_factory = sqlite3.Row
    cur = conn.cursor()
    cur.execute("""
        SELECT symbol, heat_score, source, recorded_at
        FROM square_heat_scores
        WHERE heat_score >= ?
        ORDER BY recorded_at DESC
    """, (min_score,))
    rows = cur.fetchall()
    conn.close()
    return [dict(r) for r in rows]


def transform_to_signals(heat_data: list[dict]) -> list[dict]:
    """Convert heat scores to NOFX anomaly signal format."""
    signals = []
    for entry in heat_data:
        symbol = entry["symbol"].upper()
        if not symbol.endswith("USDT"):
            symbol = symbol + "USDT"
        heat = entry["heat_score"]
        # Map heat score -> anomaly score (heat 0-100 -> anomaly scale)
        anomaly_score = min(100, heat)
        phase = "社交热度升温" if heat >= 70 else "热度初现"
        signals.append({
            "symbol":            symbol,
            "anomaly_score":     anomaly_score,
            "phase":             phase,
            "vol_ratio_score":   0,
            "oi_score":          0,
            "funding_rate_score": 0,
            "wick_score":        0,
            "vol_ratio":         0,
            "oi_change_rate":    0,
            "funding_rate":      0,
            "wick_detected":     False,
            "entry_low":         0,
            "entry_high":        0,
            "stop_loss":         0,
        })
    return signals


def post_signals(signals: list[dict]) -> bool:
    try:
        r = SESSION.post(NOFX_API, json=signals, timeout=15)
        r.raise_for_status()
        print(f"✅ Posted {len(signals)} BSM signals: {json.dumps(r.json())}")
        return True
    except Exception as e:
        print(f"❌ POST failed: {e}")
        return False


def main():
    parser = argparse.ArgumentParser(description="BSM → NOFX bridge")
    parser.add_argument("--loop", type=int, default=0)
    parser.add_argument("--min-heat", type=float, default=30)
    args = parser.parse_args()

    while True:
        heat = fetch_bsm_heat_scores(args.min_heat)
        if heat:
            signals = transform_to_signals(heat)
            post_signals(signals)
        else:
            print("⚠️  No BSM heat data found")

        if args.loop <= 0:
            break
        time.sleep(args.loop)


if __name__ == "__main__":
    main()
