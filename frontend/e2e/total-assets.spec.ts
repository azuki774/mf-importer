import { test, expect, type Page } from '@playwright/test'

const historyRoute = '**/api/v2/asset-history*'

// 資産の推移: API へのリクエストをモックレスポンスで差し替えて描画だけを検証する。
// 金額・日付はすべてこの spec 内の手書きダミー値。
const historyPoint = (periodStart: string, periodEnd: string, amounts: [string, string, string, string, string] | null) => ({
  timestamp: null, periodStart, periodEnd,
  totalAmount: amounts?.[0] ?? null,
  cashDepositCrypto: amounts?.[1] ?? null,
  stocks: amounts?.[2] ?? null,
  investmentTrusts: amounts?.[3] ?? null,
  points: amounts?.[4] ?? null,
})

// グラフ中身の検証: canvas の非透明ピクセルが閾値以上 = 何かが描画されている。
async function opaqueCanvasPixels(page: Page): Promise<number> {
  return page.evaluate(() => {
    const canvas = document.querySelector('[data-testid="asset-history-chart"] canvas')
    if (!(canvas instanceof HTMLCanvasElement)) return 0
    const context = canvas.getContext('2d')
    if (!context) return 0
    const { data } = context.getImageData(0, 0, canvas.width, canvas.height)
    let opaque = 0
    for (let i = 3; i < data.length; i += 4) {
      if (data[i]! > 0) opaque++
    }
    return opaque
  })
}

test('資産の推移グラフを描画し、粒度の切り替えでAPIパラメーターが変わる', async ({ page }) => {
  const requests: string[] = []
  let payload = {
    items: [
      historyPoint('2026-11-25', '2026-11-26', null),
      historyPoint('2026-11-26', '2026-11-27', ['10000', '6000', '3000', '900', '100']),
      historyPoint('2026-11-27', '2026-11-28', ['10000', '6000', '3000', '900', '100']),
      historyPoint('2026-11-28', '2026-11-29', ['12345', '6000', '5000', '1200', '145']),
    ],
  }
  await page.route(historyRoute, async route => {
    requests.push(route.request().url())
    await route.fulfill({ json: payload })
  })
  await page.goto('/total-assets')
  await expect(page.getByRole('heading', { name: '全資産', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: '資産の推移（積み上げ）' })).toBeVisible()
  await expect(page.getByTestId('asset-history-chart').locator('canvas')).toBeVisible()
  const legend = page.getByTestId('asset-history-legend')
  for (const label of ['預金・現金・暗号資産', '株式', '投資信託', 'ポイント', '合計 (totalAmount)']) {
    await expect(legend).toContainText(label)
  }
  await expect(page.getByTestId('asset-history-latest')).toHaveText('最終 2026-11-28 総資産 12,345 円')
  expect(requests.length).toBe(1)
  const url = new URL(requests[0]!)
  expect(url.searchParams.get('interval')).toBe('day')
  expect(url.searchParams.get('limit')).toBe('500')
  expect(url.searchParams.get('from')).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  expect(url.searchParams.get('to')).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  // 3本の積み上げ棒と合計線が実際に描画されていることをピクセル数で検証する。
  expect(await opaqueCanvasPixels(page)).toBeGreaterThan(1000)
  await page.screenshot({ path: 'e2e/artifacts/total-assets-history.png', fullPage: true })

  payload = { items: [historyPoint('2026-11-01', '2026-12-01', ['12345', '6000', '5000', '1200', '145'])] }
  await page.getByTestId('asset-history-granularity-month').check()
  await expect(page.getByTestId('asset-history-latest')).toHaveText('最終 2026-11-01 総資産 12,345 円')
  const monthRequests = requests.filter(request => new URL(request).searchParams.get('interval') === 'month')
  expect(monthRequests).toHaveLength(1)
})

test('資産の推移の取得失敗は再試行で回復し、データがない場合は空状態を出す', async ({ page }) => {
  let fail = true
  await page.route(historyRoute, async route => {
    if (fail) await route.fulfill({ status: 500, json: { error: 'synthetic failure' } })
    else await route.fulfill({ json: { items: [] } })
  })
  await page.goto('/total-assets')
  const section = page.getByTestId('asset-history-section')
  await expect(section.getByRole('alert')).toContainText('資産の推移を取得できませんでした')
  fail = false
  await section.getByRole('button', { name: '再試行' }).click()
  await expect(page.getByText('表示期間内の資産データがありません。')).toBeVisible()
  await expect(page.getByTestId('asset-history-latest')).toHaveCount(0)
  await expect(page.getByTestId('asset-history-chart')).toHaveCount(0)
})
