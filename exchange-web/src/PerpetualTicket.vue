<script setup lang="ts">
import {status as opening,begin,revision as fundRevision,fundsError,refreshStatus} from './funds' 
import { AUTH } from './constant/api'
import {
  SIDE,
  POSITION,
  MARGIN,
  BASE_UNIT,
  DECIMAL_SCALE,
  NUMBER_LENGTH,
  NUMBER_PATTERN,
  DEFAULT_LEVERAGE,
  SHORT_ENTRY_FACTOR,
} from './constant/trading'
import { ref, computed, watch } from 'vue'
import { session, auth, api, notify, fmt } from './api'
import { D, payload, type Side } from './orders'
import type { ContractState } from './contract'
import type { Instrument } from './catalog'
import type { Mark } from './market'
const props = defineProps<{
  rules: Instrument
  state: ContractState
  mark?: Mark
  stale: boolean
}>()
const emit = defineEmits(['changed'])
watch(fundRevision,()=>emit('changed'))
const price = defineModel<string>({ required: true })
const closing = ref(false),
  side = ref<(typeof POSITION)[keyof typeof POSITION]>(POSITION.long),
  mode = ref<string>(MARGIN.isolated),
  lev = ref<string>(DEFAULT_LEVERAGE),
  amount = ref(''),
  busy = ref(false)
