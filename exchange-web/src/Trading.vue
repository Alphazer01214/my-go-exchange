<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RefreshCw, ArrowUpRight, ArrowDownRight, Activity } from '@lucide/vue'
import { fmt, date, session } from './api'
import { useMarket, symbol } from './market'
import Chart from './Chart.vue'
import Ticket from './Ticket.vue'
import Records from './Records.vue'
const { data, rules, ticker, demo, loading, refresh, live, ordersLive } = useMarket()
const price = ref(''),
  revision = ref(0)
watch(demo, () => (price.value = ''))
const change = computed(() =>
  ticker.value?.open ? (ticker.value.close / ticker.value.open - 1) * 100 : undefined,
)
const stale = computed(() => ticker.value && Date.now() - ticker.value.update_at > 60000)
const rising = computed(() => (change.value ?? 0) >= 0)
const book = ref<'all' | 'bid' | 'ask'>('all')
const depth = computed(() => {
  function side(key: 'bid' | 'ask') {
    let total = 0
    return (data.value.plate?.[key]?.items ?? [])
      .slice(0, book.value === 'all' ? 8 : 16)
      .map((i) => ({ ...i, total: (total += Number(i.amount)) }))
  }
  const bid = side('bid'),
    ask = side('ask')
  const max = Math.max(bid.at(-1)?.total || 0, ask.at(-1)?.total || 0, 1e-9)
  return { bid, ask: ask.reverse(), max }
})
</script>
<template>
  <section class="summary">
    <div class="pair">
      <i>₿</i><strong>{{ symbol }}</strong
      ><small>现货</small>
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
        '24h 成交量 (BTC)': ticker?.volume,
        '24h 成交额 (USDT)': ticker?.turnover,
      }"
      :key="k"
    >
      <small>{{ k }}</small>{{ fmt(v) }}
    </div>
    <button
      class="push"
      :class="{ amber: demo || !ticker || stale || !live || (!!session && !ordersLive) }"
      @click="refresh"
      :title="ticker && !demo ? date(ticker.update_at) : '刷新行情'"
    >
      <Activity :size="16" />{{
        loading
          ? '连接中'
          : demo
            ? '离线示例 · 只读'
            : !ticker
              ? '暂无报价'
              : (stale ? '历史快照 ' : live ? '实时 ' : 'HTTP 轮询 ') +
                new Date(ticker.update_at).toLocaleTimeString('zh-CN')
      }}<span v-if="session && !ordersLive">订单轮询</span><RefreshCw :size="13" />
    </button>
  </section>
  <div class="workspace">
    <Chart :key="String(demo)" :bars="data.bars" />
    <section class="book">
      <div class="tabs">
        <strong>订单簿</strong
        ><button
          v-for="mode in ['all', 'bid', 'ask'] as const"
          :key="mode"
          :class="{ active: book === mode, push: mode === 'all' }"
          @click="book = mode"
        >
          {{ mode === 'all' ? '全部' : mode === 'bid' ? '买盘' : '卖盘' }}
        </button>
      </div>
      <div class="three">
        <small>价格 (USDT)</small><small>数量 (BTC)</small><small>累计 (BTC)</small>
      </div>
      <template v-for="side in ['ask', 'bid'] as const" :key="side">
        <button
          v-if="side === 'bid'"
          class="mid"
          :class="rising ? 'green' : 'red'"
          @click="ticker && (price = String(ticker.close))"
        >
          {{ fmt(ticker?.close) }}<ArrowUpRight v-if="rising" :size="18" /><ArrowDownRight
            v-else
            :size="18"
          />
        </button>
        <template v-if="book === 'all' || side === book">
          <button
            v-for="i in depth[side]"
            :key="i.price"
            class="three level"
            @click="price = i.price"
          >
            <i
              :style="{
                width: (i.total / depth.max) * 100 + '%',
                background: side === 'bid' ? 'var(--green)' : 'var(--red)',
              }"
            ></i>
            <span :class="side === 'bid' ? 'green' : 'red'">{{ fmt(i.price) }}</span><span>{{
              fmt(i.amount, 5)
            }}</span
            ><span>{{ fmt(i.total, 5) }}</span>
          </button>
          <div class="empty" v-if="!depth[side].length">
            暂无{{ side === 'bid' ? '买' : '卖' }}盘
          </div>
        </template>
      </template>
    </section>
    <Ticket
      v-model="price"
      :rules="rules"
      :demo="demo"
      :quote="ticker?.close"
      :revision="revision"
      @changed="revision++"
    />
    <Records :revision="revision" @changed="revision++" />
    <section class="prints">
      <div class="tabs"><strong>最新成交</strong><small>公开市场</small></div>
      <div class="three">
        <small>价格 (USDT)</small><small>数量 (BTC)</small><small>时间 (UTC)</small>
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
