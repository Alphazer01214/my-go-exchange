<script setup lang="ts">
import { PAGE_SIZE, AUTH, POLL_MS } from './constant/api'
import { INSTRUMENT, ACCOUNT } from './constant/trading'
import { ACCOUNT_TABS, TRANSACTION_NAMES } from './constant/display'
import { useOrderSync, useStream } from './stream'
import { ref, watch, computed, onScopeDispose } from 'vue'
import { current } from './catalog'
import { api, session, auth, date, notify, loadProfile } from './api'
import { balances, initFunds, type Balance } from './orders'
interface Entry {
  id: number
  asset: string
  tx_type: string
  amount: string
  balance: string
  fee: string
  message: string
  created_at: number
}
const tab = ref(
  current.value?.type === INSTRUMENT.perpetual
    ? ACCOUNT.contract
    : current.value?.is_sim === false
      ? ACCOUNT.spot
      : ACCOUNT.simulation,
)
const sim = computed(() => tab.value === ACCOUNT.simulation)
const kind = computed(() => (tab.value === ACCOUNT.contract ? ACCOUNT.contract : ACCOUNT.spot))
const rows = ref<Balance[]>([]),
  entries = ref<Entry[]>([]),
  page = ref(1),
  asset = ref(''),
  error = ref(''),
  busy = ref(false),
  total = ref(0)
if (session.value) loadProfile().catch((e) => notify(e.message))
let id = 0
async function load() {
  if (!session.value) return
  const seq = ++id
  try {
    const [list, res] = await Promise.all([
      balances(sim.value, kind.value),
      api<{ transactions: Entry[]; total: number }>(
        'accounts/transactions?is_sim=' +
          sim.value +
          '&type=' +
          kind.value +
          '&size=' +
          PAGE_SIZE +
          '&page=' +
          page.value +
          '&asset=' +
          encodeURIComponent(asset.value),
      ),
    ])
    if (id === seq) {
      rows.value = list
      entries.value = res.transactions ?? []
      total.value = res.total
      error.value = ''
    }
  } catch (e) {
    if (id === seq) error.value = (e as Error).message
  }
}
useOrderSync(load, undefined, useStream())
watch(tab, () => {
  asset.value = ''
  page.value = 1
  entries.value = []
  rows.value = []
  total.value = 0
  error.value = ''
  void load()
})
const timer = setInterval(() => {
  if (kind.value === ACCOUNT.contract && !document.hidden) void load()
}, POLL_MS.assets)
onScopeDispose(() => clearInterval(timer))
async function claim() {
  busy.value = true
  try {
    await initFunds()
    await load()
    notify('初始资金仅发放一次，已有余额不会重置')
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
  <div class="page">
    <h1>我的资产</h1>
    <div class="tabs asset-tabs">
      <button
        v-for="(name, key) in ACCOUNT_TABS"
        :key="key"
        :class="{ active: tab === key }"
        @click="tab = key"
      >
        {{ name }}
      </button>
    </div>
    <section v-if="!session" class="empty">
      <button class="primary" @click="auth = AUTH.login">登录查看资产</button>
    </section>
    <template v-else>
      <div class="row">
        <span
          >{{ session.member.username }} #{{ session.member.id }} · {{ session.member.email }}</span
        ><button v-if="sim" class="primary" :disabled="busy" @click="claim">
          领取初始资金（仅一次）
        </button>
      </div>
      <p class="red" v-if="error">{{ error }}</p>
      <section class="scroll">
        <table>
          <thead>
            <tr>
              <th>资产</th>
              <th>总额</th>
              <th>可用</th>
              <th>冻结</th>
              <th v-if="kind === ACCOUNT.contract">保证金</th>
              <th v-if="kind === ACCOUNT.contract">资金缺口</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="a in rows" :key="a.asset">
              <td>{{ a.asset }}</td>
              <td>{{ a.balance }}</td>
              <td class="green">{{ a.available }}</td>
              <td>{{ a.frozen }}</td>
              <td v-if="kind === ACCOUNT.contract">{{ a.margin }}</td>
              <td v-if="kind === ACCOUNT.contract">{{ a.deficit }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="!rows.length" class="empty">暂无资产</div>
      </section>
      <div class="row">
        <h2>资产流水</h2>
        <select aria-label="筛选资产" v-model="asset" @change="goPage(1)">
          <option value="">全部资产</option>
          <option v-for="a in rows" :key="a.asset">{{ a.asset }}</option>
        </select>
      </div>
      <section class="scroll">
        <table>
          <thead>
            <tr>
              <th>时间</th>
              <th>资产</th>
              <th>类型</th>
              <th>变动（含手续费）</th>
              <th>手续费</th>
              <th>余额</th>
              <th>备注</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="e in entries" :key="e.id">
              <td>{{ date(e.created_at) }}</td>
              <td>{{ e.asset }}</td>
              <td>
                {{ TRANSACTION_NAMES[e.tx_type] ?? e.tx_type }}
              </td>
              <td :class="+e.amount < 0 ? 'red' : 'green'">{{ e.amount }}</td>
              <td>{{ e.fee }}</td>
              <td>{{ e.balance }}</td>
              <td>{{ e.message }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="!entries.length" class="empty">暂无流水</div>
      </section>
      <div class="pager" v-if="total > PAGE_SIZE">
        <button :disabled="page === 1" @click="goPage(page - 1)">上一页</button>{{ page
        }}<button :disabled="page * PAGE_SIZE >= total" @click="goPage(page + 1)">下一页</button>
      </div>
    </template>
  </div>
</template>
