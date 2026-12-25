<script setup lang="ts">
import { ref, watch } from 'vue'
import { Orbit, X, LogOut } from '@lucide/vue'
import { session, auth, notice, login, logout } from './api'
import './style.css'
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
      <RouterLink to="/">现货交易</RouterLink><RouterLink to="/assets">我的资产</RouterLink
      ><RouterLink to="/community">社区</RouterLink>
    </nav>
    <span class="badge">模拟盘</span>
    <template v-if="session"
      ><RouterLink class="username" to="/assets">{{ session.member.username }}</RouterLink
      ><button aria-label="退出登录" title="退出登录" @click="logout"><LogOut :size="18" /></button
    ></template>
    <template v-else
      ><button @click="auth = '登录'">登录</button
      ><button class="primary" @click="auth = '注册'">注册</button></template
    >
  </header>
  <main><RouterView :key="session?.member.id ?? 'visitor'" /></main>
  <dialog ref="dialog" @cancel="pending ? $event.preventDefault() : (auth = '')">
    <form @submit.prevent="submit">
      <div class="row">
        <h2>{{ auth }} Orbit</h2>
        <button type="button" :disabled="pending" aria-label="关闭" @click="auth = ''">
          <X />
        </button>
      </div>
      <label
        >{{ auth === '登录' ? '用户名或邮箱' : '用户名'
        }}<input v-model.trim="account" autocomplete="username" required maxlength="128"
      /></label>
      <label v-if="auth === '注册'"
        >邮箱<input v-model.trim="email" type="email" autocomplete="email" required
      /></label>
      <label
        >密码<input
          type="password"
          v-model="password"
          :autocomplete="auth === '登录' ? 'current-password' : 'new-password'"
          required
          :minlength="auth === '注册' ? 6 : 1"
          maxlength="72"
      /></label>
      <p v-if="error" role="alert" class="red">{{ error }}</p>
      <button class="primary wide" :disabled="pending">{{ pending ? '请稍候…' : auth }}</button>
      <button
        class="green"
        type="button"
        :disabled="pending"
        @click="auth = auth === '登录' ? '注册' : '登录'"
      >
        {{ auth === '登录' ? '创建模拟账户' : '已有账号，去登录' }}
      </button>
    </form>
  </dialog>
  <div class="toast" v-if="notice" role="status">{{ notice }}</div>
</template>
