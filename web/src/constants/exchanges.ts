// Exchange registration links
// All links point to official exchange registration pages
export const EXCHANGE_REGISTRATION_LINKS: Record<string, {
  url: string
}> = {
  binance: {
    url: 'https://www.binance.com/register',
  },
  okx: {
    url: 'https://www.okx.com/register',
  },
  bybit: {
    url: 'https://www.bybit.com/register',
  },
  bitget: {
    url: 'https://www.bitget.com/register',
  },
  gate: {
    url: 'https://www.gate.io/register',
  },
  kucoin: {
    url: 'https://www.kucoin.com/register',
  },
  hyperliquid: {
    url: 'https://app.hyperliquid.xyz',
  },
  aster: {
    url: 'https://www.asterdex.com',
  },
  lighter: {
    url: 'https://app.lighter.xyz',
  },
  indodax: {
    url: 'https://indodax.com/register',
  },
}

// Landing page footer supporters (subset of exchanges)
export const FOOTER_SUPPORTER_EXCHANGES = [
  { name: 'Binance', ...EXCHANGE_REGISTRATION_LINKS.binance },
  { name: 'Bybit', ...EXCHANGE_REGISTRATION_LINKS.bybit },
  { name: 'OKX', ...EXCHANGE_REGISTRATION_LINKS.okx },
  { name: 'Bitget', ...EXCHANGE_REGISTRATION_LINKS.bitget },
  { name: 'Gate.io', ...EXCHANGE_REGISTRATION_LINKS.gate },
  { name: 'KuCoin', ...EXCHANGE_REGISTRATION_LINKS.kucoin },
  { name: 'Hyperliquid', ...EXCHANGE_REGISTRATION_LINKS.hyperliquid },
  { name: 'Aster DEX', ...EXCHANGE_REGISTRATION_LINKS.aster },
  { name: 'Lighter', ...EXCHANGE_REGISTRATION_LINKS.lighter },
]
