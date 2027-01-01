import de from '../src/locales/de.json' with { type: 'json' }
import es from '../src/locales/es.json' with { type: 'json' }
import fr from '../src/locales/fr.json' with { type: 'json' }
import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import en from '../src/locales/en.json' with { type: 'json' }
import zh from '../src/locales/zh.json' with { type: 'json' }
import ja from '../src/locales/ja.json' with { type: 'json' }
import zhHant from '../src/locales/zh-Hant.json' with { type: 'json' }

const demo = process.env.MH_TEST_DEMO!
const live = process.env.MH_TEST_LIVE!
if (!demo || !live) throw Error('Use make e2e. The Go test harness supplies two isolated workspaces.')
const button = (p: Page, name: string) => p.getByRole('button', { name, exact: true })
const dialog = (p: Page) => p.getByRole('dialog').last()
const dialogClick = (p: Page, name: string) =>
  dialog(p).getByRole('button', { name, exact: true }).click()
const issues: string[] = []
test.beforeEach(async ({ page }) => {
  issues.length = 0
  page.on('response', (res) => {
    if (res.status() >= 400) issues.push(new URL(res.url()).pathname + ' ' + res.status())
  })
  page.on('pageerror', (e) => issues.push(e.message))
  page.on('console', (event) => {
    if (event.type() === 'error') issues.push(event.text().slice(0, 120))
  })
})
test.afterEach(() => {
  expect(issues).toEqual([])
})

test('setup, configure a provider, verify routing, send to a local sink and sign in again', async ({
  page,
}) => {
  const email = 'ops@team.example'
  const password = randomUUID()
  await page.goto(live)
  await expect(page.getByRole('heading', { name: en.setup })).toBeVisible()
  await page.locator('input[name=token]').fill(process.env.MH_TEST_TOKEN!)
  await page.locator('input[name=name]').fill('Operator')
  await page.locator('input[name=email]').fill(email)
  await page.locator('input[name=password]').fill(password)
  await button(page, en.createAdmin).click()
  await expect(page.getByText(en.firstTitle)).toBeVisible()
  await page.locator('.tutorial').getByText(en.addDomain).click()
  await dialog(page).getByPlaceholder('example.com').fill('team.example')
  await dialogClick(page, en.addDomain)
  await expect(page.locator('.domain-card h3')).toHaveText('team.example')
  await page.locator('a[href="#/providers"]').click()
  await page.locator('.page-head').getByText(en.addProvider).click()
  const [host, port] = process.env.MH_TEST_SINK!.split(':')
  await page.getByPlaceholder('Amazon SES').fill('Local test')
  await page.getByPlaceholder('smtp.example.com').fill(host)
  await dialog(page).getByLabel(en.port, { exact: true }).fill(port)
  await dialog(page).getByLabel(en.protocol).selectOption('plain')
  await dialogClick(page, en.addProvider)
  await expect(page.locator('.provider-card h2')).toHaveText('Local test')
  await button(page, en.connectionTest).click()
  await expect(page.getByText(/Connected in \d+ ms/)).toBeVisible()
  await page.locator('a[href="#/apps"]').click()
  await button(page, en.addApp).click()
  await page.getByPlaceholder('Storefront').fill('Orders')
  await dialogClick(page, en.addApp)
  await expect(dialog(page).locator('.secret-box')).toHaveCount(3)
  await dialogClick(page, en.done)
  await expect(page.locator('.app-card h2')).toHaveText('Orders')

  await page.locator('a[href="#/routes"]').click()
  await button(page, en.newRule).click()
  await dialog(page).getByLabel(en.ruleName).fill('Transactional')
  await dialog(page)
    .getByRole('combobox', { name: en.app, exact: true })
    .selectOption({ label: 'Orders' })
  await dialog(page).getByRole('checkbox').check()
  await dialogClick(page, en.saveDraft)
  await page.locator('a[href="#/home"]').click()
  await expect(page.locator('h1')).toHaveText(en.home)
  await page.locator('a[href="#/routes"]').click()
  await expect(page.locator('.rule-left h3').first()).toHaveText('Transactional')
  await button(page, en.preview).click()
  await expect(page.locator('.route-verdict.selected')).toContainText('Local test')
  await button(page, en.publish).click()
  await expect(dialog(page).locator('.impact')).toContainText('team.example')
  await dialogClick(page, en.publish)
  await expect(page.getByText('Version 2 published')).toBeVisible()
  await button(page, en.history).click()
  await dialogClick(page, en.rollback)
  await dialogClick(page, en.confirm)
  await expect(page.getByText('Version 3 published')).toBeVisible()

  await page.locator('a[href="#/home"]').click()
  await page.locator('.page-head').getByText(en.testSend).click()
  await page.locator('input[name=to]').fill('local@sink.example')
  await dialogClick(page, en.send)
  await expect(dialog(page)).toContainText(en.testSubmitted)
  const queued = await dialog(page).locator('.mono').innerText()
  await dialogClick(page, en.viewTrace)
  await expect(page.locator('tbody tr')).toHaveCount(1)
  await expect(page.locator('tbody .badge')).toHaveText(en.accepted)
  await page.locator('tbody .recipient button').click()
  await expect(dialog(page)).toContainText(queued)
  await expect(dialog(page).locator('.timeline')).toContainText('SMTP 250')
  await dialog(page).locator('.quota-history summary').click()
  await expect(dialog(page).locator('.quota-history dl')).toContainText('0 / 8')
  const download = page.waitForEvent('download')
  await dialog(page).getByRole('link', { name: en.download }).click()
  expect((await download).suggestedFilename()).toContain(queued)
  await page.keyboard.press('Escape')
  await page.keyboard.press('Control+k')
  await dialog(page).getByRole('textbox').fill(queued)
  await page.keyboard.press('Enter')
  await expect(page.locator('.mail-table tbody tr')).toHaveCount(1)
  await button(page, en.accountMenu).click()
  await page.getByRole('menuitem', { name: en.signout }).click()
  await expect(page.getByText(en.welcome)).toBeVisible()
  await page.locator('input[name=email]').fill(email)
  await page.locator('input[name=password]').fill(password)
  await button(page, en.login).click()
  await expect(page.locator('.stat-value').first()).toHaveText('1')
})

