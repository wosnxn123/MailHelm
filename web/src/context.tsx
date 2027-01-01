import { readPreference, savePreference } from './preferences'
import { createContext, useContext, useState, useEffect, useCallback } from 'react'
import type { User, Workspace, Route } from './types'

export type Theme = 'auto' | 'light' | 'dark'
export function useAppearance() {
  const [theme, setTheme] = useState<Theme>(() => (readPreference('mh-theme') || 'auto') as Theme)
  const [dark, setDark] = useState(false)
  useEffect(() => {
    const mq = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const isDark = theme === 'dark' || (theme === 'auto' && mq.matches)
      setDark(isDark)
      document.documentElement.dataset.theme = isDark ? 'dark' : 'light'
      savePreference('mh-theme', theme)
    }
    apply()
    mq.addEventListener('change', apply)
    return () => mq.removeEventListener('change', apply)
  }, [theme])
  return { theme, setTheme, dark }
}
export type Location = { page: Route; query: URLSearchParams }
type Params = Record<string, string | number | undefined>
export function navigate(page: Route, params: Params = {}, replace = false) {
  const search = new URLSearchParams()
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== '') search.set(k, String(v))
  })
  const hash = '#/' + page + (search.size ? '?' + search.toString() : '')
  if (replace) {
    window.history.replaceState(null, '', hash)
    window.dispatchEvent(new Event('hashchange'))
  } else location.hash = hash
}
function current(): Location {
  const [path, query] = location.hash.replace(/^#\/?/, '').split('?')
  return { page: (path || 'home') as Route, query: new URLSearchParams(query) }
}
export function useLocation() {
  const [view, update] = useState(current)
  useEffect(() => {
    const onHash = () => update(current())
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])
  const patch = useCallback(
    (params: Params, replace = false) =>
      navigate(view.page, { ...Object.fromEntries(view.query.entries()), ...params }, replace),
    [view],
  )
  return { ...view, patch }
}
export type WorkspaceContext = {
  user: User
  data: Workspace
  demo: boolean
  version: string
  isAdmin: boolean
  canEdit: boolean
  zone: string
  showTest: () => void
  showTrace: (id: string) => void
  connected: boolean
  appearance: ReturnType<typeof useAppearance>
} & ReturnType<typeof useLocation>
export const WorkspaceProvider = createContext<WorkspaceContext | null>(null)
export function useWorkspace() {
  const ctx = useContext(WorkspaceProvider)
  if (!ctx) throw Error('Workspace unavailable')
  return ctx
}
