import { ref, computed, watch } from 'vue'
import { readPublic } from './api'
import { provideStream } from './stream'
export const symbol = 'BTC/USDT'
export const query = 'symbol=' + encodeURIComponent(symbol)
export interface Rules {
  symbol: string
  price_tick: string
  amount_step: string
  min_volume: string
  max_volume: string
  buy_fee_rate: string
  sell_fee_rate: string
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
  ticker?: Ticker
  plate?: Plate
  bars: Bar[]
  prints: Print[]
}

// A deterministic, read-only illustration for disconnected development.
function example(): Market {
  let seed = 2026
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647
  let close = 66920
  const end = Date.UTC(2025, 0, 1, 12)
  const bars = Array.from({ length: 360 }, (_, i) => {
    const open = close
    close += (random() - 0.46) * 112 + Math.sin(i / 9) * 9
    return {
      open_at: end - (359 - i) * 60000,
      open,
      close,
      high: Math.max(open, close) + random() * 59,
      low: Math.min(open, close) - random() * 50,
      volume: random() ** 3 * 32 + 3,
    }
  })
  const levels = (sign: number) => ({
    items: Array.from({ length: 14 }, (_, i) => ({
      price: (close + sign * (0.01 + i * 1.24)).toFixed(2),
      amount: (random() ** 2 * 1.6 + 0.02).toFixed(5),
    })),
  })
  return {
    bars,
    ticker: {
      close,
      open: close / 1.0236,
      high: close + 531,
      low: close - 1832,
      volume: 23591.72,
      turnover: close * 23421,
      update_at: end,
    },
    plate: { bid: levels(-1), ask: levels(1) },
    prints: Array.from({ length: 20 }, (_, i) => ({
      timestamp: end - 900 * i,
      trade_id: String(i),
      price: close + random() * 7,
      amount: random() * 0.1,
    })),
  }
}
const topics = ['ticker:' + symbol, 'plate:' + symbol, 'trade:' + symbol, 'kline:' + symbol + ':1m']
type Delta = Market
export function applyEvent(m: Delta, topic: string, value: unknown) {
  if (!value || typeof value !== 'object') return
  if (topic === topics[0]) {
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
      .slice(0, 20)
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
    if (m.bars.length > 500) m.bars.shift()
  }
}
export function useMarket() {
  const data = ref<Market>({ bars: [], prints: [] }),
    rules = ref<Rules>(),
    demo = ref(false),
    loading = ref(true)
  const sample = import.meta.env.DEV ? example() : undefined
  let connected = false
  let pending: Delta | undefined
  const { live, ordersLive } = provideStream({
    topics,
    receive(topic, value) {
      connected = true
      if (demo.value) {
        demo.value = false
        data.value = { bars: [], prints: [] }
      }
      applyEvent(data.value, topic, value)
      // Buffer only bounded, cumulative changes received while HTTP is in flight.
      if (pending) applyEvent(pending, topic, value)
    },
  })
  async function refresh(force = false) {
    if (pending && !force) return
    const delta: Delta = { bars: [], prints: [] }
    pending = delta
    const get = <T>(path: string) => readPublic<T>('market/' + path).catch(() => undefined)
    const [ticker, plate, bars, prints, instruments] = await Promise.all([
      get<Ticker>('ticker?' + query),
      get<Plate>('plate?' + query),
      get<Bar[]>('kline?period=1m&limit=500&' + query),
      get<Print[]>('trades?limit=20&' + query),
      get<Rules[]>('instruments?type=spot&' + query),
    ])
    if (pending !== delta) return
    pending = undefined
    if (ticker || plate || bars || prints || instruments) connected = true
    const wasDemo = demo.value
    demo.value = import.meta.env.DEV && !connected
    if (wasDemo && !demo.value) data.value = { bars: [], prints: [] }
    rules.value = instruments?.find((i) => i.symbol === symbol)
    if (demo.value && sample) data.value = sample
    else {
      const snapshot: Market = {
        ticker: ticker ?? data.value.ticker,
        plate: delta.plate ?? plate ?? data.value.plate,
        bars: bars?.reverse() ?? data.value.bars,
        prints: prints ?? data.value.prints,
      }
      if (delta.ticker) applyEvent(snapshot, topics[0]!, delta.ticker)
      for (const b of delta.bars) applyEvent(snapshot, topics[3]!, b)
      for (const p of delta.prints.reverse()) applyEvent(snapshot, topics[2]!, p)
      data.value = snapshot
    }
    loading.value = false
  }
  watch(
    live,
    (ready, _, cleanup) => {
      // Subscribe before taking the reconnect snapshot to avoid an event gap.
      // Give a local socket a brief chance to acknowledge before requesting
      // the initial snapshot; subsequent disconnects fall back immediately.
      const start = window.setTimeout(() => void refresh(true), !ready && loading.value ? 200 : 0)
      const timer = window.setInterval(() => {
        if (!document.hidden && (!ready || !rules.value)) void refresh()
      }, 5000)
      cleanup(() => {
        clearTimeout(start)
        clearInterval(timer)
      })
    },
    { immediate: true },
  )
  return {
    data,
    rules,
    demo,
    loading,
    refresh: () => refresh(),
    live,
    ordersLive,
    ticker: computed(() => data.value.ticker),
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
