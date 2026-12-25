import { ref } from 'vue'
interface Member {
  id: number
  username: string
  email: string
}
interface Tokens {
  token: string
  refresh_token: string
}
type Session = Tokens & { member: Member }
const key = 'orbit-session'
export const session = ref<Session | null>(JSON.parse(sessionStorage.getItem(key) || 'null'))
export const auth = ref<'' | '登录' | '注册'>('')
export const notice = ref('')
let timer: number
export function notify(message: string) {
  notice.value = message
  clearTimeout(timer)
  timer = window.setTimeout(() => (notice.value = ''), 4800)
}
function save(s: Session | null) {
  session.value = s
  if (s) sessionStorage.setItem(key, JSON.stringify(s))
  else sessionStorage.removeItem(key)
}
const errors: Record<string, string> = {
  'invalid account or password': '账号或密码不正确',
  'account already exists': '用户名或邮箱已注册',
  'invalid email': '邮箱格式错误',
  'insufficient balance': '可用余额不足',
  'invalid request': '请检查输入格式',
}
class RequestError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}
async function request<T>(
  path: string,
  body?: unknown,
  method = body === undefined ? 'GET' : 'POST',
  token?: string,
): Promise<T> {
  const headers: Record<string, string> = {}
  if (token) headers.Authorization = 'Bearer ' + token
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch('/api/v1/' + path, {
    method,
    headers,
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(9000),
  }).catch(() => {
    throw new Error('无法连接服务，请检查网络或后端状态')
  })
  const json = await res.json().catch(() => null)
  if (!res.ok || !json || json.code) {
    const msg = json?.message
    throw new RequestError(
      json?.code || res.status,
      errors[msg] || msg || '服务暂不可用，请稍后重试',
    )
  }
  return 'code' in json ? json.data : json
}
let refreshing: Promise<void> | undefined
async function renew(s: Session) {
  try {
    const pair = await request<Tokens>('member/refresh', { refresh_token: s.refresh_token })
    if (session.value === s) save({ ...pair, member: s.member })
  } catch (e) {
    if (session.value === s && e instanceof RequestError && e.status === 401) {
      save(null)
      notify('登录已过期，请重新登录')
    }
    throw e
  }
}
export async function api<T>(path: string, body?: unknown, method?: string): Promise<T> {
  const s = session.value
  if (!s) throw new Error('请先登录')
  try {
    return await request<T>(path, body, method, s?.token)
  } catch (e) {
    if (!s || !(e instanceof RequestError) || e.status !== 401) throw e
    if (session.value === s) await (refreshing ??= renew(s).finally(() => (refreshing = undefined)))
    if (session.value?.member !== s.member) throw e
    return request<T>(path, body, method, session.value.token)
  }
}
export function readPublic<T>(path: string) {
  return request<T>(path)
}
export async function login(account: string, email: string, password: string) {
  const register = auth.value === '注册'
  const result = await request<Session>(
    register ? 'member/register' : 'member/login',
    register ? { username: account, email, password } : { account, password },
  )
  save(result)
  auth.value = ''
}
export async function loadProfile() {
  const current = session.value
  const member = await api<Member>('member/me')
  if (current && session.value?.member === current.member) {
    Object.assign(current.member, member)
    save(session.value)
  }
}
export async function logout() {
  const current = session.value
  if (refreshing) await refreshing.catch(() => {})
  const s = session.value
  if (s?.member !== current?.member) return
  save(null)
  if (s)
    try {
      await request('member/logout', { refresh_token: s.refresh_token })
    } catch {
      notify('已退出本地会话，服务端注销失败')
    }
}
export function date(ts: number) {
  return new Date(ts < 1e12 ? ts * 1000 : ts).toLocaleString('zh-CN', { hour12: false })
}
export function fmt(n?: number | string, digits = 2) {
  return n == null
    ? '—'
    : Number(n).toLocaleString('en-US', {
        minimumFractionDigits: digits,
        maximumFractionDigits: digits,
      })
}
