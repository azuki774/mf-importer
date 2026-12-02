<script setup lang="ts">
import { Chart, registerables, type ChartConfiguration } from 'chart.js'
import type { AssetHistoryInterval, AssetHistoryPoint } from '@/types/assetHistory'
import { assetDecimalToNumber } from '@/utils/financialAssetDecimal'

Chart.register(...registerables)

const props = defineProps<{ points: AssetHistoryPoint[], granularity: AssetHistoryInterval }>()

// 積み上げ順 (下から): 預金・現金・暗号資産 → 株式 → 投資信託 → ポイント。
const series = [
  { key: 'cashDepositCrypto', label: '預金・現金・暗号資産', color: '#059669' },
  { key: 'stocks', label: '株式', color: '#0284c7' },
  { key: 'investmentTrusts', label: '投資信託', color: '#7c3aed' },
  { key: 'points', label: 'ポイント', color: '#f59e0b' },
] as const

const canvas = ref<HTMLCanvasElement | null>(null)
let chart: Chart | undefined

function pointLabel(point: AssetHistoryPoint): string {
  const base = point.periodStart ?? point.timestamp
  return base === null ? '' : base.slice(0, props.granularity === 'month' ? 7 : 10)
}

function render() {
  if (!canvas.value) return
  chart?.destroy()
  const config: ChartConfiguration<'bar' | 'line'> = {
    type: 'bar',
    data: {
      labels: props.points.map(pointLabel),
      datasets: [
        ...series.map(s => ({
          type: 'bar' as const,
          label: s.label,
          data: props.points.map(point => assetDecimalToNumber(point[s.key])),
          backgroundColor: s.color,
          stack: 'assets',
        })),
        {
          // 合計は積み上げに加算せず、独立スタックの合計線で重ねる。
          type: 'line' as const,
          label: '合計 (totalAmount)',
          data: props.points.map(point => assetDecimalToNumber(point.totalAmount)),
          borderColor: '#1f2937',
          backgroundColor: '#1f2937',
          borderWidth: 1.5,
          pointRadius: 0,
          pointHitRadius: 8,
          tension: 0.15,
          stack: 'total',
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: { duration: 0 },
      interaction: { mode: 'index', intersect: false },
      scales: {
        x: { stacked: true, ticks: { maxRotation: 0, autoSkip: true, maxTicksLimit: 10 } },
        y: { stacked: true, ticks: { callback: value => Number(value).toLocaleString('ja-JP') } },
      },
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            label: item => `${item.dataset.label}: ${Number(item.parsed.y ?? 0).toLocaleString('ja-JP')} 円`,
          },
        },
      },
    },
  }
  chart = new Chart(canvas.value, config)
}

onMounted(render)
watch(() => [props.points, props.granularity], render)
onBeforeUnmount(() => chart?.destroy())

const legendEntries = series.map(s => ({ label: s.label, color: s.color }))
</script>

<template>
  <div data-testid="asset-history-chart" class="space-y-3">
    <div class="relative h-80">
      <canvas ref="canvas" role="img" aria-label="資産の推移。内訳を区分積み上げした縦棒グラフと合計の折れ線"></canvas>
    </div>
    <ul data-testid="asset-history-legend" class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-700">
      <li v-for="entry in legendEntries" :key="entry.label" class="inline-flex items-center gap-1.5">
        <span aria-hidden="true" class="inline-block h-3 w-3 rounded-sm" :style="{ backgroundColor: entry.color }"></span>{{ entry.label }}
      </li>
      <li class="inline-flex items-center gap-1.5">
        <span aria-hidden="true" class="inline-block w-4 border-t-2 border-gray-800"></span>合計 (totalAmount)
      </li>
    </ul>
  </div>
</template>
