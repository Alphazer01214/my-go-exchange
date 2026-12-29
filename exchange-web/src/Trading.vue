<script setup lang="ts">
import { POLL_MS } from './constant/api'
import {
  INSTRUMENT,
  MARK_MAX_AGE_MS,
  TICKER_MAX_AGE_MS,
  BOOK,
  BOOK_MODES,
  BOOK_SIDES,
  BOOK_ROWS,
} from './constant/trading'
import { computed, ref, onScopeDispose } from 'vue'
import { RefreshCw, ArrowUpRight, ArrowDownRight, Activity } from '@lucide/vue'
import { fmt, date, session } from './api'
import { useMarket } from './market'
import { symbol, instruments, catalogError, loadInstruments, type Instrument } from './catalog'
import PerpetualTicket from './PerpetualTicket.vue'
import Positions from './Positions.vue'
import { useContract } from './contract'
import Chart from './Chart.vue'
import Ticket from './Ticket.vue'
import Records from './Records.vue'
const props = defineProps<{ instrument: Instrument }>()
const { data, ticker, loading, refresh, live, ordersLive, stream } = useMarket(props.instrument)
const { base_asset: base, quote_asset: quote, is_sim: isSim } = props.instrument
const contract = props.instrument.type === INSTRUMENT.perpetual
const price = ref(''),
  revision = ref(0),
  now = ref(Date.now())
