import { SYMBOL_KEY, POLL_MS } from './constant/api'
import { INSTRUMENT, SOURCE } from './constant/trading'
import { computed, ref, onScopeDispose } from 'vue'
import { readPublic } from './api'

export interface Instrument {
  symbol: string
  type: (typeof INSTRUMENT)[keyof typeof INSTRUMENT]
  source: (typeof SOURCE)[keyof typeof SOURCE]
  is_sim: boolean
  base_asset: string
  quote_asset: string
  price_tick: string
  amount_step: string
  min_volume: string
  max_volume: string
  buy_fee_rate: string
  sell_fee_rate: string
  max_leverage: string
}
export const instruments = ref<Instrument[]>([])
export const symbol = ref(sessionStorage.getItem(SYMBOL_KEY) || '')
export const current = computed(() => instruments.value.find((i) => i.symbol === symbol.value))
export const catalogError = ref('')
let seq = 0
export async function loadInstruments() {
  const id = ++seq
  try {
    const lists = await Promise.all(
      Object.values(INSTRUMENT).map((type) =>
        readPublic<Instrument[]>('market/instruments?type=' + type),
      ),
    )
    if (id !== seq) return
    const rows = lists
      .flat()
      .filter(
        (i) =>
          i.symbol &&
          i.base_asset &&
          i.quote_asset &&
          typeof i.is_sim === 'boolean' &&
          i.is_sim === (i.source === SOURCE.binance),
      )
    instruments.value = rows
    if (!current.value) symbol.value = rows.find((i) => i.is_sim)?.symbol ?? rows[0]?.symbol ?? ''
    catalogError.value = rows.length ? '' : '暂无可交易品种'
  } catch {
    if (id === seq) catalogError.value = '品种列表暂不可用，已暂停下单'
  }
}
export function useInstruments() {
  void loadInstruments()
  const timer = setInterval(() => {
    if (!document.hidden) void loadInstruments()
  }, POLL_MS.instruments)
  onScopeDispose(() => clearInterval(timer))
}
