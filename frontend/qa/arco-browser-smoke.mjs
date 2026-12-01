// Run against a Vite build. PLAYWRIGHT_CORE_PATH can point to an existing
// playwright-core installation's index.mjs. CHROME_BIN is optional.
import assert from 'node:assert/strict'
import { readFile, mkdir, stat } from 'node:fs/promises'
import { createServer } from 'node:http'
import { join, resolve, extname, sep } from 'node:path'
import { pathToFileURL } from 'node:url'

const [, , buildDirectory, screenshotDirectory] = process.argv
assert(buildDirectory, 'Usage: node qa/arco-browser-smoke.mjs <vite-build-dir> [screenshot-dir]')
const root = resolve(buildDirectory)
const index = await readFile(join(root, 'index.html'))
const playwrightPath = process.env.PLAYWRIGHT_CORE_PATH
const { chromium } = await import(playwrightPath ? pathToFileURL(resolve(playwrightPath)).href : 'playwright-core')
const mimeTypes = {
  '.css': 'text/css', '.js': 'text/javascript', '.json': 'application/json',
  '.svg': 'image/svg+xml', '.png': 'image/png', '.webp': 'image/webp',
  '.woff': 'font/woff', '.woff2': 'font/woff2'
}
const server = createServer(async (request, response) => {
  const pathname = decodeURIComponent(new URL(request.url, 'http://127.0.0.1').pathname)
  const file = resolve(root, `.${pathname}`)
  if (file.startsWith(`${root}${sep}`) && (await stat(file).catch(() => null))?.isFile()) {
    response.setHeader('Content-Type', mimeTypes[extname(file)] ?? 'application/octet-stream')
    response.end(await readFile(file))
  } else if (!extname(pathname)) {
    response.setHeader('Content-Type', 'text/html')
    response.end(index)
  } else {
    response.writeHead(404).end()
  }
})
await new Promise((done) => server.listen(0, '127.0.0.1', done))
const origin = `http://127.0.0.1:${server.address().port}`
const now = '2026-01-01T12:00:00Z'
const order = {
  id: 101, user_id: 51, amount: 10, pay_amount: 10, currency: 'USD', fee_rate: 0,
  payment_type: 'stripe', provider_instance_id: '1', out_trade_no: 'arco-order-101',
  status: 'COMPLETED', order_type: 'balance', created_at: now, expires_at: now, refund_amount: 0
}
const dispute = {
  id: 9, provider_instance_id: 1, stripe_dispute_id: 'dp_arco_9', order_id: order.id,
  charge_id: 'ch_arco_9', payment_intent_id: 'pi_arco_9', user_id: 51,
  status: 'needs_response', match_status: 'matched', restricted: true,
  amount: 1000, amount_major: 10, currency: 'usd', reason: 'fraudulent',
  alert_status: 'sent', last_event_at: now, updated_at: now
}
const stripeEvent = {
  id: 1, stripe_event_id: 'evt_arco_dispute', event_type: 'charge.dispute.created',
  status: dispute.status, event_at: now, received_at: now, applied: true
}
const exception = {
  id: 5, provider_instance_id: 1, stripe_account: '', livemode: false,
  stripe_event_id: 'evt_arco_exception', payment_intent_id: 'pi_arco_expired', charge_id: '',
  order_id: order.id, expected_order_ref: order.out_trade_no, amount: 10, currency: 'USD',
  reason: 'payment_after_expiry', event_at: now, created_at: now
}
const quote = { credit_amount: 5, pay_amount: 5, currency: 'USD' }
const marketFixture = { description: '', groups: [{
  id: 91, name: 'QA Mixed Group', platform: 'composite', rate_multiplier: 2,
  image_rate_independent: true, image_rate_multiplier: 0.25,
  models: [
    { name: 'gpt-qa-chat', platform: 'openai', pricing: { billing_mode: 'token', input_price: 1e-6, output_price: 2e-6, cache_read_price: 0, intervals: [] }, official_pricing: null },
    { name: 'gemini-qa-image', platform: 'gemini', pricing: { billing_mode: 'image', per_request_price: 0.04, intervals: [] }, official_pricing: null },
  ],
}] }
const qaAccount = {
  id: 65, name: 'QA Account Row', platform: 'openai', type: 'oauth',
  status: 'active', schedulable: true, priority: 10, concurrency: 2, current_concurrency: 0,
  rate_multiplier: 1, group_ids: [], groups: [], created_at: now, updated_at: now, extra: {}
}
const settings = {
  site_name: 'Gateway UI QA', registration_enabled: true, payment_enabled: true,
  model_plaza_enabled: true, model_plaza_require_auth: false, subscription_enabled: true,
  channel_monitor_enabled: true, channel_monitor_mode: 'v2',
  contact_info: 'ui-qa@example.invalid', login_agreement_enabled: true,
  login_agreement_documents: [{ id: 'test-terms', title: 'QA Customer Agreement', content_md: 'Fixture terms.' }],
  table_default_page_size: 20, table_page_size_options: [10, 20],
  custom_menu_items: [], custom_endpoints: []
}
const monitorEnd = new Date()
const monitorStart = new Date(monitorEnd.valueOf() - 3_600_000).toISOString()
const monitorCoverage = {
  requested_start: monitorStart, requested_end: monitorEnd.toISOString(),
  coverage_start: monitorStart, data_through: monitorEnd.toISOString(), computed_at: monitorEnd.toISOString(),
  aggregation_lag_seconds: 0, coverage_complete: true, bucket_seconds: 300
}
const monitorConfig = {
  version: 1, enabled: true, refresh_interval_seconds: 300, group_ids: [],
  platforms: [
    { platform: 'openai', enabled: true, models: ['qa-gpt'] },
    { platform: 'anthropic', enabled: true, models: ['qa-claude'] }
  ],
  health_thresholds: {
    minimum_sample: 20, warning_error_rate: 0.1, critical_error_rate: 0.3,
    target_ttft_ms: 1000, warning_ttft_ms: 3000, critical_ttft_ms: 5000,
    warning_cache_rate: 0.5, critical_cache_rate: 0.2, error_weight: 0.5, ttft_weight: 0.3, cache_weight: 0.2
  }
}
const monitorMetrics = {
  has_data: true, cache_rate_available: true, success_rate: 0.98,
  success_requests: 98, error_requests: 2, request_count: 100, token_count: 12000,
  rpm: 4, tpm: 400, error_rate: 0.02, cache_rate: 0.6,
  cache_rate_numerator: 60, cache_rate_denominator: 100,
  ttft: { sample_count: 98, p50_ms: 680, avg_ms: 720 },
  duration: { sample_count: 98, p50_ms: 1200, avg_ms: 1400 }
}
const monitorHealth = { overall: 'healthy', success_rate: 'healthy', error_rate: 'healthy', ttft: 'healthy', cache: 'healthy', minimum_sample: 20 }
const monitorBuckets = [{ bucket_start: monitorStart, metrics: monitorMetrics, health: monitorHealth }]
const monitorGroups = [
  { id: 1, name: 'QA OpenAI Group', platform: 'openai', request_count: 100 },
  { id: 2, name: 'QA Anthropic Group', platform: 'anthropic', request_count: 100 }
]
const monitorRows = monitorGroups.map(group => ({
  platform: group.platform, group_id: group.id, group_name: group.name,
  metrics: monitorMetrics, health: monitorHealth, buckets: monitorBuckets
}))
const list = (items = []) => ({ items, total: items.length, page: 1, page_size: 20, pages: 1 })
const ok = (route, data) => route.fulfill({ json: { code: 0, message: 'success', data } })
const mutations = []
const pageErrors = []

