import { describe, expect, it } from 'vitest'
import { preferredLanguage } from './preferences'

describe('Locale negotiation', () => {
  it('prefers an explicitly selected interface over the browser', () => {
    expect(preferredLanguage('es', ['zh', 'ja'])).toBe('es')
    expect(preferredLanguage('zh-Hant', ['en-US'])).toBe('zh-Hant')
  })
  it('uses the first supported language and respects Chinese script variants', () => {
    expect(preferredLanguage(null, ['it-CH', 'fr-CH'])).toBe('fr')
    expect(preferredLanguage(null, ['zh-HK'])).toBe('zh-Hant')
    expect(preferredLanguage(null, ['zh-Hant-CN'])).toBe('zh-Hant')
    expect(preferredLanguage(null, ['zh-Hans-HK'])).toBe('zh')
    expect(preferredLanguage(null, ['de-AT'])).toBe('de')
  })
  it('falls back to English with unknown settings', () => {
    expect(preferredLanguage('constructor', ['unknown'])).toBe('en')
  })
})
