import { afterEach, it, expect, vi } from 'vitest'
import { effectScope, nextTick } from 'vue'
import { applyEvent, type Bar } from '../market'
import { session } from '../api'
import { useStream, useOrderSync } from '../stream'

class Socket {
  static OPEN = 1
  static latest: Socket
  readyState = 1
  send = vi.fn()
  close = vi.fn()
  onmessage?: (msg: { data: string }) => void
  onopen?: () => void
  onclose?: () => void
  constructor(public url: string) {
    Socket.latest = this
  }
  frame(value: unknown) {
    this.onmessage?.({ data: JSON.stringify(value) })
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
  session.value = null
})

it('按成交编号去重，覆盖同一分钟的累计成交量并忽略过期 K 线', () => {
  const data = { bars: [] as Bar[], prints: [] }
  for (const n of [1, 1, 2])
    applyEvent(
      data,
      'trade:BTC/USDT',
      {
        trade_id: String(n),
        created_at: n,
        price: '100',
        amount: '0.1',
      },
      'BTC/USDT',
    )
  expect(data.prints).toEqual([
    { trade_id: '2', timestamp: 2, price: 100, amount: 0.1 },
    { trade_id: '1', timestamp: 1, price: 100, amount: 0.1 },
  ])
  for (const [time, volume] of [
    [60000, 2],
    [60000, 3],
    [120000, 5],
    [60000, 7],
  ])
    applyEvent(
      data,
      'kline:BTC/USDT:1m',
      {
        open_at: time,
        volume: String(volume),
        open: '1',
        close: '2',
        high: '3',
        low: '1',
      },
      'BTC/USDT',
    )
  expect(data.bars.map((b) => b.volume)).toEqual([3, 5])
})
it('仅在确认订单订阅后停止轮询，断线时恢复并自动重订阅', async () => {
  vi.useFakeTimers()
  vi.stubGlobal('WebSocket', Socket)
  session.value = {
    member: { id: 7, email: '', username: 'test' },
    token: 'private-access',
    refresh_token: 'refresh',
  }
  const scope = effectScope(),
    sync = vi.fn(),
    apply = vi.fn()
  const stream = scope.run(() => {
    const s = useStream()
    useOrderSync(sync, apply, s)
    return s
  })!
  const authorize = (ws: Socket) => {
    ws.onopen?.()
    expect(ws.url).not.toContain('private-access')
    expect(ws.send).toHaveBeenCalledWith(JSON.stringify({ op: 'auth', token: 'private-access' }))
    ws.frame({ op: 'authenticated' })
    expect(ws.send).toHaveBeenCalledWith(JSON.stringify({ op: 'subscribe', args: ['order:7'] }))
    expect(stream.ordersLive.value).toBe(false)
    ws.frame({ op: 'subscribed', args: ['order:7'] })
  }
  const ws = Socket.latest
  authorize(ws)
  await nextTick()
  sync.mockClear()
  await vi.advanceTimersByTimeAsync(5000)
  expect(sync).not.toHaveBeenCalled()
  const order = {
    member_id: 7,
    is_simulation: true,
    order_id: 'o1',
    status: 'partial',
  }
  ws.frame({ topic: 'order:8', data: order })
  ws.frame({ topic: 'order:7', data: { ...order, member_id: 8 } })
  expect(apply).not.toHaveBeenCalled()
  ws.frame({ topic: 'order:7', data: order })
  expect(apply).toHaveBeenCalledWith(order)
  await vi.advanceTimersByTimeAsync(200)
  expect(sync).toHaveBeenCalledTimes(1)
  ws.onclose?.()
  await nextTick()
  expect(stream.ordersLive.value).toBe(false)
  sync.mockClear()
  await vi.advanceTimersByTimeAsync(4100)
  expect(sync).toHaveBeenCalledTimes(1)
  expect(Socket.latest).not.toBe(ws)
  authorize(Socket.latest)
  await nextTick()
  expect(sync).toHaveBeenCalledTimes(2)
  ws.frame({ topic: 'order:7', data: order })
  expect(apply).toHaveBeenCalledTimes(1)
  session.value = null
  expect(Socket.latest.close).toHaveBeenCalled()
  scope.stop()
  expect(vi.getTimerCount()).toBe(0)
})

it('静默连接超时后关闭并重试，页面销毁后不再重连', async () => {
  vi.useFakeTimers()
  vi.stubGlobal('WebSocket', Socket)
  const scope = effectScope()
  const stream = scope.run(() => useStream({ topics: ['ticker:BTC/USDT'], receive: vi.fn() }))!
  const ws = Socket.latest
  ws.onopen?.()
  ws.frame({ op: 'subscribed', args: ['ticker:BTC/USDT'] })
  await vi.advanceTimersByTimeAsync(30000)
  expect(ws.close).toHaveBeenCalled()
  expect(stream.live.value).toBe(false)
  scope.stop()
  await vi.advanceTimersByTimeAsync(5000)
  expect(Socket.latest).toBe(ws)
})