test('changing language and theme survives reload, preview stays read-only', async ({ page }) => {
  await page.goto(demo)
  await button(page, en.locale).click()
  await page.getByRole('menuitem', { name: '日本語' }).click()
  await expect(page.locator('h1')).toHaveText(ja.home)
  await button(page, ja.theme).click()
  await page.getByRole('menuitem', { name: ja.dark }).click()
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('h1')).toHaveText(ja.home)
  await button(page, ja.locale).click()
  await page.getByRole('menuitem', { name: '简体中文' }).click()
  await page.locator('a[href="#/routes"]').click()
  await button(page, zh.preview).click()
  const scenario = page.locator('.sim-form select').last()
  await expect(page.locator('.route-verdict.selected')).toBeVisible()
  await scenario.selectOption('busy')
  await expect(page.locator('.route-verdict.waiting')).toBeVisible()
  await scenario.selectOption('timeout')
  await expect(page.locator('.route-verdict.unknown')).toBeVisible()
  await scenario.selectOption('outage')
  await expect(page.locator('.map-provider.circuit_open')).toHaveCount(1)
  await expect(page.locator('.map-provider.selected')).toHaveCount(1)
  await page.setViewportSize({ width: 390, height: 844 })
  await button(page, zh.nav).click()
  await page.locator('.mobile-nav a[href="#/messages"]').click()
  await expect(page.locator('.mail-table .recipient button').first()).toBeVisible()
  await page.locator('.mail-table .recipient button').first().click()
  await expect(dialog(page).locator('.timeline')).toBeVisible()
})

