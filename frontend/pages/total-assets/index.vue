<script setup lang="ts">
import type { AssetHistoryRange } from '@/types/assetHistory'
import { formatAssetMoney } from '@/utils/financialAssetDecimal'

useHead({ title: '全資産 | mf-importer' })

const rangeOptions: { value: AssetHistoryRange, label: string }[] = [
  { value: '1month', label: '1ヶ月' },
  { value: '3months', label: '3ヶ月' },
  { value: '1year', label: '1年' },
  { value: '3years', label: '3年' },
  { value: 'all', label: '全期間' },
]
const historyRange = ref<AssetHistoryRange>('all')
const { points: historyPoints, pending: historyPending, error: historyError, refresh: refreshHistory } = useAssetHistory(historyRange)
const historyInterval = computed(() => assetHistoryInterval(historyRange.value))
const hasHistoryData = computed(() => (historyPoints.value ?? []).some(point => point.totalAmount !== null))
const latestHistory = computed(() => {
  const list = historyPoints.value ?? []
  for (const point of [...list].reverse()) {
    if (point.totalAmount !== null) return point
  }
  return null
})
const latestHistoryLabel = computed(() => {
  const point = latestHistory.value
  if (!point) return ''
  const date = (point.periodStart ?? point.timestamp)!.slice(0, 10)
  return `最終 ${date} 総資産 ${formatAssetMoney(point.totalAmount)}`
})
</script>

<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-xl font-semibold text-gray-900">全資産</h1>
      <p class="mt-1 text-sm text-gray-500">Money Forward MEの資産履歴（預金・現金・暗号資産を含む全資産の推移）</p>
    </div>

    <section data-testid="asset-history-section" class="rounded-lg border border-gray-200 bg-white p-4 space-y-3" aria-labelledby="asset-history-heading">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 id="asset-history-heading" class="text-base font-semibold text-gray-900">資産の推移（積み上げ）</h2>
        <fieldset class="flex items-center gap-3 text-sm">
          <legend class="sr-only">表示レンジ</legend>
          <label v-for="option in rangeOptions" :key="option.value" class="inline-flex items-center gap-1 cursor-pointer">
            <input v-model="historyRange" type="radio" name="asset-history-range" :value="option.value" :data-testid="`asset-history-range-${option.value}`" class="h-4 w-4 accent-primary-600">{{ option.label }}
          </label>
          <button class="rounded-md border border-gray-300 bg-white px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50 disabled:opacity-50" :disabled="historyPending" @click="refreshHistory()">
            {{ historyPending ? '読み込み中…' : '更新' }}
          </button>
        </fieldset>
      </div>
      <p v-if="historyError" role="alert" class="rounded-lg bg-red-50 border border-red-200 p-3 text-sm text-red-800">
        資産の推移を取得できませんでした。
        <button class="ml-1 underline font-medium" :disabled="historyPending" @click="refreshHistory()">再試行</button>
      </p>
      <p v-else-if="historyPending && !historyPoints" role="status" class="text-sm text-gray-600">資産の推移を読み込んでいます…</p>
      <p v-else-if="!hasHistoryData" role="status" class="text-sm text-gray-600">表示期間内の資産データがありません。</p>
      <AssetsAssetHistoryChart v-else :points="historyPoints ?? []" :granularity="historyInterval" />
      <p v-if="latestHistoryLabel" data-testid="asset-history-latest" class="text-sm text-gray-600">{{ latestHistoryLabel }}</p>
    </section>
  </div>
</template>
