// NOFX Branding Constants
// Official project links — forked projects may freely modify these

export const OFFICIAL_LINKS = {
  twitter: 'https://x.com/nofx_official',
  telegram: 'https://t.me/nofx_dev_community',
  github: 'https://github.com/NoFxAiOS/nofx',
} as const

export const BRAND_INFO = {
  name: 'NOFX',
  tagline: 'AI Trading Platform',
  version: '1.0.0',
  social: {
    x: () => OFFICIAL_LINKS.twitter,
    tg: () => OFFICIAL_LINKS.telegram,
    gh: () => OFFICIAL_LINKS.github,
  }
} as const