function mockRead(path, user, query, publicSettings, groupRows) {
  const monitor = path.match(/^\/(?:admin\/)?channel-monitor-v2\/(\w+)$/)?.[1]
  switch (monitor) {
    case 'config': return monitorConfig
    case 'dimensions':
      return {
        platforms: monitorGroups.map(group => ({ value: group.platform, label: group.platform, request_count: group.request_count })),
        groups: monitorGroups, models: []
      }
    case 'snapshot':
      return { config: monitorConfig, coverage: monitorCoverage, metrics: monitorMetrics, health: monitorHealth, trend: monitorBuckets }
    case 'matrix': {
      const platforms = query.getAll('platform')
      const groups = query.getAll('group_id')
      const items = monitorRows.filter(row =>
        (!platforms.length || platforms.includes(row.platform)) &&
        (!groups.length || groups.includes(String(row.group_id))))
      return { coverage: monitorCoverage, group_by: query.get('group_by'), items }
    }
    case 'users':
    case 'errors':
    case 'models':
      return { coverage: monitorCoverage, items: [] }
  }
  switch (path) {
    case '/settings/public': return publicSettings
    case '/model-plaza': return marketFixture
    case '/auth/me': return user
    case '/groups/available': return monitorGroups.map(group => ({ ...group, rate_multiplier: 1 }))
    case '/groups/rates': return {}
    case '/admin/compliance': return { required: false }
    case '/admin/settings': return settings
    case '/admin/groups/all': return monitorGroups.map(group => ({ ...group, status: 'active', rate_multiplier: 1 }))
    case '/admin/groups': return { ...list(groupRows), total: groupRows.length * 2, pages: groupRows.length ? 2 : 0 }
    case '/admin/accounts': return list([qaAccount])
    case '/admin/accounts/65': return qaAccount
    case '/admin/accounts/65/stats': return null
    case '/admin/proxies/all': return []
    case '/admin/payment/config': return { enabled: true }
    case '/payment/orders/my': return list([order])
    case '/payment/orders/refund-eligible-providers': return { provider_instance_ids: ['1'] }
    case '/payment/orders/101/refund-quote': return quote
    case '/admin/payment/disputes': return list([dispute])
    case '/admin/payment/disputes/9': return { dispute, events: [stripeEvent], actions: [] }
    case '/admin/payment/exceptions': return list([exception])
    default: return list()
  }
}

