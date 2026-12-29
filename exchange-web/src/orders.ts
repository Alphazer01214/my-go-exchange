import {
  ACCOUNT,
  SIDE,
  ORDER_TYPE,
  DECIMAL_PRECISION,
  DECIMAL_SCALE,
  INTEGER_DIGITS,
  NUMBER_PATTERN,
  CLIENT_IDS_PER_MS,
} from './constant/trading'
import Decimal from 'decimal.js'
import type { Instrument } from './catalog'
type Rules = Pick<
  Instrument,
  | 'price_tick'
  | 'amount_step'
  | 'min_volume'
  | 'max_volume'
  | 'buy_fee_rate'
  | 'sell_fee_rate'
  | 'is_sim'
>
import { api } from './api'
export const D = Decimal.clone({ precision: DECIMAL_PRECISION })
export interface Balance {
  asset: string
  balance: string
  available: string
  frozen: string
  margin: string
  deficit: string
}
export type Side = (typeof SIDE)[keyof typeof SIDE]
export function estimate(r: Rules, side: Side, price: string, amount: string, balance?: string) {
  const valid = (s: string) => NUMBER_PATTERN.test(s) && new D(s).gt(0)
  if (!valid(price) || !valid(amount))
    return {
      error: '请输入正数，最多 ' + INTEGER_DIGITS + ' 位整数和 ' + DECIMAL_SCALE + ' 位小数',
    }
  const p = new D(price),
    a = new D(amount),
    step = new D(r.amount_step),
    buy = side === SIDE.buy
  if (+r.price_tick > 0 && !p.mod(r.price_tick).isZero())
    return { error: '价格须为 ' + r.price_tick + ' 的整数倍' }
  let qty = buy ? a.div(p).toDP(DECIMAL_SCALE, Decimal.ROUND_DOWN) : a
  if (step.gt(0)) {
    if (!buy && !qty.mod(step).isZero()) return { error: '数量须为 ' + step + ' 的整数倍' }
    qty = qty.minus(qty.mod(step))
  }
  if (qty.isZero() || qty.lt(r.min_volume) || (+r.max_volume > 0 && qty.gt(r.max_volume)))
    return { error: '数量超出交易范围，请检查限额' }
  const value = qty.mul(p)
  const budget = buy && r.is_sim ? a : value
  const fee = budget.mul(buy ? r.buy_fee_rate : r.sell_fee_rate).toDP(DECIMAL_SCALE)
  const cost = buy ? budget.add(fee) : qty
  return {
    qty: qty.toFixed(),
    fee: fee.toFixed(),
    receive: buy ? qty.toFixed() : value.sub(fee).toDP(DECIMAL_SCALE).toFixed(),
    error: balance !== undefined && cost.gt(balance) ? '可用余额不足（含手续费）' : '',
  }
}
export function payload(
  r: Pick<Instrument, 'symbol' | 'is_sim'>,
  order_side: Side,
  price: string,
  amount: string,
) {
  return {
    symbol: r.symbol,
    order_side,
    order_type: ORDER_TYPE.limit,
    price,
    amount,
    is_sim: r.is_sim,
    client_id:
      Date.now() * CLIENT_IDS_PER_MS +
      (crypto.getRandomValues(new Uint16Array(1))[0]! % CLIENT_IDS_PER_MS),
  }
}
export async function balances(isSim: boolean, kind: string = ACCOUNT.spot) {
  return (
    (await api<{ accounts: Balance[] }>('accounts?is_sim=' + isSim + '&type=' + kind)).accounts ??
    []
  )
}
export async function initFunds() {
  return api('accounts/simulation/init', {})
}
