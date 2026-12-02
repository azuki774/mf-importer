// Mirrors internal/openapi/mfimporter-api.yaml. Decimal values stay strings.
import type { AssetDecimal } from '@/types/financialAssets'

export type AssetHistoryInterval = 'day' | 'month'

// 表示レンジのプリセット。粒度 (日次/月次) は assetHistoryInterval が導出する。
export type AssetHistoryRange = '1month' | '3months' | '1year' | '3years' | 'all'

export interface AssetHistoryPoint {
  timestamp: string | null
  periodStart: string | null
  periodEnd: string | null
  totalAmount: AssetDecimal
  cashDepositCrypto: AssetDecimal
  stocks: AssetDecimal
  investmentTrusts: AssetDecimal
  points: AssetDecimal
}
