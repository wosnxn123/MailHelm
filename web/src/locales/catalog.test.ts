import { describe, expect, it } from 'vitest'
import { readFileSync, readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import zh from './zh.json'
import en from './en.json'
import ja from './ja.json'
import de from './de.json'
import es from './es.json'
import fr from './fr.json'
import zhHant from './zh-Hant.json'

describe('Console translations', () => {
  const variables = (s: string) => s.match(/\{\{[^{}]+\}\}/g)?.sort() ?? []
  for (const [name, catalog] of Object.entries({ zh, 'zh-Hant': zhHant, en, ja, de, es, fr })) {
    it(name + ' has every message and interpolation', () => {
      expect(Object.keys(catalog).sort()).toEqual(Object.keys(en).sort())
      for (const id of Object.keys(en) as (keyof typeof en)[]) {
        expect(catalog[id].trim(), id).not.toBe('')
        expect(variables(catalog[id]), id).toEqual(variables(en[id]))
      }
    })
  }
  it('contains all static component labels and Go API errors', () => {
    const keys = new Set(Object.keys(en))
    const files = (dir: string, ext: string) =>
      readdirSync(dir, { recursive: true, encoding: 'utf8' })
        .filter((x) => x.endsWith(ext) && !x.includes('_test.'))
        .map((x) => readFileSync(resolve(dir, x), 'utf8'))
    const labels = files('src', '.tsx').flatMap((s) =>
      Array.from(s.matchAll(/\b(?:t|tx)\('([^']+)'(?!\s*\+)/g), (m) => m[1]),
    )
    const errors = files('../internal/core', '.go').flatMap((s) =>
      Array.from(
        s.matchAll(/\b(?:invalid|conflict|fail)\((?:\d+,\s*)?"([^"]+)"/g),
        (m) => 'err_' + m[1],
      ),
    )
    expect([
      ...new Set(
        [...labels, ...errors, ...[1, 2, 3, 4].map((n) => `guide${n}`)].filter((id) => !keys.has(id)),
      ),
    ]).toEqual([])
  })
})