test('a queue action can be reviewed and dismissed without changing the message', async ({ page }) => {
  await page.goto(demo + '/#/queue?status=waiting')
  await page.getByRole('combobox', { name: en.reason, exact: true }).selectOption('concurrency')
  const row = page.locator('.mail-table tbody tr').first()
  await row.getByRole('checkbox').check()
  await button(page, en.cancelTask).click()
  await expect(dialog(page).locator('.action-preview')).toContainText('1 eligible, 0 skipped')
  await dialogClick(page, en.cancel)
  await expect(row.locator('.badge')).toHaveText(en.waiting)
  await expect(row.getByRole('checkbox')).toBeChecked()
})

for (const [width, locale, catalog] of [
  [320, 'zh', zh],
  [390, 'en', en],
  [320, 'de', de],
  [360, 'es', es],
  [393, 'fr', fr],
  [1280, 'de', de],
  [768, 'ja', ja],
  [1024, 'en', en],
  [1440, 'zh-Hant', zhHant],
  [1440, 'zh', zh],
] as const) {
  test(
    'no page overflow or untranslated page headings at ' + width + 'px / ' + locale,
    async ({ page }) => {
      await page.setViewportSize({ width, height: 860 })
      await page.addInitScript((code) => localStorage.setItem('mh-lang', code), locale)
      await page.goto(demo)
      const failed: string[] = []
      const routes = [
        'home',
        'messages',
        'queue',
        'usage',
        'providers',
        'routes',
        'apps',
        'domains',
        'suppressions',
        'alerts',
        'team',
        'settings',
        'docs',
        'account',
      ] as const
      for (const route of routes) {
        await page.evaluate((r) => {
          location.hash = '#/' + r
        }, route)
        await expect(page.locator('main h1')).toHaveText(catalog[route])
        await expect(page.locator('.loading')).toHaveCount(0)
        const over = await page.evaluate(async () => {
          await document.fonts.ready
          return document.documentElement.scrollWidth - window.innerWidth
        })
        if (over > 1) failed.push(route + ' +' + over + 'px')
        await expect(page.locator('main')).not.toContainText(catalog.loadFail)
      }
      expect(failed).toEqual([])
    },
  )
}

test('a disconnected event stream keeps the last data and reconnects', async ({ page }) => {
  let restore = false
  await page.route('**/api/stream', async (route) => {
    if (restore) return route.continue()
    // End just the event stream while ordinary HTTP requests still work.
    await route.fulfill({ contentType: 'text/event-stream', body: 'retry: 1000\n\n' })
  })
  await page.goto(demo)
  await expect(page.locator('.connection')).toHaveText(en.offline)
  await expect(page.locator('.plot')).toBeVisible()
  const count = await page.locator('.stat-value').first().innerText()
  expect(count).not.toEqual('0')
  restore = true
  await expect(page.locator('.connection')).toHaveText(en.demo)
  await expect(page.locator('.stat-value').first()).toHaveText(count)
})

test('blocked preference storage still allows on-demand language switching', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, 'localStorage', {
      get() {
        throw new DOMException('Private storage disabled', 'SecurityError')
      },
    })
  })
  const bundles = new Set<string>()
  page.on('request', (req) => {
    const language = /\/assets\/(de|es|fr|ja|zh|zh-Hant)-[^/]+\.js/.exec(req.url())?.[1]
    if (language) bundles.add(language)
  })
  await page.goto(demo)
  await expect(page.locator('h1')).toHaveText(en.home)
  expect([...bundles]).toEqual([])
  await button(page, en.locale).click()
  await page.getByRole('menuitem', { name: 'Français' }).click()
  await expect(page.locator('h1')).toHaveText(fr.home)
  await expect(page.locator('html')).toHaveAttribute('lang', 'fr-FR')
  expect([...bundles]).toEqual(['fr'])
  await button(page, fr.theme).click()
  await page.getByRole('menuitem', { name: fr.dark }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
})
