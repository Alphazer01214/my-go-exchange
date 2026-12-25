<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch, computed } from 'vue'
import {
  createChart,
  CandlestickSeries,
  HistogramSeries,
  ColorType,
  type UTCTimestamp,
} from 'lightweight-charts'
import { ChartCandlestick, Maximize2, Minimize2 } from '@lucide/vue'
import { aggregate, type Bar } from './market'
import { fmt } from './api'
const props = defineProps<{ bars: Bar[] }>()
const host = ref<HTMLElement>(),
  period = ref(1),
  expanded = ref(false),
  hover = ref<number>()
const series = computed(() => aggregate(props.bars, period.value))
const bar = computed(
  () => series.value.find((b) => b.open_at === hover.value) ?? series.value.at(-1),
)
const escape = (event: KeyboardEvent) => {
  if (event.key === 'Escape') expanded.value = false
}
let chart: ReturnType<typeof createChart> | undefined
onMounted(() => {
  window.addEventListener('keydown', escape)
  const grid = { color: '#20242b' }
  chart = createChart(host.value!, {
    autoSize: true,
    layout: {
      background: { type: ColorType.Solid, color: '#12151b' },
      textColor: '#8e99ab',
      fontSize: 11,
    },
    grid: { vertLines: grid, horzLines: grid },
    timeScale: { timeVisible: true, secondsVisible: false, borderVisible: false, rightOffset: 4 },
    rightPriceScale: { borderVisible: false, scaleMargins: { top: 0.08, bottom: 0.26 } },
  })
  const upColor = '#22d3a0',
    downColor = '#fa6079'
  const candles = chart.addSeries(CandlestickSeries, {
    upColor,
    downColor,
    wickUpColor: upColor,
    wickDownColor: downColor,
    borderVisible: false,
  })
  const volume = chart.addSeries(HistogramSeries, {
    priceScaleId: 'volume',
    priceFormat: { type: 'volume' },
    priceLineVisible: false,
    lastValueVisible: false,
  })
  volume.priceScale().applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } })
  chart.subscribeCrosshairMove(
    (e) => (hover.value = typeof e.time === 'number' ? e.time * 1000 : undefined),
  )
  let previous = 0
  watch(
    series,
    (rows) => {
      const points = rows.map((b) => ({ ...b, time: (b.open_at / 1000) as UTCTimestamp }))
      candles.setData(points)
      volume.setData(
        points.map((b) => ({
          time: b.time,
          value: b.volume,
          color: (b.close >= b.open ? upColor : downColor) + '70',
        })),
      )
      if (rows.length && previous !== period.value) {
        chart
          ?.timeScale()
          .setVisibleLogicalRange({ from: Math.max(0, rows.length - 88), to: rows.length + 3 })
        previous = period.value
      }
    },
    { immediate: true },
  )
})
onUnmounted(() => {
  chart?.remove()
  window.removeEventListener('keydown', escape)
})
</script>
<template>
  <section class="chart" :class="{ expanded }">
    <div class="tabs">
      <ChartCandlestick :size="18" /><strong>走势</strong
      ><button
        v-for="p in [1, 3, 5, 15]"
        :key="p"
        :class="{ active: p === period }"
        @click="period = p"
      >
        {{ p }}分</button
      ><button class="push" aria-label="切换全屏" @click="expanded = !expanded">
        <Minimize2 v-if="expanded" :size="16" /><Maximize2 v-else :size="16" />
      </button>
    </div>
    <div class="legend" v-if="bar">
      开 {{ fmt(bar.open) }}　高 {{ fmt(bar.high) }}　低 {{ fmt(bar.low) }}　收
      {{ fmt(bar.close) }}　量 {{ fmt(bar.volume) }} BTC
    </div>
    <div ref="host" class="canvas"></div>
    <div v-if="!bar" class="overlay">暂无 K 线数据</div>
    <small class="utc"
      >UTC ·
      <a href="https://www.tradingview.com/" target="_blank" rel="noopener noreferrer"
        >TradingView</a
      ></small
    >
  </section>
</template>
