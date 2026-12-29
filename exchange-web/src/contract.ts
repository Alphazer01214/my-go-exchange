import { POLL_MS } from './constant/api'
import { INSTRUMENT, ACCOUNT, POSITION, MARGIN } from './constant/trading'
import { ref, watch, onScopeDispose, type Ref } from 'vue'
import { api, session } from './api'
import { balances, type Balance } from './orders'
import { useOrderSync, type useStream } from './stream'
import type { Instrument } from './catalog'

export interface Position {
  position_id: string
  position_side: (typeof POSITION)[keyof typeof POSITION]
  margin_mode: (typeof MARGIN)[keyof typeof MARGIN]
  amount: string
  leverage: string
  entry_price: string
  mark_price: string
  liquidation_price: string
  unrealized_pnl: string
  realized_pnl: string
  margin: string
  liquidating: boolean
}
interface Risk {
  cross_equity: string
  cross_maintenance: string
  available_to_open: string
}
export interface ContractState {
  account?: Balance
  positions: Position[]
  risk?: Risk
  error: string
}

export function useContract(
  m: Instrument,
  revision: Ref<number>,
  stream: ReturnType<typeof useStream>,
) {
  const state = ref<ContractState>({ positions: [], error: '' })
  if (m.type !== INSTRUMENT.perpetual || !session.value) return state
  let seq = 0
  async function load() {
    const id = ++seq
    try {
      const [rows, positions, risk] = await Promise.all([
        balances(false, ACCOUNT.contract),
        api<Position[]>('exchange/positions?is_sim=false&symbol=' + encodeURIComponent(m.symbol)),
        api<Risk>('exchange/risk?is_sim=false&asset=' + encodeURIComponent(m.quote_asset)).catch(
          () => undefined,
        ),
      ])
      if (id !== seq) return
      const account = rows.find((a) => a.asset === m.quote_asset)
      state.value = {
        account,
        positions: positions ?? [],
        risk,
        error: !account ? '暂无合约账户' : !risk ? '风险数据暂不可用' : '',
      }
    } catch (e) {
      if (id === seq) state.value = { positions: [], error: (e as Error).message }
    }
  }
  useOrderSync(load, undefined, stream)
  watch(revision, load)
  const timer = setInterval(() => {
    if (!document.hidden) void load()
  }, POLL_MS.contract)
  onScopeDispose(() => {
    seq++
    clearInterval(timer)
  })
  return state
}
