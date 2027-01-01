import { readPreference, savePreference } from './preferences'
import {
  StrictMode,
  lazy,
  Suspense,
  Component,
  type ReactNode,
  useState,
  useEffect,
  useRef,
  useCallback,
  type FormEvent,
} from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import * as Tooltip from '@radix-ui/react-tooltip'
import * as Dialog from '@radix-ui/react-dialog'
import { Toaster, toast } from 'sonner'
import {
  Activity,
  ArrowRight,
  Bell,
  BookOpen,
  Boxes,
  ChevronDown,
  ChevronsUpDown,
  CircleHelp,
  Command,
  Earth,
  ExternalLink,
  Eye,
  EyeOff,
  FlaskConical,
  Globe2,
  Inbox,
  LayoutDashboard,
  LogOut,
  Mail,
  Menu,
  Monitor,
  Moon,
  PanelLeft,
  PanelLeftOpen,
  Route as RouteIcon,
  Search,
  Server,
  Settings2,
  ShieldBan,
  Sun,
  UserRound,
  Users,
  Wallet,
  X,
  type LucideIcon,
} from 'lucide-react'
import { client, request, refresh, useData, errorText, Problem } from './api'
import { changeLanguage, lang, langs, useText } from './locales'
import {
  navigate,
  useAppearance,
  useLocation,
  useWorkspace,
  WorkspaceProvider,
  type Theme,
} from './context'
import type { RouteDraft } from './pages/Routing'
import type { Session, Route, Workspace, User } from './types'
import {
  Brand,
  Button,
  Dropdown,
  ErrorBox,
  IconButton,
  Input,
  Loading,
  Modal,
  Notice,
} from './components/ui'
import { Home, TestMessage, Usage } from './pages/Home'
import { Messages, Trace } from './pages/Messages'
import './styles.css'

class PageBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  render() {
    if (this.state.failed)
      return <ErrorBox error={new Error('page')} retry={() => window.location.reload()} />
    return this.props.children
  }
}
const Providers = lazy(() => import('./pages/Resources').then((m) => ({ default: m.Providers })))
const Apps = lazy(() => import('./pages/Resources').then((m) => ({ default: m.Apps })))
const Domains = lazy(() => import('./pages/Resources').then((m) => ({ default: m.Domains })))
const Routing = lazy(() => import('./pages/Routing').then((m) => ({ default: m.Routing })))
const Settings = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Settings })))
const Members = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Members })))
const Account = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Account })))
const Suppressions = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Suppressions })))
const Alerts = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Alerts })))
const Docs = lazy(() => import('./pages/Manage').then((m) => ({ default: m.Docs })))

