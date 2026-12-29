<script setup lang="ts">
import { PAGE_SIZE, AUTH } from './constant/api'
import { SIDE, POSITION, ORDER_TYPE, STATUS, OPEN_STATUSES } from './constant/trading'
import { RECORD_TABS, STATUS_NAMES } from './constant/display'
import { watch, ref } from 'vue'
import { ClipboardList } from '@lucide/vue'
import { api, auth, session, date, notify } from './api'
import type { Instrument } from './catalog'
import { D } from './orders'
import { useOrderSync, type Order } from './stream'
interface Trade {
  order_id: string
  trade_id: string
  price: string
  order_side: string
  timestamp: number
  amount: string
  fee: string
}
const props = defineProps<{ instrument: Instrument; revision: number }>(),
  emit = defineEmits(['changed'])
const { symbol, base_asset: base, quote_asset: quote, is_sim: isSim } = props.instrument
const query = 'symbol=' + encodeURIComponent(symbol) + '&is_sim=' + isSim
const tab = ref(0),
  orders = ref<Order[]>([]),
  trades = ref<Trade[]>([]),
  detail = ref<Order>(),
  page = ref(1),
  total = ref(0),
  error = ref(''),
  busy = ref(false)
let id = 0
async function load() {
  if (!session.value) return
  const seq = ++id
  const params = '?' + query + '&size=' + PAGE_SIZE + '&page=' + page.value
  try {
    let rows: Order[] = [],
      fills: Trade[] = [],
      count = 0
    if (detail.value || tab.value === 3) {
      const path = detail.value ? 'order/' + detail.value.order_id + '/' : ''
      const [res, current] = await Promise.all([
        api<{ trades: Trade[]; total: number }>('exchange/' + path + 'trades' + params),
        detail.value
          ? api<Order>('exchange/order/' + detail.value.order_id + '?is_sim=' + isSim)
          : undefined,
      ])
      if (current && id === seq) detail.value = current
      fills = res.trades
      count = res.total
    } else if (tab.value === 1) {
      const res = await api<{ orders: Order[]; total: number }>('exchange/order/history' + params)
      rows = res.orders
      count = res.total
    } else
      rows = await api<Order[]>(
        'exchange/order/' + (tab.value === 0 ? 'open' : 'cancelled') + params,
      )
    if (id === seq) {
      orders.value = rows ?? []
      trades.value = fills ?? []
      total.value = count
      error.value = ''
    }
  } catch (e) {
    if (id === seq) error.value = (e as Error).message
  }
}
function select(i: number, o?: Order) {
  tab.value = i
  detail.value = o
  page.value = 1
  orders.value = []
  trades.value = []
  total.value = 0
  load()
}
useOrderSync(load, (o) => {
  if (o.symbol !== symbol || o.is_simulation !== isSim) return
  // A delayed placement event must never resurrect a settled order.
  if (o.status === STATUS.new) return
  const previous =
    detail.value?.order_id === o.order_id
      ? detail.value
      : orders.value.find((row) => row.order_id === o.order_id)
  if (previous && (!OPEN_STATUSES.includes(previous.status) || previous.updated_at > o.updated_at))
    return
  id++
  if (detail.value?.order_id === o.order_id) detail.value = o
  const index = orders.value.findIndex((row) => row.order_id === o.order_id)
  if (index < 0) return
  if (tab.value === 0 && o.status !== STATUS.partial) orders.value.splice(index, 1)
  else orders.value[index] = o
})
watch(() => props.revision, load)
async function cancel(o?: Order) {
  if (!o && !confirm('撤销全部 ' + symbol + ' 活动委托？')) return
  busy.value = true
  try {
    await api(
      'exchange/order/' + (o ? 'cancel' : 'cancel-all'),
      o ? { order_id: o.order_id, is_sim: isSim } : { symbol, is_sim: isSim },
    )
    notify('撤单请求已受理，最终状态以结算为准')
    emit('changed')
  } catch (e) {
    notify((e as Error).message)
  } finally {
    busy.value = false
  }
}
function goPage(n: number) {
  page.value = n
  load()
}
</script>
<template>
  <section class="order-list">
    <div class="tabs">
      <button
        v-for="(name, i) in RECORD_TABS"
        :key="name"
        :class="{ active: tab === i }"
        @click="select(i)"
      >
        {{ name }}</button><button
        v-if="!tab && orders.length"
        class="push red"
        :disabled="busy"
        @click="cancel()"
      >
        全部撤单
      </button>
    </div>
    <div v-if="!session" class="empty">
      <ClipboardList :size="28" /><span
        ><button class="green" @click="auth = AUTH.login">登录</button> 后查看{{
          RECORD_TABS[tab]
        }}</span
      >
    </div>
    <template v-else>
      <button class="green" v-if="detail" @click="select(tab)">← 返回</button>
      <p v-if="detail">
        订单 {{ detail.order_id }} · {{ STATUS_NAMES[detail.status] }} · 已成交
        {{ new D(detail.base_amount).minus(detail.remain_amount).toFixed() }} /
        {{ detail.base_amount }} {{ base }}
      </p>
      <p v-if="error" class="red">{{ error }}</p>
      <div v-else-if="!orders.length && !trades.length" class="empty">
        暂无{{ detail ? '成交记录' : RECORD_TABS[tab] }}
      </div>
      <div v-else class="scroll">
        <table>
          <thead>
            <tr>
              <th>时间</th>
              <th>方向</th>
              <th>价格 ({{ quote }})</th>
              <th>数量 ({{ base }})</th>
              <th v-if="orders.length">已成交</th>
              <th>手续费</th>
              <th v-if="orders.length">状态</th>
              <th>订单</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="o in orders" :key="o.order_id">
              <td>{{ date(o.created_at) }}</td>
              <td :class="o.order_side === SIDE.buy ? 'green' : 'red'">
                {{
                  o.order_type === ORDER_TYPE.liquidation
                    ? '强平'
                    : o.position_side === POSITION.long
                      ? o.order_side === SIDE.buy
                        ? '开多'
                        : '平多'
                      : o.position_side === POSITION.short
                        ? o.order_side === SIDE.sell
                          ? '开空'
                          : '平空'
                        : o.order_side === SIDE.buy
                          ? '买入'
                          : '卖出'
                }}
              </td>
              <td>{{ o.price }}</td>
              <td>{{ o.base_amount }}</td>
              <td>
                {{ new D(o.base_amount).minus(o.remain_amount).toFixed() }}
              </td>
              <td>{{ o.fee }}</td>
              <td>{{ STATUS_NAMES[o.status] ?? o.status }}</td>
              <td>
                <button class="green" @click="select(tab, o)">明细</button
                ><button
                  v-if="o.order_type !== ORDER_TYPE.liquidation && OPEN_STATUSES.includes(o.status)"
                  :disabled="busy"
                  @click="cancel(o)"
                >
                  撤单
                </button>
              </td>
            </tr>
            <tr v-for="t in trades" :key="t.trade_id">
              <td>{{ date(t.timestamp) }}</td>
              <td>{{ t.order_side === SIDE.buy ? '买入' : '卖出' }}</td>
              <td>{{ t.price }}</td>
              <td>{{ t.amount }}</td>
              <td>{{ t.fee }}</td>
              <td>{{ t.order_id }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="total > PAGE_SIZE" class="pager">
        <button :disabled="page === 1" @click="goPage(page - 1)">上一页</button>{{ page
        }}<button :disabled="page * PAGE_SIZE >= total" @click="goPage(page + 1)">下一页</button>
      </div>
    </template>
  </section>
</template>
