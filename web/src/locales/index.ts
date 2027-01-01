import i18n from 'i18next'
import { initReactI18next, useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { preferredLanguage, readPreference, savePreference, supported, type Lang } from '../preferences'
import en from './en.json'
export { langs, type Lang } from '../preferences'

const packages = {
  zh: () => import('./zh.json'),
  'zh-Hant': () => import('./zh-Hant.json'),
  ja: () => import('./ja.json'),
  de: () => import('./de.json'),
  es: () => import('./es.json'),
  fr: () => import('./fr.json'),
}
await i18n.use(initReactI18next).init({
  resources: { en: { translation: en } },
  lng: 'en',
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
  initAsync: false,
})

let selection = 0
export async function changeLanguage(code: string) {
  if (!supported(code)) return
  const pending = ++selection
  try {
    if (code !== 'en' && !i18n.hasResourceBundle(code, 'translation')) {
      const { default: messages } = await packages[code]()
      i18n.addResourceBundle(code, 'translation', messages)
    }
    if (pending === selection) await i18n.changeLanguage(code)
  } catch {
    if (pending === selection) toast.error(tx('err_network'))
  }
}

export const localeCode = () =>
  ({ zh: 'zh-CN', 'zh-Hant': 'zh-TW', en: 'en-US', ja: 'ja-JP', de: 'de-DE', es: 'es-ES', fr: 'fr-FR' })[
    i18n.language
  ] || 'en-US'
await changeLanguage(
  preferredLanguage(readPreference('mh-lang'), navigator.languages || [navigator.language]),
)
document.documentElement.lang = localeCode()
i18n.on('languageChanged', (lang) => {
  savePreference('mh-lang', lang)
  document.documentElement.lang = localeCode()
})
export function tx(
  key: string,
  values: Record<string, string | number> = {},
  fallback?: string,
): string {
  return String(i18n.t(key, { ...values, defaultValue: fallback ? String(i18n.t(fallback)) : key }))
}
export function useText() {
  useTranslation()
  return tx
}
export const lang = () => i18n.language as Lang
export const num = (n: number) => n.toLocaleString(localeCode())
export const cost = (n: number) =>
  new Intl.NumberFormat(localeCode(), {
    style: 'currency',
    currency: 'USD',
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 2,
    maximumFractionDigits: n > 0 && n < 10000 ? 5 : 2,
  }).format(n / 1e6)
export function stamp(
  time: string | undefined | null,
  zone: string,
  mode: 'full' | 'date' | 'clock' | 'short' | 'day' = 'full',
) {
  if (!time) return '—'
  const date = new Date(time)
  if (!Number.isFinite(date.getTime())) return '—'
  const format: Intl.DateTimeFormatOptions = { timeZone: zone, hourCycle: 'h23' }
  if (mode === 'full' || mode === 'date') format.year = 'numeric'
  if (mode === 'full' || mode === 'date' || mode === 'day') {
    format.month = '2-digit'
    format.day = '2-digit'
  }
  if (mode !== 'date' && mode !== 'day') {
    format.hour = '2-digit'
    format.minute = '2-digit'
    if (mode !== 'short') format.second = '2-digit'
  }
  return date.toLocaleString(localeCode(), format)
}
export function relative(value: string) {
  const seconds = Math.floor((new Date(value).getTime() - Date.now()) / 1000)
  const [unit, factor]: [Intl.RelativeTimeFormatUnit, number] =
    Math.abs(seconds) < 60
      ? ['second', 1]
      : Math.abs(seconds) < 3600
        ? ['minute', 60]
        : Math.abs(seconds) < 86400
          ? ['hour', 3600]
          : ['day', 86400]
  return new Intl.RelativeTimeFormat(localeCode(), { numeric: 'auto' }).format(
    Math.round(seconds / factor),
    unit,
  )
}
export function span(seconds: number) {
  const [unit, amount] =
    seconds % 86400 === 0 && seconds > 0
      ? ['day', seconds / 86400]
      : seconds % 3600 === 0 && seconds > 0
        ? ['hour', seconds / 3600]
        : seconds % 60 === 0 && seconds > 0
          ? ['minute', seconds / 60]
          : ['second', seconds]
  return new Intl.NumberFormat(localeCode(), {
    style: 'unit',
    unit: String(unit),
    unitDisplay: 'short',
  }).format(Number(amount))
}
export default i18n
