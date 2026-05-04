package okx

import (
	"fmt"
	"strings"
	"time"
)

// FormatGainersForAI formats top gainers as markdown table for AI prompt.
func FormatGainersForAI(items []GainerItem, lang string) string {
	if len(items) == 0 {
		return ""
	}

	var sb strings.Builder
	if lang == "zh" {
		sb.WriteString("#### OKX 合约涨幅榜 (24h)\n")
		sb.WriteString("| 排名 | 交易对 | 价格 | 涨跌幅 | 24h成交额 |\n")
		sb.WriteString("|---|---|---|---|---|\n")
	} else {
		sb.WriteString("#### OKX SWAP Top Gainers (24h)\n")
		sb.WriteString("| Rank | Symbol | Price | Change% | 24h Volume |\n")
		sb.WriteString("|---|---|---|---|---|\n")
	}

	for i, g := range items {
		sb.WriteString(fmt.Sprintf("| %d | %s | %s | %s%% | %s |\n",
			i+1,
			g.Symbol,
			formatUSD(g.Price),
			formatChange(g.Change24h),
			formatUSD(g.Volume24h),
		))
	}

	if lang == "zh" {
		sb.WriteString("\n> 涨幅榜 = 趋势启动信号，需结合OI和量能确认\n")
	} else {
		sb.WriteString("\n> Gainers = trend initiation signal, confirm with OI and volume\n")
	}

	return sb.String()
}

// FormatLosersForAI formats top losers as markdown table for AI prompt.
func FormatLosersForAI(items []GainerItem, lang string) string {
	if len(items) == 0 {
		return ""
	}

	var sb strings.Builder
	if lang == "zh" {
		sb.WriteString("#### OKX 合约跌幅榜 (24h)\n")
		sb.WriteString("| 排名 | 交易对 | 价格 | 跌幅 | 24h成交额 |\n")
		sb.WriteString("|---|---|---|---|---|\n")
	} else {
		sb.WriteString("#### OKX SWAP Top Losers (24h)\n")
		sb.WriteString("| Rank | Symbol | Price | Change% | 24h Volume |\n")
		sb.WriteString("|---|---|---|---|---|\n")
	}

	for i, g := range items {
		sb.WriteString(fmt.Sprintf("| %d | %s | %s | %s%% | %s |\n",
			i+1,
			g.Symbol,
			formatUSD(g.Price),
			formatChange(g.Change24h),
			formatUSD(g.Volume24h),
		))
	}

	if lang == "zh" {
		sb.WriteString("\n> 跌幅榜 = 恐慌/清算信号，可能反弹也可能继续下行\n")
	} else {
		sb.WriteString("\n> Losers = panic/liquidation signal, may bounce or continue down\n")
	}

	return sb.String()
}

// FormatLongShortRatioForAI formats long/short ratio as markdown table.
func FormatLongShortRatioForAI(items []LongShortRatio, instID, lang string) string {
	if len(items) == 0 {
		return ""
	}

	// Take latest 10
	if len(items) > 10 {
		items = items[len(items)-10:]
	}

	var sb strings.Builder
	if lang == "zh" {
		sb.WriteString(fmt.Sprintf("#### OKX 多空比 (%s)\n", instID))
		sb.WriteString("| 时间 | 多头占比 | 空头占比 | 偏向 |\n")
	} else {
		sb.WriteString(fmt.Sprintf("#### OKX Long/Short Ratio (%s)\n", instID))
		sb.WriteString("| Time | Long% | Short% | Bias |\n")
	}
	sb.WriteString("|---|---|---|---|\n")

	for _, r := range items {
		bias := "neutral"
		if r.LongRatio > 0.55 {
			bias = "long"
		} else if r.LongRatio < 0.45 {
			bias = "short"
		}
		sb.WriteString(fmt.Sprintf("| %s | %.1f%% | %.1f%% | %s |\n",
			formatTimestamp(r.Timestamp),
			r.LongRatio*100,
			r.ShortRatio*100,
			bias,
		))
	}

	return sb.String()
}

// ── Formatting helpers ──────────────────────────────────────────────────────

func formatUSD(v float64) string {
	if v >= 1e9 {
		return fmt.Sprintf("%.2fB", v/1e9)
	}
	if v >= 1e6 {
		return fmt.Sprintf("%.2fM", v/1e6)
	}
	if v >= 1e3 {
		return fmt.Sprintf("%.2fK", v/1e3)
	}
	return fmt.Sprintf("%.2f", v)
}

func formatChange(pct float64) string {
	if pct >= 0 {
		return fmt.Sprintf("+%.2f", pct)
	}
	return fmt.Sprintf("%.2f", pct)
}

func formatTimestamp(ms int64) string {
	if ms == 0 {
		return "-"
	}
	t := time.Unix(ms/1000, 0).UTC()
	return t.Format("15:04")
}
