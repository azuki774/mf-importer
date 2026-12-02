// Mirrors internal/openapi/mfimporter-api.yaml. Decimal values stay strings.
import type { AssetDecimal } from '@/types/financialAssets'

export type AssetHistoryInterval = 'day' | 'month'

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