const timer = setInterval(() => (now.value = Date.now()), POLL_MS.clock)
onScopeDispose(() => clearInterval(timer))
const contractState = useContract(props.instrument, revision, stream)
const markStale = computed(
  () =>
    !data.value.mark ||
    data.value.mark.stale ||
    now.value - data.value.mark.mark_at > MARK_MAX_AGE_MS,
)
const refreshAll = () => {
  void loadInstruments()
  void refresh()
  revision.value++
}
const change = computed(() =>
  ticker.value?.open ? (ticker.value.close / ticker.value.open - 1) * 100 : undefined,
)
const stale = computed(() => ticker.value && now.value - ticker.value.update_at > TICKER_MAX_AGE_MS)
const rising = computed(() => (change.value ?? 0) >= 0)
const book = ref<(typeof BOOK_MODES)[number]>(BOOK.all)
const depth = computed(() => {
  function side(key: (typeof BOOK_SIDES)[number]) {
    let total = 0
    return (data.value.plate?.[key]?.items ?? [])
      .slice(0, book.value === BOOK.all ? BOOK_ROWS / 2 : BOOK_ROWS)
      .map((i) => ({ ...i, total: (total += Number(i.amount)) }))
  }
  const bid = side(BOOK.bid),
    ask = side(BOOK.ask)
  const max = Math.max(bid.at(-1)?.total || 0, ask.at(-1)?.total || 0, 1e-9)
  return { bid, ask: ask.reverse(), max }
})
</script>
<template>
  <section class="summary">
    <div class="pair">
      <select aria-label="交易品种" v-model="symbol">
        <option v-for="i in instruments" :key="i.symbol" :value="i.symbol">
          {{ i.symbol }} ·
          {{ i.type === INSTRUMENT.perpetual ? '永续' : i.is_sim ? '模拟' : '现货' }}
        </option>
      </select>
    </div>
    <div :class="rising ? 'green' : 'red'">
      <b>{{ fmt(ticker?.close) }}</b><span v-if="change != null"
        >{{ rising ? '+' : '' }}{{ fmt(change) }}%</span
      >
    </div>
    <div
      v-for="(v, k) in {
        '24h 最高': ticker?.high,
        '24h 最低': ticker?.low,
        ['24h 成交量 (' + base + ')']: ticker?.volume,
        ['24h 成交额 (' + quote + ')']: ticker?.turnover,
      }"
      :key="k"
    >
      <small>{{ k }}</small>{{ fmt(v) }}
    </div>
    <button
      class="push"
      :class="{
        amber: !ticker || stale || !live || (!!session && !ordersLive),
      }"
      @click="refreshAll"
      :title="ticker ? date(ticker.update_at) : '刷新行情'"
    >
      <Activity :size="16" />{{
        loading
          ? '连接中'
          : !ticker
            ? live
              ? '已连接 · 暂无成交'
              : '暂无报价'
            : (stale ? '历史快照 ' : live ? '实时 ' : 'HTTP 轮询 ') +
              new Date(ticker.update_at).toLocaleTimeString('zh-CN')
      }}<span v-if="session && !ordersLive">订单轮询</span><RefreshCw :size="13" />
    </button>
  </section>
  <p class="amber" v-if="catalogError">{{ catalogError }}</p>
  <section v-if="contract" class="mark-strip">
    <span
      >标记价格 <strong>{{ fmt(data.mark?.mark_price) }}</strong></span
    >
    <span
      >资金费率
      <b>{{ data.mark ? fmt(Number(data.mark.funding_fee_rate) * 100, 4) + '%' : '—' }}</b></span
    >
    <span>下次结算 {{ data.mark?.next_funding_at ? date(data.mark.next_funding_at) : '—' }}</span>
    <span :class="markStale ? 'amber' : 'green'">{{
      markStale ? '报价过期 · 暂停下单' : '标记价正常'
    }}</span>
  </section>
  <div class="workspace">
    <Chart :base="base" :bars="data.bars" />
    <section class="book">
      <div class="tabs">
        <strong>订单簿</strong
        ><button
          v-for="mode in BOOK_MODES"
          :key="mode"
          :class="{ active: book === mode, push: mode === BOOK.all }"
          @click="book = mode"
        >
          {{ mode === BOOK.all ? '全部' : mode === BOOK.bid ? '买盘' : '卖盘' }}
        </button>
      </div>
      <div class="three">
        <small>价格 ({{ quote }})</small><small>数量 ({{ base }})</small
        ><small>累计 ({{ base }})</small>
      </div>
      <template v-for="side in BOOK_SIDES" :key="side">
        <button
          v-if="side === BOOK.bid"
          class="mid"
          :class="rising ? 'green' : 'red'"
          @click="ticker && (price = String(ticker.close))"
        >
          {{ fmt(ticker?.close) }}<ArrowUpRight v-if="rising" :size="18" /><ArrowDownRight
            v-else
            :size="18"
          />
        </button>
        <template v-if="book === BOOK.all || side === book">
          <button
            v-for="i in depth[side]"
            :key="i.price"
            class="three level"
            @click="price = i.price"
          >
            <i
              :style="{
                width: (i.total / depth.max) * 100 + '%',
                background: side === BOOK.bid ? 'var(--green)' : 'var(--red)',
              }"
            ></i>
            <span :class="side === BOOK.bid ? 'green' : 'red'">{{ fmt(i.price) }}</span><span>{{
              fmt(i.amount, 5)
            }}</span
            ><span>{{ fmt(i.total, 5) }}</span>
          </button>
          <div class="empty" v-if="!depth[side].length">
            暂无{{ side === BOOK.bid ? '买' : '卖' }}盘
          </div>
        </template>
      </template>
    </section>
    <PerpetualTicket
      v-if="contract"
      v-model="price"
      :rules="instrument"
      :state="contractState"
      :mark="data.mark"
      :stale="markStale || !!catalogError"
      @changed="revision++"
    />
    <Ticket
      v-else
      v-model="price"
      :rules="instrument"
      :disabled="!!catalogError || (isSim && (!!stale || !ticker))"
      :quote="ticker?.close"
      :revision="revision"
      @changed="revision++"
    />
    <div class="records">
      <Positions v-if="contract && session" :instrument="instrument" :state="contractState" />
      <Records :instrument="instrument" :revision="revision" @changed="revision++" />
    </div>
    <section class="prints">
      <div class="tabs"><strong>最新成交</strong><small>公开市场</small></div>
      <div class="three">
        <small>价格 ({{ quote }})</small><small>数量 ({{ base }})</small><small>时间 (UTC)</small>
      </div>
      <div v-for="(t, i) in data.prints" :key="t.trade_id" class="three">
        <span :class="t.price >= (data.prints[i + 1]?.price ?? 0) ? 'green' : 'red'">{{
          fmt(t.price)
        }}</span><span>{{ fmt(t.amount, 5) }}</span
        ><span>{{ new Date(t.timestamp).toISOString().slice(11, 19) }}</span>
      </div>
      <div class="empty" v-if="!data.prints.length">暂无成交</div>
    </section>
  </div>
</template>