const position = computed(() =>
  props.state.positions.find((p) => p.position_side === side.value && Number(p.amount) !== 0),
)
const intent = computed(
  () => (closing.value ? '平' : '开') + (side.value === POSITION.long ? '多' : '空'),
)
const direction = computed<Side>(() =>
  (side.value === POSITION.long) !== closing.value ? SIDE.buy : SIDE.sell,
)
const leverage = computed(() => position.value?.leverage ?? lev.value)
const marginMode = computed(() => position.value?.margin_mode ?? mode.value)
watch([side, closing], () => {
  amount.value = ''
})
const estimate = computed(() => {
  const r = props.rules
  const valid = (s: string) => NUMBER_PATTERN.test(s) && new D(s).gt(0)
  if (!valid(price.value) || !valid(amount.value) || !valid(leverage.value))
    return { error: '请输入有效的价格、数量和杠杆' }
  const p = new D(price.value),
    qty = new D(amount.value),
    l = new D(leverage.value)
  if (l.lt(1) || l.gt(r.max_leverage)) return { error: '杠杆超出范围' }
  if (!p.mod(r.price_tick).isZero()) return { error: '价格步长 ' + r.price_tick }
  if (!qty.mod(r.amount_step).isZero() || qty.lt(r.min_volume) || qty.gt(r.max_volume))
    return { error: '请检查数量步长和下单限额' }
  if (closing.value && qty.gt(new D(position.value?.amount ?? 0).abs()))
    return { error: '超过持仓数量' }
  const value = qty.mul(p),
    bound = !closing.value && side.value === POSITION.short ? value.mul(SHORT_ENTRY_FACTOR) : value
  const margin = closing.value ? new D(0) : bound.div(l).toDP(DECIMAL_SCALE)
  const fee = bound
    .mul(direction.value === SIDE.buy ? r.buy_fee_rate : r.sell_fee_rate)
    .toDP(DECIMAL_SCALE)
  const error =
    !closing.value && margin.add(fee).gt(props.state.risk?.available_to_open ?? 0)
      ? '可用保证金不足'
      : ''
  return { margin: margin.toFixed(), fee: fee.toFixed(), error }
})
const blocked = computed(
  () =>
    props.stale ||
    !!props.state.error ||
    !!estimate.value.error ||
    !!position.value?.liquidating ||
    !props.state.account,
)
let retry: { key: string; id: number } | undefined
async function submit() {
  if (!session.value) {
    auth.value = AUTH.login
    return
  }
  if (!opening.value?.contract_opened||busy.value || blocked.value) return
  const req = {
    ...payload(props.rules, direction.value, price.value, amount.value),
    position_side: side.value,
    position_margin_mode: marginMode.value,
    amount_unit: BASE_UNIT,
    leverage: leverage.value,
  }
  const key = JSON.stringify({ ...req, client_id: 0 })
  if (retry?.key === key) req.client_id = retry.id
  retry = { key, id: req.client_id }
  busy.value = true
  try {
    await api('exchange/order/place/perpetual', req)
    amount.value = ''
    retry = undefined
    notify(intent.value + '委托已受理')
  } catch (e) {
    notify((e as Error).message + '，请核对委托记录')
  } finally {
    busy.value = false
    emit('changed')
  }
}
</script>
<template>
  <section class="ticket contract-ticket">
    <div class="tabs">
      <strong>永续下单</strong><small class="push">限价单 · {{ rules.quote_asset }} 结算</small>
    </div>
    <form @submit.prevent="submit">
      <div class="switch">
        <button
          type="button"
          :disabled="busy"
          :class="{ selected: !closing }"
          @click="closing = false"
        >
          开仓</button
        ><button
          type="button"
          :disabled="busy"
          :class="{ selected: closing }"
          @click="closing = true"
        >
          平仓
        </button>
      </div>
      <div class="switch">
        <button
          type="button"
          :disabled="busy"
          :class="{ purchase: side === POSITION.long }"
          @click="side = POSITION.long"
        >
          多仓</button
        ><button
          type="button"
          :disabled="busy"
          :class="{ sale: side === POSITION.short }"
          @click="side = POSITION.short"
        >
          空仓
        </button>
      </div>
      <div class="row">
        <select
          aria-label="保证金模式"
          :value="marginMode"
          :disabled="busy || !!position"
          @change="mode = ($event.target as HTMLSelectElement).value"
        >
          <option :value="MARGIN.isolated">逐仓</option>
          <option :value="MARGIN.cross">全仓</option>
        </select>
        <label class="row"
          >杠杆
          <input
            aria-label="杠杆"
            :value="leverage"
            inputmode="decimal"
            :disabled="busy || !!position"
            @input="lev = ($event.target as HTMLInputElement).value"
          />×</label
        >
      </div>
      <div class="row">
        <small>{{ closing ? '持仓数量' : '可开仓资金' }}</small>{{
          closing ? Math.abs(Number(position?.amount ?? 0)) : fmt(state.risk?.available_to_open)
        }}
        {{ closing ? rules.base_asset : rules.quote_asset }}
        <button v-if="session&&!closing" type="button" class="green" @click="begin('transfer',rules.quote_asset,'funding','contract')">划转</button>
      </div>
      <label
        ><span class="row"
          >委托价格<button
            type="button"
            class="green"
            :disabled="busy || stale || !mark"
            @click="
              price = new D(mark!.mark_price)
                .div(rules.price_tick)
                .round()
                .mul(rules.price_tick)
                .toFixed()
            "
          >
            标记价
          </button></span
        >
        <span class="field"
          ><input
            aria-label="委托价格"
            v-model.trim="price"
            :disabled="busy"
            placeholder="0.00"
            inputmode="decimal"
            :maxlength="NUMBER_LENGTH"
          />{{ rules.quote_asset }}</span
        ></label
      >
      <label
        >委托数量<span class="field"
          ><input
            aria-label="委托数量"
            v-model.trim="amount"
            :disabled="busy"
            :placeholder="rules.amount_step"
            inputmode="decimal"
            :maxlength="NUMBER_LENGTH"
          />{{ rules.base_asset }}</span
        ></label
      >
      <small class="row"
        >预留保证金<span>{{ estimate.margin ?? '—' }} {{ rules.quote_asset }}</span></small
      >
      <small class="row"
        >预估手续费<span>{{ estimate.fee ?? '—' }} {{ rules.quote_asset }}</span></small
      >
      <small
        class="amber"
        v-if="stale || state.error || position?.liquidating || (price && amount && estimate.error)"
        >{{
          stale
            ? '标记价或交易规则失效'
            : state.error || (position?.liquidating ? '强平中' : estimate.error)
        }}</small
      >
      <button v-if="session&&!opening" type="button" class="primary wide" @click="refreshStatus">{{fundsError?'重试账户查询':'查询账户中…'}}</button>
      <button v-else-if="session&&!opening?.contract_opened" type="button" class="primary wide" @click="begin('contract')">开通合约交易</button>
      <button v-else-if="session&&!closing&&state.account&&!Number(state.account.available)" type="button" class="primary wide" @click="begin('transfer',rules.quote_asset,'funding','contract')">划转保证金</button>
      <button v-else
        :class="['wide', direction === SIDE.buy ? 'purchase' : 'sale']"
        :disabled="busy || (!!session && blocked)"
      >
        {{ busy ? '处理中…' : !session ? '登录后交易' : intent + ' ' + rules.base_asset }}
      </button>
    </form>
  </section>
</template>
