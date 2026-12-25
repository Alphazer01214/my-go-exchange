<script setup lang="ts">
import { watch, ref } from 'vue'
import { ClipboardList } from '@lucide/vue'
import { api, auth, session, date, notify } from './api'
import { symbol, query } from './market'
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
const props = defineProps<{ revision: number }>(),
  emit = defineEmits(['changed'])
const tabs = ['当前委托', '历史委托', '已撤委托', '我的成交']
const status: Record<string, string> = {
  new: '挂单中',
  partial: '部分成交',
  filled: '已成交',
  cancelled: '已撤销',
  rejected: '已拒绝',
}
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
  const params = '?' + query + '&size=20&page=' + page.value
  try {
    let rows: Order[] = [],
      fills: Trade[] = [],
      count = 0
    if (detail.value || tab.value === 3) {
      const path = detail.value ? 'order/' + detail.value.order_id + '/' : ''
      const [res, current] = await Promise.all([
        api<{ trades: Trade[]; total: number }>('exchange/' + path + 'trades' + params),
        detail.value ? api<Order>('exchange/order/' + detail.value.order_id) : undefined,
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
  if (o.symbol !== symbol) return
  // A delayed placement event must never resurrect a settled order.
  if (o.status === 'new') return
  const previous =
    detail.value?.order_id === o.order_id
      ? detail.value
      : orders.value.find((row) => row.order_id === o.order_id)
  if (
    previous &&
    (!['new', 'partial'].includes(previous.status) || previous.updated_at > o.updated_at)
  )
    return
  id++
  if (detail.value?.order_id === o.order_id) detail.value = o
  const index = orders.value.findIndex((row) => row.order_id === o.order_id)
  if (index < 0) return
  if (tab.value === 0 && o.status !== 'partial') orders.value.splice(index, 1)
  else orders.value[index] = o
})
watch(() => props.revision, load)
async function cancel(o?: Order) {
  if (!o && !confirm('撤销全部 BTC/USDT 活动委托？')) return
  busy.value = true
  try {
    await api(
      'exchange/order/' + (o ? 'cancel' : 'cancel-all'),
      o ? { order_id: o.order_id } : { symbol },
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
  <section class="records">
    <div class="tabs">
      <button
        v-for="(name, i) in tabs"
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
        ><button class="green" @click="auth = '登录'">登录</button> 后查看{{ tabs[tab] }}</span
      >
    </div>
    <template v-else>
      <button class="green" v-if="detail" @click="select(tab)">← 返回</button>
      <p v-if="detail">
        订单 {{ detail.order_id }} · {{ status[detail.status] }} · 已成交
        {{ new D(detail.base_amount).minus(detail.remain_amount).toFixed() }} /
        {{ detail.base_amount }} BTC
      </p>
      <p v-if="error" class="red">{{ error }}</p>
      <div v-else-if="!orders.length && !trades.length" class="empty">
        暂无{{ detail ? '成交记录' : tabs[tab] }}
      </div>
      <div v-else class="scroll">
        <table>
          <thead>
            <tr>
              <th>时间</th>
              <th>方向</th>
              <th>价格 (USDT)</th>
              <th>数量 (BTC)</th>
              <th v-if="orders.length">已成交</th>
              <th>手续费</th>
              <th v-if="orders.length">状态</th>
              <th>订单</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="o in orders" :key="o.order_id">
              <td>{{ date(o.created_at) }}</td>
              <td :class="o.order_side === 'buy' ? 'green' : 'red'">
                {{ o.order_side === 'buy' ? '买入' : '卖出' }}
              </td>
              <td>{{ o.price }}</td>
              <td>{{ o.base_amount }}</td>
              <td>{{ new D(o.base_amount).minus(o.remain_amount).toFixed() }}</td>
              <td>{{ o.fee }}</td>
              <td>{{ status[o.status] ?? o.status }}</td>
              <td>
                <button class="green" @click="select(tab, o)">明细</button
                ><button
                  v-if="['new', 'partial'].includes(o.status)"
                  :disabled="busy"
                  @click="cancel(o)"
                >
                  撤单
                </button>
              </td>
            </tr>
            <tr v-for="t in trades" :key="t.trade_id">
              <td>{{ date(t.timestamp) }}</td>
              <td>{{ t.order_side === 'buy' ? '买入' : '卖出' }}</td>
              <td>{{ t.price }}</td>
              <td>{{ t.amount }}</td>
              <td>{{ t.fee }}</td>
              <td>{{ t.order_id }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="total > 20" class="pager">
        <button :disabled="page === 1" @click="goPage(page - 1)">上一页</button>{{ page
        }}<button :disabled="page * 20 >= total" @click="goPage(page + 1)">下一页</button>
      </div>
    </template>
  </section>
</template>
