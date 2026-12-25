import Decimal from 'decimal.js'
import { type Rules, symbol } from './market'
import { api } from './api'
export const D = Decimal.clone({ precision: 80 })
export interface Balance {
  asset: string
  balance: string
  available: string
  frozen: string
}
export type Side = 'buy' | 'sell'
export function estimate(r: Rules, side: Side, price: string, amount: string, balance?: string) {
  const valid = (s: string) => /^\d{1,20}(\.\d{1,18})?$/.test(s) && new D(s).gt(0)
  if (!valid(price) || !valid(amount)) return { error: '请输入正数，最多 20 位整数和 18 位小数' }
  const p = new D(price),
    a = new D(amount),
    step = new D(r.amount_step),
    buy = side === 'buy'
  if (+r.price_tick > 0 && !p.mod(r.price_tick).isZero())
    return { error: '价格须为 ' + r.price_tick + ' 的整数倍' }
  let qty = buy ? a.div(p).toDP(18, Decimal.ROUND_DOWN) : a
  if (step.gt(0)) {
    if (!buy && !qty.mod(step).isZero()) return { error: '数量须为 ' + step + ' 的整数倍' }
    qty = qty.minus(qty.mod(step))
  }
  if (qty.isZero() || qty.lt(r.min_volume) || (+r.max_volume > 0 && qty.gt(r.max_volume)))
    return { error: '数量超出交易范围，请检查限额' }
  const value = qty.mul(p)
  const fee = (buy ? a : value).mul(buy ? r.buy_fee_rate : r.sell_fee_rate).toDP(18)
  const cost = buy ? a.add(fee) : qty
  return {
    qty: qty.toFixed(),
    fee: fee.toFixed(),
    receive: buy ? qty.toFixed() : value.sub(fee).toDP(18).toFixed(),
    error: balance !== undefined && cost.gt(balance) ? '可用余额不足（含手续费）' : '',
  }
}
export function payload(order_side: Side, price: string, amount: string) {
  return {
    symbol,
    order_side,
    order_type: 'limit',
    price,
    amount,
    is_sim: true,
    client_id: Date.now() * 4096 + (crypto.getRandomValues(new Uint16Array(1))[0]! % 4096),
  }
}
export async function balances() {
  return (await api<{ accounts: Balance[] }>('accounts')).accounts ?? []
}
export async function initFunds() {
  return api('accounts/simulation/init', {})
}
