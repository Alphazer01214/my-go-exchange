export const API_BASE = '/api/v1/'
export const SESSION_KEY = 'orbit-session'
export const SYMBOL_KEY = 'orbit-symbol'
export const UNAUTHORIZED = 401
export const PAGE_SIZE = 20
export const LOGIN_LIMITS = { account: 128, minPassword: 6, maxPassword: 72 } as const
export const AUTH = { login: '登录', register: '注册' } as const

export const TIMEOUT_MS = {
  request: 9000,
  notice: 4800,
  reconnectBase: 1000,
  reconnectMax: 30000,
  reconnectJitter: 300,
  heartbeat: 10000,
  silence: 25000,
  marketStart: 200,
  orderSync: 180,
} as const

export const POLL_MS = {
  instruments: 30000,
  market: 30000,
  orders: 60000,
  fallback: 4000,
  contract: 3000,
  assets: 10000,
  clock: 1000,
} as const

export const WS_OP = {
  auth: 'auth',
  authenticated: 'authenticated',
  unauthorized: 'unauthorized',
  subscribe: 'subscribe',
  subscribed: 'subscribed',
  denied: 'denied',
  ping: 'ping',
} as const

export const WS_PREFIX = {
  order: 'order:',
  ticker: 'ticker:',
  plate: 'plate:',
  trade: 'trade:',
  kline: 'kline:',
  mark: 'mark:',
} as const

export const API_ERRORS: Readonly<Record<string, string>> = {
  'account not opened':'请先开通账户',
  'account disabled':'账户已停用',
  'funding account or asset disabled':'资金账户或币种已停用',
  'invalid funding request':'请检查金额、币种及收款信息',
  'invalid transfer':'请检查划转方向和金额',
  'invalid number':'请检查金额和币种步长',
  'funding request already reviewed':'申请已处理，请刷新查看',
  'fresh contract mark required for transfer':'标记价过期，暂时不能从合约账户转出',
  'amount exceeds transferable balance':'金额超过可划转额度',
  'current agreement acceptance required':'请重新确认最新开户条款',
  'invalid account or password': '账号或密码不正确',
  'account already exists': '用户名或邮箱已注册',
  'invalid email': '邮箱格式错误',
  'insufficient balance': '可用余额不足',
  'invalid request': '请检查交易规则、委托方向及当前挂单',
  'record not found': '未找到对应账户或订单',
  'perpetual mark price unavailable or stale': '标记价格过期，请等待更新',
  'insufficient position amount': '可平仓位不足，请检查已有平仓委托',
  'invalid leverage': '杠杆或保证金模式与现有仓位不一致',
  'client_id already used for a different order': '请求编号冲突，请刷新委托记录',
}