const groups: { title: string; items: [Route, LucideIcon][] }[] = [
  {
    title: 'delivery',
    items: [
      ['home', LayoutDashboard],
      ['messages', Mail],
      ['queue', Inbox],
      ['usage', Wallet],
    ],
  },
  {
    title: 'manage',
    items: [
      ['providers', Server],
      ['routes', RouteIcon],
      ['apps', Boxes],
      ['domains', Globe2],
      ['suppressions', ShieldBan],
    ],
  },
  {
    title: 'system',
    items: [
      ['alerts', Bell],
      ['team', Users],
      ['settings', Settings2],
    ],
  },
]
const icons = new Map<Route, LucideIcon>([
  ...groups.flatMap((g) => g.items),
  ['docs', BookOpen],
  ['account', UserRound],
])
function permitted(page: Route, user: User) {
  if (page === 'team') return user.role === 'admin'
  if (page === 'suppressions') return user.role !== 'viewer'
  return icons.has(page)
}
function LanguageMenu({ compact = false }: { compact?: boolean }) {
  const t = useText()
  return (
    <Dropdown
      trigger={
        <button className="language" aria-label={t('locale')} title={t('locale')}>
          <Earth />
          {!compact && <span>{langs[lang()]}</span>}
          <ChevronDown />
        </button>
      }
      options={Object.entries(langs).map(([key, name]) => ({
        title: name,
        checked: key === lang(),
        onSelect: () => void changeLanguage(key),
      }))}
    />
  )
}
function ThemeMenu({ theme, setTheme, dark }: ReturnType<typeof useAppearance>) {
  const t = useText()
  const choices: [Theme, LucideIcon][] = [
    ['light', Sun],
    ['dark', Moon],
    ['auto', Monitor],
  ]
  const Icon = dark ? Moon : Sun
  return (
    <Dropdown
      trigger={
        <button className="icon-btn theme-btn" aria-label={t('theme')} title={t('theme')}>
          <Icon />
        </button>
      }
      options={choices.map(([id, icon]) => ({
        title: t(id),
        icon,
        checked: theme === id,
        onSelect: () => setTheme(id),
      }))}
    />
  )
}
function Login({ setup, appearance }: { setup: boolean; appearance: ReturnType<typeof useAppearance> }) {
  const t = useText()
  const [pending, setPending] = useState(false)
  const [mfa, setMfa] = useState(false)
  const [error, setError] = useState('')
  const [visible, setVisible] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setPending(true)
    setError('')
    try {
      const body = Object.fromEntries(new FormData(e.currentTarget))
      await request(setup ? 'setup' : 'login', body)
      await client.invalidateQueries({ queryKey: ['session'] })
    } catch (err) {
      if (err instanceof Problem && err.code === 'totp_required') {
        setMfa(true)
      } else setError(errorText(err))
    } finally {
      setPending(false)
    }
  }
  return (
    <div className="auth">
      <aside className="auth-aside">
        <Brand />
        <div className="auth-story">
          <div className="mini-label">
            <Activity /> {t('sessionNote')}
          </div>
          <h1>{t('loginHero')}</h1>
          <p>{t('loginDescription')}</p>
        </div>
        <svg
          className="ocean"
          viewBox="0 0 760 530"
          fill="none"
          preserveAspectRatio="xMidYMax slice"
          aria-hidden="true"
        >
          <defs>
            <linearGradient id="sail" x2=".9" y2="1">
              <stop stopColor="white" />
              <stop offset="1" stopColor="#C0D8FF" />
            </linearGradient>
            <linearGradient id="sky" x2="0" y2="1">
              <stop stopColor="#e2efff" stopOpacity=".9" />
              <stop offset="1" stopColor="#c6e4ff" stopOpacity=".3" />
            </linearGradient>
          </defs>
          <circle cx="413" cy="301" r="196" fill="url(#sky)" opacity=".27" />
          {[248, 302, 350].map((r) => (
            <circle
              key={r}
              cx="413"
              cy="301"
              r={r}
              stroke="white"
              strokeOpacity=".18"
              strokeDasharray={r === 302 ? '4 7' : undefined}
            />
          ))}
          <path d="M-20 404C161 234 353 484 779 246V550H-20Z" fill="#93c0ff" opacity=".5" />
          <path d="m295 311 151-173-44 173Z" fill="url(#sail)" />
          <path d="m425 311 34-136 74 136Z" fill="#b7d1ff" />
          <path d="M283 331h266l-58 48H337Z" fill="#1b3da7" />
          <path d="M-25 336C223 243 395 478 785 333V560H-25Z" fill="#2b56db" />
          <path d="M-25 421C190 509 532 257 790 418V555H-25Z" fill="#193dad" />
          {Array.from({ length: 12 }, (_, i) => (
            <path
              key={i}
              d={`M-20 ${400 + i * 15} C230 ${498 + i * 10} 552 ${248 + i * 21} 780 ${410 + i * 15}`}
              stroke="#83bfff"
              opacity=".3"
            />
          ))}
          <path
            d="m159 214 13-4 8 9m-54-32 17-2 9 12m362-73 10-5 12 3"
            stroke="white"
            strokeWidth="3"
            strokeLinecap="round"
          />
        </svg>
        <span className="auth-version">MailHelm · v1.0</span>
      </aside>
      <section className="auth-main">
        <div className="auth-tools">
          <span>
            <Brand />
          </span>
          <LanguageMenu />
          <ThemeMenu {...appearance} />
        </div>
        <div className="login-form">
          <h2>{t(setup ? 'setup' : 'welcome')}</h2>
          <p>{t(setup ? 'setupNote' : 'signinNote')}</p>
          <form className="stack" onSubmit={submit}>
            {setup && (
              <>
                <Input
                  label={t('setupToken')}
                  required
                  name="token"
                  type="password"
                  autoComplete="off"
                  hint={t('tokenHint')}
                />
                <Input
                  label={t('displayName')}
                  required
                  maxLength={80}
                  name="name"
                  autoComplete="name"
                />
              </>
            )}
            <Input
              label={t('email')}
              required
              autoComplete="email"
              name="email"
              type="email"
              placeholder="admin@example.com"
            />
            <div className="password-entry">
              <Input
                label={t('password')}
                autoComplete={setup ? 'new-password' : 'current-password'}
                type={visible ? 'text' : 'password'}
                minLength={setup ? 12 : 1}
                maxLength={72}
                required
                name="password"
                hint={setup ? t('passwordHint') : undefined}
              />
              <IconButton
                label={t('password')}
                aria-pressed={visible}
                icon={visible ? EyeOff : Eye}
                onClick={() => setVisible(!visible)}
              />
            </div>
            {mfa && (
              <Input
                label={t('otp')}
                autoFocus
                autoComplete="one-time-code"
                name="code"
                inputMode="numeric"
                pattern="[0-9]{6}"
                required
                maxLength={6}
              />
            )}
            {error && <Notice tone="red">{error}</Notice>}
            <Button pending={pending} kind="primary" type="submit">
              {t(setup ? 'createAdmin' : 'login')}
              <ArrowRight />
            </Button>
          </form>
        </div>
      </section>
    </div>
  )
}

