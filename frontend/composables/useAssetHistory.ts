// Asia/Tokyo calendar window for the asset history chart: the latest 500 days
// or months, matching the API's maximum page size. `to` is exclusive, so the
// final period is the one containing today (JST).
export function assetHistoryRange(interval: AssetHistoryInterval, now = new Date()): { from: string, to: string } {
  const jst = new Date(now.getTime() + 9 * 3_600_000)
  const [y, m, d] = [jst.getUTCFullYear(), jst.getUTCMonth(), jst.getUTCDate()]
  const to = new Date(Date.UTC(y, m, d + 1)).toISOString().slice(0, 10)
  const from = interval === 'day'
    ? new Date(Date.UTC(y, m, d - 499)).toISOString().slice(0, 10)
    : new Date(Date.UTC(y, m - 499, 1)).toISOString().slice(0, 10)
  return { from, to }
}

export function useAssetHistory(interval: Ref<AssetHistoryInterval>) {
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
      const { from, to } = assetHistoryRange(interval.value)
      const query = new URLSearchParams({ from, to, interval: interval.value, limit: '500' })
      const response = await $fetch<{ items: AssetHistoryPoint[] }>(`/api/v2/asset-history?${query}`, {
        signal: controller.signal, retry: 0, timeout: 15_000,
      })
      if (current !== generation) return
      points.value = response.items
    } catch {
      if (current === generation) error.value = true
    } finally {
      if (current === generation) pending.value = false
    }
  }

  onMounted(() => watch(interval, () => refresh(true), { immediate: true }))
  onBeforeUnmount(() => {
    generation++
    controller?.abort()
  })

  return { points, pending, error, refresh }
}
