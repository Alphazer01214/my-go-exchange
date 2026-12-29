export const INSTRUMENT = { spot: 'spot', perpetual: 'perpetual' } as const
export const SOURCE = { exchange: 'exchange', binance: 'binance' } as const
export const ACCOUNT = { simulation: 'simulation', spot: 'spot', contract: 'contract' } as const
export const SIDE = { buy: 'buy', sell: 'sell' } as const
export const POSITION = { long: 'long', short: 'short' } as const
export const MARGIN = { isolated: 'isolated', cross: 'cross' } as const
export const ORDER_TYPE = { limit: 'limit', liquidation: 'liquidation' } as const
export const BASE_UNIT = 'base'
export const STATUS = {
  new: 'new',
  partial: 'partial',
  filled: 'filled',
  cancelled: 'cancelled',
  rejected: 'rejected',
} as const
export const OPEN_STATUSES: readonly string[] = [STATUS.new, STATUS.partial]

export const DECIMAL_PRECISION = 80
export const DECIMAL_SCALE = 18
export const INTEGER_DIGITS = 20
export const NUMBER_LENGTH = INTEGER_DIGITS + 1 + DECIMAL_SCALE
export const NUMBER_PATTERN = new RegExp(
  '^\\d{1,' + INTEGER_DIGITS + '}(\\.\\d{1,' + DECIMAL_SCALE + '})?$',
)
export const CLIENT_IDS_PER_MS = 4096
export const QUICK_AMOUNTS = [25, 50, 75, 100] as const
export const BUDGET_SCALE = 8
export const DEFAULT_LEVERAGE = '5'
export const SHORT_ENTRY_FACTOR = '1.1'

export const MARK_MAX_AGE_MS = 3000
export const TICKER_MAX_AGE_MS = 60000
export const KLINE_PERIOD = '1m'
export const BAR_LIMIT = 500
export const PRINT_LIMIT = 20
export const BOOK = { all: 'all', bid: 'bid', ask: 'ask' } as const
export const BOOK_MODES = [BOOK.all, BOOK.bid, BOOK.ask] as const
export const BOOK_SIDES = [BOOK.ask, BOOK.bid] as const
export const BOOK_ROWS = 16
