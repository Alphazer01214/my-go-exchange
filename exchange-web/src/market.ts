import { TIMEOUT_MS, POLL_MS, WS_PREFIX } from './constant/api'
import { INSTRUMENT, KLINE_PERIOD, BAR_LIMIT, PRINT_LIMIT } from './constant/trading'
import { ref, computed, watch } from 'vue'
import { readPublic } from './api'
import { provideStream } from './stream'
import type { Instrument } from './catalog'
export interface Mark {
  mark_price: string
  mark_at: number
  stale: boolean
  funding_fee_rate: string
  next_funding_at: number
}
export interface Bar {
  open_at: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}
interface Ticker {
  empty?: boolean
  open: number
  close: number
  high: number
  low: number
  volume: number
  turnover: number
  update_at: number
}
interface Level {
  price: string
  amount: string
}
interface Plate {
  bid: { items: Level[] }
  ask: { items: Level[] }
}
interface Print {
  timestamp: number
  price: number
  amount: number
  trade_id: string
}
interface Market {
  mark?: Mark
  ticker?: Ticker
  plate?: Plate
  bars: Bar[]
  prints: Print[]
}

function marketTopics(symbol: string) {
  return [
    WS_PREFIX.ticker + symbol,
    WS_PREFIX.plate + symbol,
    WS_PREFIX.trade + symbol,
    WS_PREFIX.kline + symbol + ':' + KLINE_PERIOD,
    WS_PREFIX.mark + symbol,
  ]
}
type Delta = Market
export function applyEvent(m: Delta, topic: string, value: unknown, symbol: string) {
  const topics = marketTopics(symbol)
  if (!value || typeof value !== 'object') return
  if (topic === topics[4]) {
    const mark = value as Mark
    if (!m.mark || mark.mark_at >= m.mark.mark_at) m.mark = mark
  } else if (topic === topics[0]) {
    const tick = value as Ticker
    if (!m.ticker || tick.update_at >= m.ticker.update_at) m.ticker = tick
  } else if (topic === topics[1]) {
    const book = value as Plate
    if (book.bid?.items && book.ask?.items) m.plate = book
  } else if (topic === topics[2]) {
    const p = value as Print & { created_at: number }
    if (!p.trade_id || m.prints.some((t) => t.trade_id === p.trade_id)) return
    m.prints = [
      {
        trade_id: p.trade_id,
        timestamp: p.created_at ?? p.timestamp,
        price: +p.price,
        amount: +p.amount,
      },
      ...m.prints,
    ]
      .sort((a, b) => b.timestamp - a.timestamp)
      .slice(0, PRINT_LIMIT)
  } else if (topic === topics[3]) {
    const b = value as Bar
    const last = m.bars.at(-1)
    if (!b.open_at || (last && b.open_at < last.open_at)) return
    const bar = {
      open_at: b.open_at,
      open: +b.open,
      close: +b.close,
      high: +b.high,
      low: +b.low,
      volume: +b.volume,
    }
    if (last?.open_at === bar.open_at) m.bars[m.bars.length - 1] = bar
    else m.bars.push(bar)
    if (m.bars.length > BAR_LIMIT) m.bars.shift()
  }
}
export function useMarket(instrument: Instrument) {
  const { symbol, is_sim: isSim } = instrument
  const topics = marketTopics(symbol).slice(0, instrument.type === INSTRUMENT.perpetual ? 5 : 4)
  const query = 'symbol=' + encodeURIComponent(symbol)
  const data = ref<Market>({ bars: [], prints: [] })
  const loading = ref(true)
  let pending: Delta | undefined
  const stream = provideStream({
    topics,
    symbol,
    isSim,
    receive(topic, value) {
      applyEvent(data.value, topic, value, symbol)
      if (pending) applyEvent(pending, topic, value, symbol)
    },
  })
  async function refresh(force = false) {
    if (pending && !force) return
    const delta: Delta = { bars: [], prints: [] }
    pending = delta
    const get = <T>(path: string) => readPublic<T>('market/' + path).catch(() => undefined)
    const [ticker, plate, bars, prints, mark] = await Promise.all([
      get<Ticker>('ticker?' + query),
      get<Plate>('plate?' + query),
      get<Bar[]>('kline?period=' + KLINE_PERIOD + '&limit=' + BAR_LIMIT + '&' + query),
      get<Print[]>('trades?limit=' + PRINT_LIMIT + '&' + query),
      instrument.type === INSTRUMENT.perpetual ? get<Mark>('mark?' + query) : undefined,
    ])
    if (pending !== delta) return
    pending = undefined
    const snapshot: Market = {
      ticker,
      plate: delta.plate ?? plate,
      bars: bars?.reverse() ?? data.value.bars,
      prints: prints ?? data.value.prints,
      mark,
    }
    if (delta.ticker) applyEvent(snapshot, topics[0]!, delta.ticker, symbol)
    if (delta.mark) applyEvent(snapshot, topics[4]!, delta.mark, symbol)
    for (const b of delta.bars) applyEvent(snapshot, topics[3]!, b, symbol)
    for (const p of delta.prints.reverse()) applyEvent(snapshot, topics[2]!, p, symbol)
    data.value = snapshot
    loading.value = false
  }
  const { live, ordersLive } = stream
  watch(
    live,
    (ready, _, cleanup) => {
      const start = setTimeout(
        () => void refresh(true),
        !ready && loading.value ? TIMEOUT_MS.marketStart : 0,
      )
      const timer = setInterval(
        () => {
          if (!document.hidden) void refresh()
        },
        ready ? POLL_MS.market : POLL_MS.fallback,
      )
      cleanup(() => {
        clearTimeout(start)
        clearInterval(timer)
      })
    },
    { immediate: true },
  )
  return {
    data,
    loading,
    live,
    ordersLive,
    stream,
    refresh: () => refresh(true),
    ticker: computed(() => (data.value.ticker?.empty ? undefined : data.value.ticker)),
  }
}
export function aggregate(bars: Bar[], minutes: number) {
  const result: Bar[] = []
  const span = minutes * 60000
  for (const b of bars) {
    const time = Math.floor(b.open_at / span) * span
    const prev = result.at(-1)
    if (prev && prev.open_at === time) {
      prev.close = b.close
      prev.volume += b.volume
      prev.high = Math.max(prev.high, b.high)
      prev.low = Math.min(prev.low, b.low)
    } else result.push({ ...b, open_at: time })
  }
  return result
}
