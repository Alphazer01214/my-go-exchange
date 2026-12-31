<script setup lang="ts">
import {status as opening,begin,revision as fundRevision,fundsError,refreshStatus} from './funds' 
import { AUTH } from './constant/api'
import { SIDE, NUMBER_LENGTH, QUICK_AMOUNTS, BUDGET_SCALE } from './constant/trading'
import { useOrderSync } from './stream'
import { ref, computed, watch } from 'vue'
import { Wallet, Info } from '@lucide/vue'
import { api, session, auth, notify } from './api'
import { D, estimate, payload, balances, initFunds, type Side, type Balance } from './orders'
import type { Instrument } from './catalog'
const props = defineProps<{
  rules: Instrument
  disabled: boolean
  quote?: number
  revision: number
}>()
const { base_asset: base, quote_asset: quoteAsset, is_sim: isSim } = props.rules
const emit = defineEmits(['changed'])
const price = defineModel<string>({ required: true })
const side = ref<Side>(SIDE.buy),
  amount = ref(''),
  busy = ref(false),
  accounts = ref<Balance[]>(),
  error = ref('')
const buy = computed(() => side.value === SIDE.buy),
  asset = computed(() => (buy.value ? quoteAsset : base))
const available = computed(
  () =>
    accounts.value?.find((a) => a.asset === asset.value)?.available ??
    (accounts.value ? '0' : undefined),
)
const result = computed(
  () =>
    props.rules && estimate(props.rules, side.value, price.value, amount.value, available.value),
)
let version = 0
async function load() {
  if (!session.value) return
  const id = ++version
  try {
    const rows = await balances(isSim)
    if (id === version) {
      accounts.value = rows
      error.value = ''
    }
  } catch (e) {
    if (id === version) {
      accounts.value = undefined
      error.value = (e as Error).message
    }
  }
}
useOrderSync(load)
watch(() => props.revision, load)
watch(fundRevision,load)
watch(side, () => (amount.value = ''))
function percent(n: number) {
  if (!available.value || !props.rules) return
  const r = props.rules
  let a = new D(available.value).mul(n).div(100)
  if (buy.value) a = a.div(new D(1).add(r.buy_fee_rate)).toDP(BUDGET_SCALE, D.ROUND_DOWN)
  else if (+r.amount_step) a = a.minus(a.mod(r.amount_step))
  amount.value = a.toFixed()
}
let retry: ReturnType<typeof payload> | undefined
async function submit() {
  if (!session.value) {
    auth.value = AUTH.login
    return
  }
  if (!isSim&&!opening.value?.spot_opened)return
  if (busy.value || props.disabled || !result.value || result.value.error || !accounts.value) return
  busy.value = true
  const req = payload(props.rules, side.value, price.value, amount.value)
  if (
    retry &&
    retry.amount === req.amount &&
    retry.price === req.price &&
    retry.order_side === req.order_side
  )
    req.client_id = retry.client_id
  retry = req
  try {
    await api('exchange/order/place/spot', req)
    retry = undefined
    amount.value = ''
    notify('委托已受理，请在订单中查看成交状态')
  } catch (e) {
    notify((e as Error).message + '，请核对委托记录')
  } finally {
    busy.value = false
    emit('changed')
  }
}
async function claim() {
  busy.value = true
  try {
    await initFunds()
    notify('已查询或领取初始资金')
    await load()
  } catch (e) {
    notify((e as Error).message)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="ticket">
    <div class="tabs">
      <strong>现货下单</strong
      ><small class="push">限价单 <Info :size="13" title="现货限价单，买入金额为计价预算" /></small>
    </div>
    <form @submit.prevent="submit">
      <div class="switch">
        <button type="button" :disabled="busy" :class="{ purchase: buy }" @click="side = SIDE.buy">
          买入</button
        ><button type="button" :disabled="busy" :class="{ sale: !buy }" @click="side = SIDE.sell">
          卖出
        </button>
      </div>
      <div class="row">
        <small><Wallet :size="14" /> 可用</small>{{ available ?? '—' }}
        {{ asset }}
        <button type="button" class="green" v-if="!isSim&&session" @click="begin('transfer',asset,'funding','spot')">划转</button>
      </div>
      <button
        v-if="isSim && accounts && !accounts.some((a) => a.asset === quoteAsset)"
        class="green"
        type="button"
        :disabled="busy"
        @click="claim"
      >
        领取模拟资金
      </button>
      <label
        ><span class="row"
          >委托价格<button
            class="green"
            type="button"
            :disabled="busy || !quote"
            @click="price = String(quote)"
          >
            最新价
          </button></span
        >
        <span class="field"
          ><input
            v-model.trim="price"
            inputmode="decimal"
            placeholder="0.00"
            :maxlength="NUMBER_LENGTH"
            :disabled="busy"
          />{{ quoteAsset }}</span
        ></label
      >
      <label
        >{{ buy ? '买入预算' : '卖出数量'
        }}<span class="field"
          ><input
            v-model.trim="amount"
            inputmode="decimal"
            placeholder="0.00"
            :maxlength="NUMBER_LENGTH"
            :disabled="busy"
          />{{ asset }}</span
        ></label
      >
      <div class="row portions">
        <button
          v-for="n in QUICK_AMOUNTS"
          :key="n"
          type="button"
          :disabled="busy || !rules || !Number(available)"
          @click="percent(n)"
        >
          {{ n }}%
        </button>
      </div>
      <small class="row"
        >预计获得<span>{{ result?.receive ?? '—' }} {{ buy ? base : quoteAsset }}</span></small
      >
      <small class="row"
        >{{ buy ? '预留' : '预计' }}手续费<span
          >{{ result?.fee ?? '—' }} {{ quoteAsset }}</span
        ></small
      >
      <small v-if="error || (amount && price && result?.error)" class="red">{{
        error || result?.error
      }}</small>
      <small v-else-if="disabled" class="amber">行情或交易规则暂不可用</small>
      <small v-else-if="rules"
        >最小数量 {{ rules.min_volume }} {{ base }} · 价格精度 {{ rules.price_tick }}</small
      >
      <small v-else class="amber">{{ '交易规则暂不可用' }}</small>
      <button v-if="session&&!isSim&&!opening" type="button" class="primary wide" @click="refreshStatus">{{fundsError?'重试账户查询':'查询账户中…'}}</button>
      <button v-else-if="session&&!isSim&&!opening?.spot_opened" type="button" class="primary wide" @click="begin('open')">立即开户</button>
      <button v-else-if="session&&!isSim&&available!==undefined&&!Number(available)" type="button" class="primary wide" @click="begin('transfer',asset,'funding','spot')">划转至现货</button>
      <button v-else
        :class="['wide', buy ? 'purchase' : 'sale']"
        :disabled="busy || (!!session && (!result || !!result.error || !accounts || disabled))"
      >
        {{ busy ? '处理中…' : !session ? '登录后交易' : (buy ? '买入 ' : '卖出 ') + base }}
      </button>
    </form>
  </section>
</template>
