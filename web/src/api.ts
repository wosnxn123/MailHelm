import { QueryClient, useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { tx } from './locales'
export class Problem extends Error {
  constructor(
    public code: string,
    public status = 0,
  ) {
    super(code)
  }
}
export async function request<T>(path: string, data?: unknown, signal?: AbortSignal): Promise<T> {
  const controller = AbortSignal.timeout(30000)
  const response = await fetch('/api/' + path, {
    method: data === undefined ? 'GET' : 'POST',
    credentials: 'same-origin',
    signal: signal ? AbortSignal.any([signal, controller]) : controller,
    headers: { 'X-MailHelm': 'console', 'Content-Type': 'application/json' },
    body: data === undefined ? undefined : JSON.stringify(data),
  })
  const result = await response.json().catch(() => null)
  if (!response.ok) {
    if (response.status === 401 && path !== 'login') window.dispatchEvent(new Event('mh-session-ended'))
    throw new Problem(result?.error || 'internal', response.status)
  }
  if (result === null) throw new Problem('internal')
  return result as T
}
export const client = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10000,
      retry: (count, e) => count < 1 && (!(e instanceof Problem) || e.status >= 500),
      refetchOnWindowFocus: true,
    },
    mutations: { retry: false },
  },
})
export function useData<T>(path: string, opts: { enabled?: boolean; interval?: number } = {}) {
  return useQuery<T>({
    queryKey: [path],
    queryFn: ({ signal }) => request<T>(path, undefined, signal),
    enabled: opts.enabled,
    refetchInterval: opts.interval ?? false,
  })
}
export function refresh() {
  return client.invalidateQueries({
    predicate: (q) =>
      q.queryKey[0] !== 'session' && q.queryKey[0] !== 'impact' && q.queryKey[0] !== 'action-preview',
  })
}
export function errorText(error: unknown) {
  return error instanceof Problem ? tx('err_' + error.code, {}, 'err_internal') : tx('err_network')
}
export function useAction() {
  return useMutation({
    mutationFn: ({ path, data }: { path: string; data?: unknown; quiet?: boolean }) =>
      request<Record<string, unknown>>(path, data ?? {}),
    onError: (error) => toast.error(errorText(error)),
    onSuccess: (_, vars) => {
      if (!vars.quiet) toast.success(tx('saved'))
      void refresh()
    },
  })
}
export async function copyText(value: string) {
  try {
    if (navigator.clipboard) await navigator.clipboard.writeText(value)
    else {
      const el = document.createElement('textarea')
      el.value = value
      document.body.appendChild(el)
      try {
        el.select()
        if (!document.execCommand('copy')) throw Error()
      } finally {
        el.remove()
      }
    }
    toast.success(tx('copied'))
    return true
  } catch {
    toast.error(tx('copyFailed'))
    return false
  }
}
