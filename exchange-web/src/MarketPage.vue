<script setup lang="ts">
import { current, catalogError, loadInstruments } from './catalog'
import Trading from './Trading.vue'
</script>
<template>
  <section v-if="!current" class="empty">
    {{ catalogError || '正在加载交易品种…'
    }}<button v-if="catalogError" @click="loadInstruments" class="green">重新连接</button>
  </section>
  <Trading
    v-else
    :instrument="current"
    :key="current.symbol + '-' + current.source + '-' + current.type"
  />
</template>
