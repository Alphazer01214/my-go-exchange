<script setup lang="ts">
import { SYMBOL_KEY, LOGIN_LIMITS, AUTH } from './constant/api'
import { INSTRUMENT } from './constant/trading'
import { ref, watch } from 'vue'
import { Orbit, X, LogOut } from '@lucide/vue'
import { session, auth, notice, login, logout } from './api'
import './style.css'
import MoneyDialog from './MoneyDialog.vue'
import {intent,begin,status} from './funds'
import { current, symbol, useInstruments } from './catalog'
useInstruments()
watch(symbol, (v) => sessionStorage.setItem(SYMBOL_KEY, v))
const account = ref(''),
  email = ref(''),
  password = ref(''),
  error = ref(''),
  pending = ref(false)
const dialog = ref<HTMLDialogElement>()
watch(auth, (v) => {
  error.value = password.value = ''
  if (v) dialog.value?.showModal()
  else dialog.value?.close()
})
async function submit() {
  pending.value = true
  error.value = ''
  try {
    await login(account.value, email.value, password.value)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    pending.value = false
  }
}
</script>
<template>
  <header>
    <RouterLink class="brand" to="/"><Orbit :size="31" />Orbit</RouterLink>
    <nav>
      <RouterLink to="/">交易市场</RouterLink><RouterLink to="/assets" :class="{'router-link-active':$route.path.startsWith('/assets')}">我的资产</RouterLink
      ><RouterLink to="/community">社区</RouterLink>
    </nav>
    <span
      v-if="$route.path === '/'"
      class="badge"
      :class="{ internal: current && !current.is_sim }"
      >{{
        !current
          ? '未连接'
          : current.is_sim
            ? '模拟盘'
            : current.type === INSTRUMENT.spot
              ? '站内现货'
              : '站内永续'
      }}</span
    >
    <span v-else class="push"></span
    ><template v-if="session"
      ><button v-if="status" class="primary quick" @click="begin(status.funding_opened?'deposit':'open')">{{status.funding_opened?'充值':'开户'}}</button><RouterLink class="username" to="/assets">{{ session.member.username }}</RouterLink
      ><button aria-label="退出登录" title="退出登录" @click="logout">
        <LogOut :size="18" /></button
    ></template>
    <template v-else
      ><button @click="auth = AUTH.login">登录</button
      ><button class="primary" @click="auth = AUTH.register">注册</button></template
    >
  </header>
  <main>
    <RouterView :key="(session?.member.id ?? 'visitor') + '-' + symbol" />
  </main>
  <dialog ref="dialog" @cancel="pending ? $event.preventDefault() : (auth = '')">
    <form @submit.prevent="submit">
      <div class="row">
        <h2>{{ auth }} Orbit</h2>
        <button type="button" :disabled="pending" aria-label="关闭" @click="auth = ''">
          <X />
        </button>
      </div>
      <label
        >{{ auth === AUTH.login ? '用户名或邮箱' : '用户名'
        }}<input
          v-model.trim="account"
          autocomplete="username"
          required
          :maxlength="LOGIN_LIMITS.account"
      /></label>
      <label v-if="auth === AUTH.register"
        >邮箱<input v-model.trim="email" type="email" autocomplete="email" required
      /></label>
      <label
        >密码<input
          type="password"
          v-model="password"
          :autocomplete="auth === AUTH.login ? 'current-password' : 'new-password'"
          required
          :minlength="auth === AUTH.register ? LOGIN_LIMITS.minPassword : 1"
          :maxlength="LOGIN_LIMITS.maxPassword"
      /></label>
      <p v-if="error" role="alert" class="red">{{ error }}</p>
      <button class="primary wide" :disabled="pending">
        {{ pending ? '请稍候…' : auth }}
      </button>
      <button
        class="green"
        type="button"
        :disabled="pending"
        @click="auth = auth === AUTH.login ? AUTH.register : AUTH.login"
      >
        {{ auth === AUTH.login ? '注册新账户' : '已有账号，去登录' }}
      </button>
    </form>
  </dialog>
  <MoneyDialog v-if="intent&&session" :key="session.member.id" />
  <div class="toast" v-if="notice" role="status">{{ notice }}</div>
</template>
