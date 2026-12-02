import type { AssetHistoryInterval, AssetHistoryPoint, AssetHistoryRange } from '@/types/assetHistory'

// 粒度はレンジから自動導出する: 短いレンジは日次 (366日 < limit 500 の1ページ)、
// 3年と全期間は月次 (日次では limit を超えるため)。
export function assetHistoryInterval(range: AssetHistoryRange): AssetHistoryInterval {
  return range === '3years' || range === 'all' ? 'month' : 'day'
}

// レンジごとの取得範囲。日次は JST 今日 - 30/90/365 日、3年は3年前の月初、
// 全期間は固定の早い日付。`to` は排他で翌日。いずれも 1 ページ (limit 500) に収まる。
export function assetHistoryRange(range: AssetHistoryRange, now = new Date()): { from: string, to: string, interval: AssetHistoryInterval } {
  const jst = new Date(now.getTime() + 9 * 3_600_000)
  const [y, m, d] = [jst.getUTCFullYear(), jst.getUTCMonth(), jst.getUTCDate()]
  const to = new Date(Date.UTC(y, m, d + 1)).toISOString().slice(0, 10)
  const dayOffsets = { '1month': 30, '3months': 90, '1year': 365 } as const
  const from = range === 'all'
    ? '2000-01-01'
    : range === '3years'
      ? new Date(Date.UTC(y - 3, m, 1)).toISOString().slice(0, 10)
      : new Date(Date.UTC(y, m, d - dayOffsets[range])).toISOString().slice(0, 10)
  return { from, to, interval: assetHistoryInterval(range) }
}

export function useAssetHistory(range: Ref<AssetHistoryRange>) {
  const points = shallowRef<AssetHistoryPoint[] | null>(null)
  const pending = ref(false)
  const error = ref(false)
  let controller: AbortController | undefined
  let generation = 0

  async function refresh(clear = false) {
    const current = ++generation
    controller?.abort()
    controller = new AbortController()
    if (clear) points.value = null
    error.value = false
    pending.value = true
    try {
      const { from, to, interval } = assetHistoryRange(range.value)
      const query = new URLSearchParams({ from, to, interval, limit: '500' })
      const response = await $fetch<{ items: AssetHistoryPoint[] }>(`/api/v2/asset-history?${query}`, {
        signal: controller.signal, retry: 0, timeout: 15_000,
      })
      if (current !== generation) return
      // 先頭の null 期間 (最初の行より前の前方補完分) は空のグラフ領域になるだけなので表示から落とす。
      let first = 0
      while (first < response.items.length && response.items[first]!.totalAmount === null) first++
      points.value = response.items.slice(first)
    } catch {
      if (current === generation) error.value = true
    } finally {
      if (current === generation) pending.value = false
    }
  }

  onMounted(() => watch(range, () => refresh(true), { immediate: true }))
  onBeforeUnmount(() => {
    generation++
    controller?.abort()
  })

  return { points, pending, error, refresh }
}
