import type { Totals } from '../types'
export function rate({ accepted, rejected }: Pick<Totals, 'accepted' | 'rejected'>) {
  return accepted + rejected === 0 ? null : (accepted / (accepted + rejected)) * 100
}
export function percent(value: number, digits: number, locale: string) {
  return new Intl.NumberFormat(locale, {
    style: 'percent',
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  }).format(value / 100)
}
export function change(a: number, b: number, locale = 'en-US') {
  if (b === 0 || a === b) return null
  const n = ((a - b) * 100) / b
  return {
    up: n > 0,
    value: (Math.abs(n) < 0.1 ? '<' : '') + percent(Math.max(Math.abs(n), 0.1), 1, locale),
  }
}
export function curve(Y: number[], width: number, height: number, limit: number) {
  if (!Y.length || limit <= 0) return ''
  const points = Y.map((v, i) => [(width * i) / Math.max(1, Y.length - 1), height * (1 - v / limit)])
  let d = 'M' + points[0].join(' ')
  for (let i = 1; i < points.length; i++) {
    const [x0, y0] = points[i - 1],
      [x1, y1] = points[i]
    const last = points[Math.max(0, i - 2)][1],
      next = points[Math.min(points.length - 1, i + 1)][1]
    const delta = (x1 - x0) / 3
    const gradientA = (y1 - y0) * (y0 - last) <= 0 ? 0 : (y1 - last) / 6
    const gradientB = (next - y1) * (y1 - y0) <= 0 ? 0 : (next - y0) / 6
    const clamp = (v: number) => Math.max(Math.min(y0, y1), Math.min(Math.max(y0, y1), v))
    d += ` C${x0 + delta},${clamp(y0 + gradientA)} ${x1 - delta},${clamp(y1 - gradientB)} ${x1},${y1}`
  }
  return d
}
export function scale(max: number) {
  if (max <= 4) return 4
  const power = 10 ** Math.floor(Math.log10(max / 4))
  return Math.ceil(max / power / 4) * power * 4
}
