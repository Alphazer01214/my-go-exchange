<script setup lang="ts">
import { POSITION, MARGIN } from './constant/trading'
import { computed } from 'vue'
import { fmt } from './api'
import type { ContractState } from './contract'
import type { Instrument } from './catalog'
const props = defineProps<{ state: ContractState; instrument: Instrument }>()
const open = computed(() => props.state.positions.filter((p) => Number(p.amount) !== 0))
</script>
<template>
  <section class="positions">
    <div class="tabs">
      <strong>当前持仓</strong
      ><small>全仓权益 {{ fmt(state.risk?.cross_equity) }} {{ instrument.quote_asset }}</small
      ><small>维持保证金 {{ fmt(state.risk?.cross_maintenance) }}</small>
      <small class="red" v-if="Number(state.account?.deficit) > 0"
        >资金缺口 {{ state.account?.deficit }}</small
      >
    </div>
    <div v-if="open.length" class="scroll">
      <table>
        <thead>
          <tr>
            <th>方向</th>
            <th>模式</th>
            <th>数量</th>
            <th>均价</th>
            <th>标记价</th>
            <th>预估强平价</th>
            <th>保证金</th>
            <th>浮动盈亏</th>
            <th>累计已实现盈亏</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="p in open" :key="p.position_id">
            <td :class="p.position_side === POSITION.long ? 'green' : 'red'">
              {{ p.position_side === POSITION.long ? '多' : '空' }} {{ p.leverage }}×
              <span v-if="p.liquidating" class="red">强平中</span>
            </td>
            <td>{{ p.margin_mode === MARGIN.cross ? '全仓' : '逐仓' }}</td>
            <td>{{ Math.abs(+p.amount) }}</td>
            <td>{{ fmt(p.entry_price) }}</td>
            <td>{{ fmt(p.mark_price) }}</td>
            <td>
              {{ p.margin_mode === MARGIN.cross ? '—' : fmt(p.liquidation_price) }}
            </td>
            <td>{{ p.margin }}</td>
            <td :class="+p.unrealized_pnl >= 0 ? 'green' : 'red'">
              {{ fmt(p.unrealized_pnl, 4) }}
            </td>
            <td>{{ fmt(p.realized_pnl, 4) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else>
      <small>{{ state.error || '当前品种暂无持仓' }}</small>
    </p>
  </section>
</template>
