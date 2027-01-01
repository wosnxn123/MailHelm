// Storage may be disabled by browser policy. The console still works in-memory.
export function readPreference(key: string) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

export function savePreference(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // A blocked or full store should not interrupt an active session.
  }
}

export const langs = {
  zh: '简体中文',
  'zh-Hant': '繁體中文',
  en: 'English',
  ja: '日本語',
  de: 'Deutsch',
  es: 'Español',
  fr: 'Français',
} as const
export type Lang = keyof typeof langs
export const supported = (code: string): code is Lang => Object.hasOwn(langs, code)

export function preferredLanguage(saved: string | null, browser: readonly string[]): Lang {
  if (saved && supported(saved)) return saved
  for (const tag of browser) {
    const [code, ...variants] = tag.toLowerCase().split('-')
    if (
      code === 'zh' &&
      !variants.includes('hans') &&
      variants.some((part) => ['hant', 'tw', 'hk', 'mo'].includes(part))
    ) {
      return 'zh-Hant'
    }
    if (supported(code)) return code
  }
  return 'en'
}