function QuickFind({ close }: { close: () => void }) {
  const { user } = useWorkspace()
  const [search, setSearch] = useState('')
  const t = useText()
  const destinations = [...icons.entries()].filter(
    ([id]) => permitted(id, user) && t(id).toLowerCase().includes(search.toLowerCase()),
  )
  function go(to: Route, q?: string) {
    close()
    navigate(to, { q })
  }
  return (
    <Modal title={t('search')} className="quick-find" onClose={close}>
      <label className="search-box big">
        <Search />
        <input
          autoFocus
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault()
              go('messages', search)
            }
          }}
          placeholder={t('searchPrompt')}
          aria-label={t('search')}
        />
      </label>
      {search.trim() && (
        <button className="quick-result" onClick={() => go('messages', search)}>
          <Mail />
          {t('lookup')}
          <span>{search}</span>
          <ArrowRight />
        </button>
      )}
      {!!destinations.length && <div className="sub">{t('findPage')}</div>}
      <div className="quick-list">
        {destinations.map(([id, Icon]) => (
          <button key={id} className="quick-result" onClick={() => go(id)}>
            <Icon />
            {t(id)}
            <ArrowRight />
          </button>
        ))}
      </div>
    </Modal>
  )
}
function Sidebar({
  compact,
  collapse,
  close,
}: {
  compact: boolean
  collapse?: () => void
  close?: () => void
}) {
  const t = useText()
  const { data, page, user, demo, version } = useWorkspace()
  const initials = user.name.slice(0, 1).toUpperCase()
  const go = (p: Route) => {
    navigate(p)
    close?.()
  }
  return (
    <aside className="sidebar">
      <div className="side-logo">
        <button onClick={() => go('home')} aria-label="MailHelm">
          <Brand icon={compact} />
        </button>
        {close && <IconButton label={t('close')} icon={X} onClick={close} />}
      </div>
      <button className="workspace-switch" onClick={() => go('settings')} title={data.settings.name}>
        <span className="org-symbol">{demo ? <FlaskConical /> : <Boxes />}</span>
        <span>
          <strong>{data.settings.name}</strong>
          <small>{t(demo ? 'demo' : 'workspace')}</small>
        </span>
        <ChevronsUpDown />
      </button>
      <nav aria-label={t('nav')}>
        {groups.map(({ title, items }) => (
          <section key={title}>
            <div className="group-title">{t(title)}</div>
            {items
              .filter(([id]) => permitted(id, user))
              .map(([id, Icon]) => (
                <a
                  href={'#/' + id}
                  key={id}
                  className="nav-item"
                  title={t(id)}
                  aria-current={id === page ? 'page' : undefined}
                  onClick={close}
                >
                  <Icon />
                  <span>{t(id)}</span>
                  {id === 'alerts' && data.alerts > 0 ? (
                    <b className="counter alert-count">{data.alerts}</b>
                  ) : id === 'queue' && data.queue > 0 ? (
                    <b className="counter">{data.queue}</b>
                  ) : null}
                </a>
              ))}
          </section>
        ))}
      </nav>
      <div className="side-tail">
        <a
          className="nav-item docs-link"
          aria-current={page === 'docs' ? 'page' : undefined}
          title={t('docs')}
          onClick={close}
          href="#/docs"
        >
          <BookOpen />
          <span>{t('docs')}</span>
          <ExternalLink />
        </a>
        <div className="side-account">
          <Dropdown
            side="top"
            align="start"
            trigger={
              <button className="user-trigger" aria-label={t('accountMenu')}>
                <span className="avatar">{initials}</span>
                <span>
                  <strong>{user.name}</strong>
                  <small>{t(user.role)}</small>
                </span>
                <ChevronsUpDown />
              </button>
            }
            options={[
              { title: t('account'), icon: UserRound, onSelect: () => go('account') },
              { title: t('settings'), icon: Settings2, onSelect: () => go('settings') },
              ...(!demo
                ? [
                    {
                      title: t('signout'),
                      icon: LogOut,
                      separator: true,
                      onSelect: () => void signOut(),
                    },
                  ]
                : []),
            ]}
          />
          {collapse && !compact && (
            <IconButton label={t('toggleNav')} icon={PanelLeft} onClick={collapse} />
          )}
        </div>
        <span className="sr">v{version}</span>
      </div>
    </aside>
  )
}
async function signOut() {
  try {
    await request('logout', {})
    window.dispatchEvent(new Event('mh-session-ended'))
  } catch (e) {
    toast.error(errorText(e))
  }
}
function WorkspaceShell({
  session,
  user,
  appearance,
}: {
  session: Session
  user: User
  appearance: ReturnType<typeof useAppearance>
}) {
  const t = useText(),
    location = useLocation()
  const [collapsed, setCollapsed] = useState(readPreference('mh-sidebar') === '1')
  const [mobile, openMobile] = useState(false)
  const [search, openSearch] = useState(false)
  const [test, openTest] = useState(false)
  const [draft, setDraft] = useState<RouteDraft>()
  useEffect(() => {
    if (!draft) return
    function stop(e: BeforeUnloadEvent) {
      e.preventDefault()
      e.returnValue = true
    }
    window.addEventListener('beforeunload', stop)
    return () => window.removeEventListener('beforeunload', stop)
  }, [draft])
  const [connected, setConnected] = useState(true)
  const { data, error, refetch } = useData<Workspace>('state', { interval: connected ? 45000 : 15000 })
  const trace = location.query.get('trace')
  const { page } = location
  useEffect(() => {
    if (!permitted(page, user)) navigate('home', {}, true)
  }, [page, user])
  useEffect(() => {
    document.title = t(page) + ' · MailHelm'
    window.scrollTo(0, 0)
  }, [page, t, lang()])
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        if (!document.querySelector('[role=dialog]')) openSearch(true)
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => {
    const stream = new EventSource('/api/stream')
    stream.onopen = () => setConnected(true)
    stream.onerror = () => {
      setConnected(false)
      void client.invalidateQueries({ queryKey: ['session'] })
    }
    stream.onmessage = () => {
      if (!pending.current)
        pending.current = setTimeout(() => {
          pending.current = undefined
          void refresh()
        }, 1200)
    }
    return () => {
      stream.close()
      clearTimeout(pending.current)
      pending.current = undefined
    }
  }, [])
  const toggle = useCallback(() => {
    savePreference('mh-sidebar', collapsed ? '0' : '1')
    setCollapsed(!collapsed)
  }, [collapsed])
  if (!data)
    return (
      <div className="bootstrap">
        <Brand />
        {error ? <ErrorBox error={error} retry={refetch} /> : <Loading />}
      </div>
    )
  const pages = {
    home: <Home />,
    messages: <Messages key="messages" />,
    queue: <Messages key="queue" queue />,
    usage: <Usage />,
    providers: <Providers />,
    domains: <Domains />,
    apps: <Apps />,
    routes: <Routing draft={draft} setDraft={setDraft} />,
    settings: <Settings />,
    account: <Account />,
    team: <Members />,
    alerts: <Alerts />,
    suppressions: <Suppressions />,
    docs: <Docs />,
  }
  return (
    <WorkspaceProvider.Provider
      value={{
        data,
        user,
        demo: session.demo,
        version: session.version,
        isAdmin: user.role === 'admin',
        canEdit: user.role !== 'viewer',
        zone: data.settings.timezone,
        appearance,
        connected,
        showTest: () => openTest(true),
        showTrace: (id) => location.patch({ trace: id }),
        ...location,
      }}
    >
      <div className={`workspace ${collapsed ? 'collapsed' : ''}`}>
        <Sidebar compact={collapsed} collapse={toggle} />
        <Dialog.Root open={mobile} onOpenChange={openMobile}>
          <Dialog.Portal>
            <Dialog.Overlay className="overlay" />
            <Dialog.Content className="mobile-nav" aria-describedby={undefined}>
              <Dialog.Title className="sr">{t('nav')}</Dialog.Title>
              <Sidebar compact={false} close={() => openMobile(false)} />
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <div className="stage">
          <header className="topbar">
            <IconButton
              icon={Menu}
              label={t('nav')}
              className="mobile-toggle"
              onClick={() => openMobile(true)}
            />
            <span className="mobile-brand">
              <Brand />
            </span>
            {collapsed && (
              <IconButton
                icon={PanelLeftOpen}
                label={t('toggleNav')}
                className="expand"
                onClick={toggle}
              />
            )}
            <button
              className="search-trigger"
              onClick={() => openSearch(true)}
              aria-label={t('openSearch')}
            >
              <Search />
              <span>{t('searchPrompt')}</span>
              <kbd>
                <Command /> K
              </kbd>
            </button>
            <div className="actions toolbar-end">
              <span
                className={'connection ' + (!connected ? 'disconnected' : '')}
                title={t(connected ? (session.demo ? 'demoDetail' : 'live') : 'offlineNote')}
              >
                <i />
                {t(connected ? (session.demo ? 'demo' : 'started') : 'offline')}
              </span>
              <span className="bar-divider" />
              <LanguageMenu />
              <ThemeMenu {...appearance} />
              <IconButton
                label={t('help')}
                icon={CircleHelp}
                className="help-btn"
                onClick={() => navigate('docs')}
              />
              <button
                aria-label={t('alerts')}
                className="icon-btn bell"
                onClick={() => navigate('alerts')}
              >
                <Bell />
                {data.alerts > 0 && <i />}
              </button>
            </div>
          </header>
          <main className="content" key={page}>
            {error && <Notice tone="amber">{t('offlineNote')}</Notice>}
            <PageBoundary>
              <Suspense fallback={<Loading rows={6} />}>{permitted(page, user) && pages[page]}</Suspense>
            </PageBoundary>
          </main>
        </div>
      </div>
      {search && <QuickFind close={() => openSearch(false)} />}
      {test && <TestMessage onClose={() => openTest(false)} />}
      {trace && (
        <Trace id={trace} key={trace} onClose={() => location.patch({ trace: undefined }, true)} />
      )}
    </WorkspaceProvider.Provider>
  )
}
function App() {
  const session = useData<Session>('session', { interval: 60000 }),
    appearance = useAppearance()
  const reset = useCallback(() => {
    client.clear()
    history.replaceState(null, '', '#/home')
    window.location.reload()
  }, [])
  useEffect(() => {
    window.addEventListener('mh-session-ended', reset)
    return () => window.removeEventListener('mh-session-ended', reset)
  }, [reset])
  const account = session.data
  const identity = account?.user ? account.user.id + '/' + account.user.role : ''
  const previous = useRef(identity)
  useEffect(() => {
    if (previous.current && previous.current !== identity) reset()
    previous.current = identity
  }, [identity, reset])
  return (
    <Tooltip.Provider delayDuration={300}>
      {account?.user ? (
        <WorkspaceShell session={account} user={account.user} appearance={appearance} />
      ) : account ? (
        <Login setup={account.setup} appearance={appearance} />
      ) : (
        <div className="bootstrap">
          <Brand />
          {session.isError ? <ErrorBox error={session.error} retry={session.refetch} /> : <Loading />}
        </div>
      )}
      <Toaster
        position="top-center"
        theme={appearance.dark ? 'dark' : 'light'}
        richColors
        closeButton
        toastOptions={{ duration: 3200 }}
      />
    </Tooltip.Provider>
  )
}
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)