async function openContext(browser, surface, viewport, { theme = 'light', readiness = 'ingress', settings: overrides = {}, groupRows = [] } = {}) {
  const context = await browser.newContext({ viewport, locale: 'en-US', colorScheme: theme, serviceWorkers: 'block' })
  const user = surface === 'public' ? null : {
    id: 51, username: 'QA Operator', email: 'qa@example.invalid', role: surface,
    balance: 5, status: 'active', concurrency: 1, allowed_groups: null,
    balance_notify_enabled: false, balance_notify_threshold: null, balance_notify_extra_emails: [],
    created_at: now, updated_at: now
  }
  await context.addInitScript(({ user, theme }) => {
    localStorage.setItem('sub2api_locale', 'en')
    if (localStorage.getItem('theme') === null) localStorage.setItem('theme', theme)
    if (user) {
      localStorage.setItem('auth_token', 'local-fixture')
      localStorage.setItem('auth_user', JSON.stringify(user))
      localStorage.setItem(`${user.role}_guide_${user.id}_${user.role}_v4_interactive`, 'true')
    }
  }, { user, theme })
  await context.route('**/*', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.origin !== origin) return route.abort()
    if (url.pathname === '/ingress-ready') {
      if (readiness === 'unavailable') return route.fulfill({ status: 503, contentType: 'text/plain', body: 'unavailable' })
      return readiness === 'ingress'
        ? route.fulfill({ contentType: 'text/plain', body: 'ready' })
        : route.fulfill({ status: 404 })
    }
    if (url.pathname === '/api/v1/status') return route.fulfill({ json: { status: 'ready' } })
    if (!url.pathname.startsWith('/api/v1/')) return route.continue()
    const path = url.pathname.slice('/api/v1'.length)
    if (request.method() === 'GET') return ok(route, mockRead(path, user, url.searchParams, { ...settings, ...overrides }, groupRows))
    if (path === '/admin/accounts/today-stats/batch') return ok(route, { stats: {} })
    if (path === '/admin/accounts/usage/batch') return ok(route, { usage: {}, errors: {} })
    const data = request.postDataJSON()
    mutations.push({ path, data })
    if (path === '/payment/orders/101/refund-request') return ok(route, { message: 'submitted', quote })
    if (path === '/admin/payment/disputes/9/resolve') {
      return ok(route, {
        dispute: { ...dispute, restricted: false, restriction_override: 'release' },
        events: [stripeEvent],
        actions: [{ action: 'release', reason: data.reason, actor_id: 51, restricted_before: true, restricted_after: false, created_at: now }]
      })
    }
    return route.fulfill({ status: 405, json: { message: 'Unexpected mutation in the browser smoke test' } })
  })
  const page = await context.newPage()
  page.setDefaultTimeout(10_000)
  page.on('pageerror', (error) => pageErrors.push(`${page.url()} ${error.message}`))
  page.on('console', (message) => {
    if (message.type() === 'error' && /dynamically imported module: .*\/assets\/[a-z]{2}-[a-z]{2}-/.test(message.text())) {
      pageErrors.push(message.text())
    }
  })
  return page
}

async function visit(page, path, visible) {
  await page.goto(`${origin}${path}`, { waitUntil: 'domcontentloaded' })
  await visible.waitFor()
  assert.equal(new URL(page.url()).pathname, new URL(path, origin).pathname)
}

async function assertControlsOnOneRow(locator, expectedCount, message) {
  await locator.nth(expectedCount - 1).waitFor()
  const positions = await locator.evaluateAll(elements => elements.map(el => {
    const { top, height, left, right } = el.getBoundingClientRect()
    return { centerY: top + height / 2, left, right }
  }))
  assert.equal(positions.length, expectedCount, message)
  const coordinates = JSON.stringify(positions)
  assert(positions.every(({ centerY }) => Math.abs(centerY - positions[0].centerY) <= 3), `${message} (${coordinates})`)
  assert(positions.every(({ left }, index) => index === 0 || left >= positions[index - 1].right - 1), `${message} (${coordinates})`)
}

async function capture(page, filename, arcoSelector) {
  if (arcoSelector) await page.locator(arcoSelector).first().waitFor()
  if (arcoSelector?.includes('layout-content') && page.viewportSize().width >= 1024) {
    const sidebar = await page.locator('.console-sidebar').boundingBox()
    const main = await page.locator('.arco-layout-content').boundingBox()
    assert(main.x >= sidebar.x + sidebar.width - 1 && main.y < page.viewportSize().height,
      `${filename} must show the content beside the sidebar in the first viewport`)
  }
  const dark = filename.endsWith('-dark')
  assert.equal(await page.locator('body').getAttribute('arco-theme'), dark ? 'dark' : null)
  const { width, scrollWidth } = await page.evaluate(() => ({
    width: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth
  }))
  assert(scrollWidth <= width + 1, `${filename} overflows the viewport (${scrollWidth} > ${width})`)
  if (screenshotDirectory) {
    await page.screenshot({ path: join(screenshotDirectory, `${filename}.png`), animations: 'disabled' })
  }
}

async function checkGroupFilters(page) {
  const controls = page.getByTestId('groups-filter-select-group').locator('.s2a-select')
  await controls.nth(2).waitFor()
  const positions = await controls.evaluateAll(elements => elements.map(el => {
    const { top, left, right } = el.getBoundingClientRect()
    return { top, left, right }
  }))
  assert.equal(positions.length, 3)
  assert(positions.every(({ top }) => Math.abs(top - positions[0].top) <= 1), 'All three group filters should share a row')
  assert(positions[0].left >= 0 && positions[2].right <= page.viewportSize().width + 1,
    'The three group filters should fit the viewport')
}

async function checkAccountActionMenu(page, screen) {
  const trigger = page.locator('[data-test="account-action-menu-trigger"]:visible').first()
  await trigger.click()
  const popup = page.locator('.account-action-menu-dropdown:visible')
  await popup.locator('.arco-dropdown-option').getByText('View Stats', { exact: true }).waitFor()
  assert.equal(await trigger.getAttribute('aria-expanded'), 'true')
  await page.waitForFunction(() => {
    const menu = document.querySelector('.account-action-menu-dropdown')
    if (!menu) return false
    const bounds = menu.getBoundingClientRect()
    return bounds.width > 0 && bounds.left >= -1 && bounds.right <= innerWidth + 1 &&
      Number(getComputedStyle(menu).opacity) > 0.98
  })
  await capture(page, screen)
  await page.keyboard.press('Escape')
  await popup.waitFor({ state: 'hidden' })
  assert.equal(await trigger.getAttribute('aria-expanded'), 'false')
  assert(await trigger.evaluate(el => el === document.activeElement))
  await trigger.press('ArrowDown')
  const test = popup.getByRole('menuitem', { name: 'Test Connection' })
  const stats = popup.getByRole('menuitem', { name: 'View Stats' })
  await test.waitFor()
  await page.waitForFunction(() => document.activeElement?.textContent?.trim() === 'Test Connection')
  await page.keyboard.press('ArrowDown')
  assert(await stats.evaluate(el => el === document.activeElement))
  await page.keyboard.press('Enter')
  const statsDialog = page.getByRole('dialog', { name: 'Usage Statistics' })
  await statsDialog.getByText('QA Account Row', { exact: true }).waitFor()
  await page.keyboard.press('Escape')
  await statsDialog.waitFor({ state: 'hidden' })
}

