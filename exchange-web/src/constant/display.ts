import { ACCOUNT, STATUS } from './trading'

export const ACCOUNT_TABS = {
  [ACCOUNT.simulation]: '模拟现货',
  [ACCOUNT.spot]: '站内现货',
  [ACCOUNT.contract]: '永续合约',
} as const
export const TRANSACTION_NAMES: Readonly<Record<string, string>> = {
  deposit:'充值',withdraw:'提现',transfer_in:'划入',transfer_out:'划出',test_grant:'历史初始资金',
  simulation_init: '初始资金',
  exchange: '交易',
  funding: '资金费',
  perpetual: '合约成交',
  liquidation: '强制平仓',
}

export const RECORD_TABS = ['当前委托', '历史委托', '已撤委托', '我的成交'] as const
export const COMMUNITY_TABS = ['讨论', '我的收藏', '通知', '私信'] as const
export const COMMUNITY_LIMITS = { title: 100, post: 20000, comment: 2000 } as const
export const COMMENT_SORT = { time: 'time', hot: 'hot' } as const

export const CHART_PERIODS = [1, 3, 5, 15] as const
export const CHART = {
  grid: '#20242b',
  background: '#12151b',
  text: '#8e99ab',
  up: '#22d3a0',
  down: '#fa6079',
  fontSize: 11,
  rightOffset: 4,
  minBars: 26,
  visibleBars: 88,
  volumeOpacity: '70',
  priceMargins: { top: 0.08, bottom: 0.26 },
  volumeMargins: { top: 0.82, bottom: 0 },
} as const

export const STATUS_NAMES: Readonly<Record<string, string>> = {
  [STATUS.new]: '挂单中',
  [STATUS.partial]: '部分成交',
  [STATUS.filled]: '已成交',
  [STATUS.cancelled]: '已撤销',
  [STATUS.rejected]: '已拒绝',
}
