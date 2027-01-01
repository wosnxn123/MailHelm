import { describe, expect, it } from 'vitest'
import { change, curve, rate, scale, percent } from './metrics'

describe('Delivery metrics', () => {
  it('computes acceptance only for definitive outcomes', () => {
    expect(rate({ accepted: 0, rejected: 0 })).toBeNull()
    expect(rate({ accepted: 3, rejected: 1 })).toBe(75)
    expect(rate({ accepted: 0, rejected: 1 })).toBe(0)
  })
  it('distinguishes small changes from a flat or missing baseline', () => {
    expect(change(11, 0)).toBeNull()
    expect(change(5, 5)).toBeNull()
    expect(change(5010, 5009)).toEqual({ up: true, value: '<0.1%' })
    expect(change(9, 12)).toEqual({ up: false, value: '25.0%' })
  })
  it('formats percentages with the active locale', () => {
    expect(percent(91.25, 2, 'en-US')).toBe('91.25%')
    expect(percent(91.25, 2, 'de-DE')).toBe('91,25\u00a0%')
    expect(change(5010, 5009, 'fr-FR')?.value).toBe('<0,1\u00a0%')
  })
  it('uses four equal integer grid intervals that cover all observations', () => {
    for (const peak of [0, 1, 5, 16, 98, 1670, 982135, 1e7]) {
      const top = scale(peak)
      expect(top).toBeGreaterThanOrEqual(peak)
      expect(top % 4).toBe(0)
    }
  })
  it('does not emit invalid SVG for zero, empty or single-point series', () => {
    expect(curve([], 100, 60, 4)).toBe('')
    expect(curve([0], 100, 60, 0)).toBe('')
    expect(curve([0], 100, 60, 1)).toBe('M0 60')
    expect(curve([0, 5, 1, 20, 0], 100, 60, 20)).toMatch(/^M0 60 C.* 100,60$/)
  })
})