let browser
try {
  if (screenshotDirectory) await mkdir(screenshotDirectory, { recursive: true })
  const executablePath = process.env.CHROME_BIN
  browser = await chromium.launch(executablePath ? { executablePath } : {})
  const desktop = { width: 1440, height: 1000 }
  const mobile = { width: 390, height: 844 }

  const publicPage = await openContext(browser, 'public', desktop)
  await visit(publicPage, '/home', publicPage.locator('main').first())
  await capture(publicPage, 'public-home-light', '.arco-btn:visible')
  const statusLink = await publicPage.locator('header .landing-website-status').getAttribute('href')
  assert.equal(new URL(statusLink, origin).origin, origin)
  assert.equal(new URL(statusLink, origin).pathname, '/status')
  await publicPage.route(url => url.pathname === '/api/v1/model-plaza', route => route.fulfill({
    status: 503, json: { code: 503, message: 'Fixture temporarily unavailable' },
  }), { times: 1 })
  await visit(publicPage, '/model-plaza?search=OpenAI+gpt-qa', publicPage.locator('.catalog-error'))
  await publicPage.locator('.catalog-error').getByRole('button', { name: 'Retry' }).click()
  await publicPage.locator('.catalog-table').getByRole('button', { name: 'gpt-qa-chat', exact: true }).waitFor()
  assert.equal(await publicPage.locator('.catalog-table tbody tr').count(), 1)
  assert.equal(await publicPage.getByTestId('market-filters').locator('.s2a-select').count(), 3)
  await capture(publicPage, 'public-model-market-light')
  await visit(publicPage, '/quickstart', publicPage.getByRole('heading', { name: /first streaming request/i }).first())
  await capture(publicPage, 'public-quickstart-light')
  await visit(publicPage, '/status', publicPage.getByText('HA ingress is ready', { exact: true }))
  await capture(publicPage, 'public-status-light')
  await visit(publicPage, '/support?request_id=client%3Aqa-request-17', publicPage.getByTestId('support-contact-info'))
  await publicPage.getByRole('link', { name: 'ui-qa@example.invalid' }).waitFor()
  assert.equal(await publicPage.getByTestId('support-request-id-input').inputValue(), 'client:qa-request-17')
  await capture(publicPage, 'public-support-light')
  await publicPage.context().grantPermissions(['clipboard-read', 'clipboard-write'], { origin })
  await publicPage.getByTestId('support-copy-summary').click()
  assert.match(await publicPage.evaluate(() => navigator.clipboard.readText()), /client:qa-request-17/)
  await visit(publicPage, '/terms', publicPage.getByTestId('terms-doc-test-terms'))
  const spanishArco = publicPage.waitForResponse((response) =>
    /\/assets\/es-es-[^/]+\.js$/.test(response.url()) && response.ok())
  await visit(publicPage, '/quickstart?lang=es', publicPage.getByRole('heading', { name: /primera solicitud en streaming/i }).first())
  await spanishArco
  await publicPage.context().close()

  const missingLocale = await openContext(browser, 'public', desktop)
  await missingLocale.route('**/assets/es-es-*.js', (route) => route.abort())
  const unavailableArco = missingLocale.waitForEvent('requestfailed', (request) =>
    /\/assets\/es-es-[^/]+\.js$/.test(request.url()))
  await visit(missingLocale, '/quickstart?lang=es', missingLocale.getByRole('heading', { name: /primera solicitud en streaming/i }).first())
  await unavailableArco
  await missingLocale.waitForLoadState('networkidle')
  await missingLocale.context().close()

  const unavailablePage = await openContext(browser, 'public', desktop, {
    readiness: 'unavailable',
    settings: { contact_info: 'Support is available on weekdays.\nui-qa@example.invalid\nhttps://support.example.invalid/help\njavascript:alert(1)' }
  })
  await visit(unavailablePage, '/status', unavailablePage.getByTestId('status-http-code').filter({ hasText: /^503$/ }))
  assert.match(await unavailablePage.getByTestId('status-probe-target').innerText(), /\/ingress-ready/)
  await visit(unavailablePage, '/support', unavailablePage.getByTestId('support-contact-info'))
  await unavailablePage.locator('a[href="mailto:ui-qa@example.invalid"]').first().waitFor()
  await unavailablePage.locator('a[href="https://support.example.invalid/help"]').first().waitFor()
  assert.equal(await unavailablePage.locator('a[href^="javascript:"]').count(), 0)
  await unavailablePage.context().close()

  const publicMobile = await openContext(browser, 'public', mobile, {
    theme: 'dark', readiness: 'standalone', settings: { contact_info: '', registration_enabled: false, payment_enabled: false }
  })
  await visit(publicMobile, '/home', publicMobile.locator('main').first())
  await capture(publicMobile, 'public-home-mobile-dark')
  await visit(publicMobile, '/model-plaza', publicMobile.locator('.catalog-card').first())
  assert.equal(await publicMobile.locator('.catalog-card').count(), 2)
  assert.equal(await publicMobile.locator('.catalog-table').count(), 0)
  await capture(publicMobile, 'public-model-market-mobile-dark')
  await publicMobile.getByRole('button', { name: 'Table view', exact: true }).click()
  await publicMobile.locator('.catalog-table').waitFor()
  await capture(publicMobile, 'public-model-market-table-mobile-dark')
  await visit(publicMobile, '/support', publicMobile.getByTestId('support-contact-empty'))
  await capture(publicMobile, 'public-support-mobile-dark')
  await visit(publicMobile, '/status', publicMobile.getByText('Entry gateway node is ready', { exact: true }))
  await capture(publicMobile, 'public-status-mobile-dark')
  await publicMobile.getByRole('button', { name: 'Open navigation' }).click()
  await publicMobile.getByRole('button', { name: 'Switch to light mode' }).click()
  assert.equal(await publicMobile.locator('body').getAttribute('arco-theme'), null)
  await publicMobile.locator('#public-navigation').getByRole('link', { name: 'Quickstart', exact: true }).click()
  await publicMobile.waitForURL(/\/quickstart(?:[?#]|$)/)
  await publicMobile.reload({ waitUntil: 'domcontentloaded' })
  await publicMobile.getByRole('heading', { name: /first streaming request/i }).first().waitFor()
  assert.equal(await publicMobile.locator('body').getAttribute('arco-theme'), null)
  await capture(publicMobile, 'public-quickstart-mobile-light')
  await visit(publicMobile, '/quickstart?lang=zh', publicMobile.getByTestId('quickstart-tab-anthropic'))
  await publicMobile.getByTestId('quickstart-tab-anthropic').click()
  await publicMobile.getByText(/anthropic-version/i).last().waitFor()
  await capture(publicMobile, 'public-quickstart-zh-mobile-light')
  await publicMobile.context().close()

  const userPage = await openContext(browser, 'user', desktop)
  await visit(userPage, '/model-plaza?embedded=1', userPage.locator('.catalog-table'))
  await userPage.locator('.model-catalog nav').getByRole('button', { name: 'Gemini', exact: true }).click()
  const modelOffer = userPage.locator('.catalog-table tbody tr')
  await modelOffer.getByRole('button', { name: 'gemini-qa-image', exact: true }).waitFor()
  assert.match(await modelOffer.innerText(), /\$0\.01/)
  assert.match(await userPage.locator('.catalog-table thead').innerText(), /Per-unit price/)
  assert.doesNotMatch(await userPage.locator('.catalog-table thead').innerText(), /1M tokens/)
  await capture(userPage, 'embedded-model-market-light', '.arco-layout-content:visible')
  await visit(userPage, '/monitor', userPage.getByText('QA OpenAI Group', { exact: true }).first())
  const toolbar = userPage.getByTestId('monitor-filter-toolbar')
  await assertControlsOnOneRow(toolbar.locator('form, #monitor-secondary-filters > *'), 6,
    'Desktop channel search, dimensions, status, sort, and favorites must share one row')
  const platformPicker = toolbar.getByRole('button', { name: 'Platform', exact: true })
  await platformPicker.focus()
  await platformPicker.press('Enter')
  const platformOptions = userPage.locator('.monitor-dimension-options:visible')
  await platformOptions.getByText(/^openai$/i).waitFor()
  assert.equal(await platformOptions.getByRole('checkbox', { name: /openai/i }).count(), 1)
  await userPage.keyboard.press('Escape')
  await platformOptions.waitFor({ state: 'hidden' })
  assert.equal(await platformPicker.evaluate(el => el === document.activeElement), true)
  await capture(userPage, 'user-channel-monitor-light', '.arco-layout-content:visible')
  assert.doesNotMatch(await userPage.locator('main').innerText(), /\bchannelMonitorV2\.(?:[\w]+\.)+\w+/)
  const monitorRailColor = await userPage.locator('.console-sidebar').evaluate(el => getComputedStyle(el).backgroundColor)
  const monitorTitle = await userPage.locator('main h1').last().boundingBox()
  assert(monitorTitle && monitorTitle.width > 40 && monitorTitle.height > 12, 'The channel monitor must have a visible page title')
  const filteredMonitor = userPage.waitForResponse(response =>
    response.url().includes('/channel-monitor-v2/matrix?') &&
    new URL(response.url()).searchParams.get('platform') === 'anthropic' && response.ok())
  await userPage.getByTestId('platform-anthropic').click()
  await filteredMonitor
  await userPage.getByText('QA Anthropic Group', { exact: true }).first().waitFor()
  await userPage.getByText('QA OpenAI Group', { exact: true }).first().waitFor({ state: 'hidden' })

  await visit(userPage, '/keys', userPage.getByTestId('key-filters'))
  await assertControlsOnOneRow(userPage.getByTestId('key-filters').locator(':scope > *'), 3,
    'Desktop API key search, group, and status must share one row')
  await capture(userPage, 'user-key-filters-light', '.arco-layout-content:visible')

  await visit(userPage, '/usage', userPage.getByTestId('usage-filter-toolbar'))
  const usageFields = userPage.getByTestId('usage-filter-fields')
  await assertControlsOnOneRow(usageFields.locator(':scope > *'), 7,
    'All seven desktop usage filters, including billing mode, must stay on one row')
  await userPage.setViewportSize({ width: 1696, height: 1000 })
  await assertControlsOnOneRow(userPage.getByTestId('usage-filter-toolbar').locator('.s2a-select, [data-testid="usage-filter-actions"]'), 8,
    'Wide desktop usage filters and actions must share one row')
  await capture(userPage, 'user-usage-filters-wide-light', '.arco-layout-content:visible')
  await userPage.setViewportSize(desktop)

  const refundLabel = 'Request Refund'
  await visit(userPage, '/orders', userPage.getByRole('button', { name: refundLabel }).first())
  const ordersRailColor = await userPage.locator('.console-sidebar').evaluate(el => getComputedStyle(el).backgroundColor)
  assert.equal(monitorRailColor, ordersRailColor, 'The channel monitor must preserve the standard sidebar background')
  await capture(userPage, 'user-orders-light', '.arco-layout-content:visible')
  await userPage.getByRole('button', { name: refundLabel }).first().click()
  const refund = userPage.getByRole('dialog', { name: refundLabel })
  await refund.getByText('Estimated refund to original payment method').waitFor()
  assert((await refund.innerText()).includes('$5.00'), 'The refund should display the available $5')
  await refund.getByPlaceholder('Please describe your refund reason').fill('Refund remaining credit')
  const refundResponse = userPage.waitForResponse((response) => response.url().endsWith('/101/refund-request') && response.status() === 200)
  await refund.getByRole('button', { name: refundLabel }).click()
  await refundResponse
  await refund.waitFor({ state: 'hidden' })
  await userPage.context().close()

  const userMobile = await openContext(browser, 'user', mobile, { theme: 'dark' })
  await visit(userMobile, '/monitor', userMobile.getByText('QA OpenAI Group', { exact: true }).first())
  const firstChannel = await userMobile.getByText(/QA (?:OpenAI|Anthropic) Group/, { exact: true }).first().boundingBox()
  assert(firstChannel && firstChannel.y < mobile.height, 'The channel list must begin within the opening mobile view')
  await capture(userMobile, 'user-channel-monitor-mobile-dark', '.arco-layout-content:visible')
  const mobileFilters = userMobile.getByRole('button', { name: 'Filters and display', exact: true })
  const secondaryFilters = userMobile.locator('#monitor-secondary-filters')
  assert(await secondaryFilters.isHidden(), 'Secondary filters should start collapsed on mobile')
  await mobileFilters.click()
  await secondaryFilters.waitFor({ state: 'visible' })
  assert.equal(await mobileFilters.getAttribute('aria-expanded'), 'true')
  await assertControlsOnOneRow(secondaryFilters.locator(':scope > :nth-child(-n+2)'), 2,
    'Mobile channel dimension controls must share the first expanded row')
  await assertControlsOnOneRow(secondaryFilters.locator(':scope > :nth-child(n+3):nth-child(-n+4)'), 2,
    'Mobile channel status and sort must share the second expanded row')
  await mobileFilters.click()
  await secondaryFilters.waitFor({ state: 'hidden' })
  await visit(userMobile, '/keys', userMobile.getByTestId('key-filters'))
  await assertControlsOnOneRow(userMobile.getByTestId('key-filters').locator(':scope > :nth-child(n+2)'), 2,
    'Mobile API key group and status must share the row under search')
  await capture(userMobile, 'user-key-filters-mobile-dark')
  await visit(userMobile, '/usage', userMobile.getByTestId('usage-filter-toolbar'))
  await assertControlsOnOneRow(userMobile.getByTestId('usage-filter-fields').locator(':scope > :nth-child(-n+2)'), 2,
    'Mobile usage filters must adapt to the available width')
  await capture(userMobile, 'user-usage-filters-mobile-dark')
  await visit(userMobile, '/orders', userMobile.getByRole('button', { name: refundLabel }).first())
  await capture(userMobile, 'user-orders-mobile-dark', '.arco-layout-content:visible')
  await userMobile.getByRole('button', { name: refundLabel }).first().click()
  await userMobile.getByRole('dialog', { name: refundLabel }).getByText('Estimated refund to original payment method').waitFor()
  await capture(userMobile, 'user-refund-mobile-dark')
  await userMobile.context().close()

  const adminPage = await openContext(browser, 'admin', desktop)
  await visit(adminPage, '/admin/groups', adminPage.locator('.table-page-layout thead'))
  await checkGroupFilters(adminPage)
  const adminRail = adminPage.locator('.console-sidebar')
  const groupLink = adminRail.getByRole('link', { name: 'Groups', exact: true })
  await groupLink.waitFor()
  assert.equal(await groupLink.getAttribute('aria-current'), 'page')
  assert.equal(await adminRail.evaluate(el => getComputedStyle(el).backgroundColor), 'rgb(255, 255, 255)')
  await adminPage.locator('.console-breadcrumb').getByRole('link', { name: 'Dashboard' }).waitFor()
  const resources = adminRail.getByRole('button', { name: 'Resources', exact: true })
  assert.equal(await resources.getAttribute('aria-expanded'), 'true')
  await resources.click()
  await groupLink.waitFor({ state: 'hidden' })
  await resources.click()
  await groupLink.waitFor()
  await adminRail.getByRole('button', { name: 'Collapse', exact: true }).click()
  await adminPage.waitForFunction(() => (document.querySelector('.console-sidebar')?.getBoundingClientRect().width ?? 0) < 70)
  await adminRail.getByRole('button', { name: 'Expand', exact: true }).click()
  await adminPage.waitForFunction(() => (document.querySelector('.console-sidebar')?.getBoundingClientRect().width ?? 0) > 200)
  const currentGroupBackground = await groupLink.evaluate(el => getComputedStyle(el).backgroundColor)
  assert.notEqual(currentGroupBackground, 'rgba(0, 0, 0, 0)')
  await adminPage.getByText('No groups yet', { exact: true }).waitFor()
  const emptyGroupPanel = await adminPage.locator('.table-page-layout').boundingBox()
  assert(emptyGroupPanel && emptyGroupPanel.height < desktop.height * 0.75,
    'The empty list should fit its content without filling the whole desktop viewport')
  const platformFilter = adminPage.getByTestId('groups-platform-filter').locator('.s2a-select')
  assert.match(await platformFilter.evaluate(el => `${el.textContent} ${el.querySelector('input')?.placeholder}`), /All Platforms/)
  await platformFilter.click()
  await adminPage.locator('.arco-select-dropdown').getByRole('option', { name: 'OpenAI', exact: true }).waitFor()
  await adminPage.keyboard.press('Escape')
  const columnSettings = adminPage.getByRole('button', { name: 'Column Settings' })
  await columnSettings.click()
  const columnPopup = adminPage.locator('.arco-popover').filter({ has: adminPage.getByRole('checkbox', { name: 'Usage', exact: true }) })
  const usageColumn = columnPopup.getByText('Usage', { exact: true })
  await usageColumn.click()
  await adminPage.getByRole('columnheader', { name: 'Usage', exact: true }).waitFor({ state: 'hidden' })
  await usageColumn.click()
  await adminPage.getByRole('columnheader', { name: 'Usage', exact: true }).waitFor()
  await columnSettings.click()
  await adminPage.getByRole('button', { name: 'Create Group', exact: true }).first().click()
  const createGroupDialog = adminPage.locator('.arco-modal').getByRole('dialog', { name: 'Create Group' })
  await createGroupDialog.waitFor()
  await capture(adminPage, 'admin-group-native-modal-light')
  await createGroupDialog.locator('.s2a-select').first().click()
  await adminPage.locator('.arco-select-dropdown:visible').last().waitFor()
  await adminPage.keyboard.press('Escape')
  await adminPage.locator('.arco-select-dropdown:visible').last().waitFor({ state: 'hidden' })
  assert(await createGroupDialog.isVisible(), 'Escape should dismiss the open dropdown before closing its dialog')
  await adminPage.keyboard.press('Escape')
  await createGroupDialog.waitFor({ state: 'hidden' })
  await capture(adminPage, 'admin-group-table-light', '.arco-layout-content:visible')
  await resources.click()
  const settingsTabs = adminPage.locator('.settings-tab[aria-selected="true"]')
  await adminRail.getByRole('link', { name: 'Settings', exact: true }).click()
  await adminPage.waitForURL('**/admin/settings')
  await settingsTabs.waitFor()
  assert.equal(await resources.getAttribute('aria-expanded'), 'false')
  assert.notEqual(await settingsTabs.evaluate(el => getComputedStyle(el).borderBottomColor), 'rgba(0, 0, 0, 0)')
  await capture(adminPage, 'admin-settings-light', '.arco-layout-content:visible')
  await adminPage.goBack()
  await adminPage.waitForURL('**/admin/groups')
  await groupLink.waitFor()
  assert.equal(await resources.getAttribute('aria-expanded'), 'true')

  const groupRows = Array.from({ length: 20 }, (_, index) => ({
    id: index + 1, name: `QA table group ${index + 1}`, platform: 'anthropic', rate_multiplier: 1,
    is_exclusive: false, status: 'active', subscription_type: 'standard', account_count: 1, created_at: now, updated_at: now,
  }))
  const tallGroupPage = await openContext(browser, 'admin', desktop, { groupRows })
  await visit(tallGroupPage, '/admin/groups', tallGroupPage.getByText('QA table group 1', { exact: true }))
  const scrollViewport = tallGroupPage.locator('.table-page-layout .table-wrapper')
  const stickyHeader = tallGroupPage.locator('.table-page-layout thead th').first()
  const headerTop = (await stickyHeader.boundingBox()).y
  await scrollViewport.evaluate(el => { el.scrollTop = 180 })
  assert((await scrollViewport.evaluate(el => el.scrollTop)) >= 100, 'Long tables must scroll within the panel')
  assert(Math.abs((await stickyHeader.boundingBox()).y - headerTop) < 2, 'The table header must remain visible while scrolling')
  await Promise.all([
    tallGroupPage.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/admin/groups' &&
      new URL(response.url()).searchParams.get('page') === '2' && response.ok()),
    tallGroupPage.locator('.arco-pagination').getByRole('button', { name: 'Go to page 2' }).press('Enter'),
  ])
  await tallGroupPage.context().close()

  await visit(adminPage, '/admin/accounts', adminPage.getByRole('button', { name: 'More Actions' }))
  await adminPage.getByRole('button', { name: 'More Actions' }).click()
  const accountTools = adminPage.locator('.arco-popover').getByTestId('account-tools-menu')
  await accountTools.getByRole('button', { name: 'Sync from CRS' }).waitFor()
  await capture(adminPage, 'admin-account-native-popover-light')
  await adminPage.getByRole('button', { name: 'More Actions' }).click()
  await checkAccountActionMenu(adminPage, 'admin-account-row-menu-light')

  await visit(adminPage, '/admin/usage', adminPage.locator('.s2a-date-range-picker button').first())
  await adminPage.locator('.s2a-date-range-picker button').first().click()
  const datePopup = adminPage.locator('.arco-picker-range-container')
  await datePopup.waitFor()
  await capture(adminPage, 'admin-native-date-range-light')
  await datePopup.getByText('Yesterday', { exact: true }).click()
  assert(await datePopup.isVisible(), 'A date preset should remain a draft until the user applies it')
  await Promise.all([
    adminPage.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/admin/usage' &&
      new URL(response.url()).searchParams.has('start_date') && response.ok()),
    datePopup.getByRole('button', { name: /^(Apply|OK|Confirm)$/i }).click(),
  ])
  await datePopup.waitFor({ state: 'hidden' })

  await Promise.all([
    adminPage.waitForResponse(response =>
      new URL(response.url()).pathname === '/api/v1/admin/channel-monitor-v2/config' && response.ok()),
    visit(adminPage, '/admin/channels/monitor', adminPage.locator('main h1').last()),
  ])
  await adminPage.getByRole('tab', { name: 'V2 data monitor config', selected: true }).waitFor()
  await capture(adminPage, 'admin-channel-monitor-light', '.arco-layout-content:visible')
  await visit(adminPage, '/admin/orders/disputes', adminPage.getByText('dp_arco_9', { exact: true }))
  await adminPage.locator('.console-sidebar').getByRole('link', { name: 'Stripe Disputes', exact: true }).waitFor()
  await capture(adminPage, 'admin-disputes-light', '.arco-layout-content:visible')
  await adminPage.getByRole('button', { name: 'Inspect / Resolve' }).click()
  const disputeDetail = adminPage.getByRole('dialog', { name: 'Stripe Dispute Detail' })
  await disputeDetail.getByText('evt_arco_dispute', { exact: true }).waitFor()
  await adminPage.getByTestId('dispute-resolve-reason').fill('Verified against the matching order')
  const disputeResponse = adminPage.waitForResponse((response) => response.url().endsWith('/9/resolve') && response.status() === 200)
  await adminPage.getByTestId('dispute-resolve-submit').click()
  await disputeResponse
  await adminPage.getByText('Verified against the matching order', { exact: true }).waitFor()
  await adminPage.keyboard.press('Escape')
  await disputeDetail.waitFor({ state: 'hidden' })
  await adminPage.getByTestId('tab-stripe-exceptions').click()
  await adminPage.getByText(/pi_arco_expired/).waitFor()
  await adminPage.context().close()

  const adminMobile = await openContext(browser, 'admin', mobile, { theme: 'dark' })
  await visit(adminMobile, '/admin/groups', adminMobile.locator('.table-page-layout'))
  await checkGroupFilters(adminMobile)
  const mobileRail = adminMobile.locator('.console-sidebar')
  const mobileMenu = adminMobile.getByRole('button', { name: 'Toggle menu' })
  const mobileTitle = await adminMobile.locator('.console-breadcrumb h1').boundingBox()
  assert(mobileTitle && mobileTitle.width > 100, 'The console page title must be readable below the mobile toolbar')
  assert(await mobileRail.isHidden())
  await mobileMenu.click()
  const currentMobileLink = mobileRail.getByRole('link', { name: 'Groups', exact: true })
  await currentMobileLink.waitFor()
  assert(await currentMobileLink.evaluate(el => el === document.activeElement))
  assert.equal(await mobileMenu.getAttribute('aria-expanded'), 'true')
  assert.notEqual(await mobileRail.evaluate(el => getComputedStyle(el).backgroundColor), 'rgb(255, 255, 255)')
  await capture(adminMobile, 'admin-navigation-mobile-dark', '.arco-layout-content:visible')
  await adminMobile.keyboard.press('Escape')
  await mobileRail.waitFor({ state: 'hidden' })
  assert.equal(await mobileMenu.getAttribute('aria-expanded'), 'false')
  assert(await mobileMenu.evaluate(el => el === document.activeElement))
  await capture(adminMobile, 'admin-group-table-mobile-dark', '.arco-layout-content:visible')

  await visit(adminMobile, '/admin/accounts', adminMobile.getByRole('button', { name: 'More Actions' }))
  await adminMobile.getByRole('button', { name: 'More Actions' }).click()
  const mobileTools = adminMobile.locator('.arco-popover').getByTestId('account-tools-menu')
  await mobileTools.waitFor()
  const toolsBox = await mobileTools.boundingBox()
  assert(toolsBox && toolsBox.x >= 0 && toolsBox.x + toolsBox.width <= mobile.width + 1, 'Account tools must fit the mobile viewport')
  await capture(adminMobile, 'admin-account-native-popover-mobile-dark')
  await adminMobile.getByRole('button', { name: 'More Actions' }).click()
  await checkAccountActionMenu(adminMobile, 'admin-account-row-menu-mobile-dark')
  await visit(adminMobile, '/admin/usage', adminMobile.locator('.s2a-date-range-picker button').first())
  await adminMobile.locator('.s2a-date-range-picker button').first().click()
  await adminMobile.waitForFunction(() => {
    const panel = document.querySelector('.arco-picker-range-container')?.getBoundingClientRect()
    return panel && panel.width > 0 && panel.left >= -1 && panel.right <= window.innerWidth + 1
  })
  await capture(adminMobile, 'admin-native-date-range-mobile-dark')

  await visit(adminMobile, '/admin/orders/disputes', adminMobile.getByText('dp_arco_9', { exact: true }))
  await capture(adminMobile, 'admin-disputes-mobile-dark', '.arco-layout-content:visible')
  await adminMobile.getByRole('button', { name: 'Inspect / Resolve' }).click()
  await adminMobile.getByTestId('dispute-resolve-reason').waitFor()
  await adminMobile.waitForFunction(() => {
    const drawer = document.querySelector('.arco-dispute-drawer .arco-drawer')?.getBoundingClientRect()
    return drawer && drawer.left >= -1 && drawer.right <= window.innerWidth + 1
  })
  await capture(adminMobile, 'admin-dispute-drawer-mobile-dark')
  await adminMobile.context().close()

  assert.deepEqual(mutations, [
    { path: '/payment/orders/101/refund-request', data: { reason: 'Refund remaining credit', quoted_amount: 5 } },
    { path: '/admin/payment/disputes/9/resolve', data: { action: 'release', reason: 'Verified against the matching order' } }
  ])
  assert.deepEqual(pageErrors, [])
  console.log('Passed portal and console routes, real Arco filters, date range, popovers, dialogs, keyboard pagination, and 390px layouts.')
} finally {
  await browser?.close()
  server.close()
}
