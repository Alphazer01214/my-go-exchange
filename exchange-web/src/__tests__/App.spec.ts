import { describe, it, expect, vi, afterEach } from 'vitest'
import { estimate, payload } from '../orders'
import { aggregate } from '../market'
import { session, api, readPublic } from '../api'

const rules = {
  symbol: 'BTC/USDT',
  is_sim: true,
  price_tick: '0.01',
  amount_step: '0.0001',
  min_volume: '0.0001',
  max_volume: '100',
  buy_fee_rate: '0.0001',
  sell_fee_rate: '0.0001',
}
describe('模拟限价单', () => {
  it('始终使用模拟标志并保留用户输入精度', () => {
    const req = payload(rules, 'buy', '99999.99', '100.000000000000000001')
    expect(req).toMatchObject({
      is_sim: true,
      order_side: 'buy',
      symbol: 'BTC/USDT',
      order_type: 'limit',
      price: '99999.99',
      amount: '100.000000000000000001',
    })
    expect(Number.isSafeInteger(req.client_id) && req.client_id > 0).toBe(true)
  })
  it('买入数量向下对齐，按预算另计手续费', () => {
    expect(estimate(rules, 'buy', '60000', '100', '100.01')).toMatchObject({
      qty: '0.0016',
      fee: '0.01',
      error: '',
    })
    expect(estimate(rules, 'buy', '60000', '100', '100.009999999999999999').error).toContain('不足')
  })
  it('卖出不自动截断，用成交额计算手续费', () => {
    expect(estimate(rules, 'sell', '60000', '0.00019').error).toContain('整数倍')
    expect(estimate(rules, 'sell', '60000', '0.0001')).toMatchObject({
      receive: '5.9994',
      fee: '0.0006',
    })
  })
  it('校验格式、刻度和数量范围', () => {
    for (const p of ['-1', '0', '1e3', '10.001', '1.0000000000000000001'])
      expect(estimate(rules, 'buy', p, '100').error).toBeTruthy()
    expect(estimate(rules, 'buy', '80000', '7.99').error).toBeTruthy()
    expect(estimate(rules, 'sell', '80000', '100.0001').error).toBeTruthy()
  })
})
it('按时间边界聚合分钟线', () => {
  const bars = [0, 1, 2].map((i) => ({
    open_at: (i + 1) * 60000,
    open: 2,
    high: 3 + i,
    low: 2 - i,
    close: 2 + i,
    volume: 10,
  }))
  expect(aggregate(bars, 3)).toEqual([
    { open_at: 0, open: 2, high: 4, low: 1, close: 3, volume: 20 },
    bars[2],
  ])
})
describe('请求与认证', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    session.value = null
    sessionStorage.clear()
  })
  it('读取公开行情并识别 HTTP 200 业务错误', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(Response.json([{ price: 1 }]))
        .mockResolvedValueOnce(Response.json({ code: 500, message: 'failed' })),
    )
    expect(await readPublic('market/trades')).toEqual([{ price: 1 }])
    await expect(readPublic('posts')).rejects.toThrow('failed')
  })
  it('多个请求同时超时只轮换一次刷新令牌', async () => {
    session.value = {
      member: { id: 12, username: 'user', email: 'user@example.org' },
      token: 'old',
      refresh_token: 'a',
    }
    const fetcher = vi.fn(async (path: string, init: RequestInit) => {
      if (path.endsWith('/refresh'))
        return Response.json({
          code: 0,
          data: { token: 'new', refresh_token: 'b' },
        })
      if (new Headers(init.headers).get('Authorization') === 'Bearer old')
        return Response.json({ code: 401 }, { status: 401 })
      return Response.json({ code: 0, data: 12 })
    })
    vi.stubGlobal('fetch', fetcher)
    expect(await Promise.all([api('member/me'), api('accounts')])).toEqual([12, 12])
    expect(fetcher.mock.calls.filter(([path]) => path.endsWith('/refresh'))).toHaveLength(1)
    expect(session.value.refresh_token).toBe('b')
  })
})

it('站内现货使用选中的品种和按步长截取后的金额', () => {
  const market = {
    ...rules,
    symbol: 'ETH/USDT',
    is_sim: false,
    buy_fee_rate: '0.001',
  }
  expect(payload(market, 'buy', '3000', '3000.09')).toMatchObject({
    symbol: 'ETH/USDT',
    is_sim: false,
  })
  expect(estimate(market, 'buy', '3000', '3000.09', '3003')).toMatchObject({
    qty: '1',
    fee: '3',
    error: '',
  })
})
it('不把另一品种的成交写入当前市场', async () => {
  const { applyEvent } = await import('../market')
  const data = { bars: [], prints: [] }
  applyEvent(
    data,
    'trade:SOL/USDT',
    { trade_id: 't1', price: 150, amount: 1, timestamp: 1 },
    'ETH/USDT',
  )
  expect(data.prints).toHaveLength(0)
})
