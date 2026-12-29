import { API_BASE, TIMEOUT_MS, POLL_MS, WS_OP, WS_PREFIX } from './constant/api'
import { ref, shallowRef, watch, onScopeDispose, inject, provide, type InjectionKey } from 'vue'
import { session, loadProfile } from './api'

export interface Order {
  order_id: string
  member_id: number
  is_simulation: boolean
  symbol: string
  price: string
  order_side: string
  status: string
  created_at: number
  updated_at: number
  base_amount: string
  remain_amount: string
  order_type: string
  position_side?: string
  fee: string
}
type Feed = {
  symbol?: string
  isSim?: boolean
  topics: string[]
  receive: (topic: string, value: unknown) => void
}
const streamKey: InjectionKey<ReturnType<typeof useStream>> = Symbol('orders')

export function useStream(feed?: Feed) {
  const live = ref(false),
    ordersLive = ref(false),
    order = shallowRef<Order>()
  let socket: WebSocket | undefined,
    retry = 0,
    heartbeat = 0,
    attempt = 0,
    lastMessage = 0,
    lastQuote = 0
  function close() {
    const old = socket
    socket = undefined
    clearInterval(heartbeat)
    clearTimeout(retry)
    old?.close()
    live.value = ordersLive.value = false
  }
  function reconnect() {
    close()
    retry = window.setTimeout(
      connect,
      Math.min(TIMEOUT_MS.reconnectMax, TIMEOUT_MS.reconnectBase * 2 ** attempt++) +
        Math.random() * TIMEOUT_MS.reconnectJitter,
    )
  }
  function connect() {
    close()
    const identity = session.value
    if (!identity && !feed) return
    const privateTopic = identity ? WS_PREFIX.order + identity.member.id : ''
    const url = new URL(API_BASE + 'market/ws', location.href)
    url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
    let ws: WebSocket
    try {
      ws = new WebSocket(url.href)
    } catch {
      reconnect()
      return
    }
    socket = ws
    lastMessage = lastQuote = Date.now()
    const ready = () => (!feed || live.value) && (!identity || ordersLive.value)
    const send = (frame: object) => ws.send(JSON.stringify(frame))
    ws.onopen = () => {
      if (socket !== ws) return
      if (feed) send({ op: WS_OP.subscribe, args: feed.topics })
      if (identity) send({ op: WS_OP.auth, token: identity.token })
    }
    ws.onclose = ws.onerror = () => {
      if (socket === ws) reconnect()
    }
    ws.onmessage = (e) => {
      if (socket !== ws) return
      let msg
      try {
        msg = JSON.parse(e.data)
      } catch {
        return
      }
      if (!msg) return
      lastMessage = Date.now()
      if (msg.op === WS_OP.authenticated && identity)
        send({ op: WS_OP.subscribe, args: [privateTopic] })
      if (msg.op === WS_OP.unauthorized) {
        // The authenticated HTTP endpoint shares refresh rotation with other requests.
        reconnect()
        void loadProfile().catch(() => {})
        return
      }
      if (msg.op === WS_OP.denied) {
        reconnect()
        return
      }
      if (msg.op === WS_OP.subscribed && Array.isArray(msg.args)) {
        if (feed && feed.topics.every((t) => msg.args.includes(t))) live.value = true
        if (identity && msg.args.includes(privateTopic)) ordersLive.value = true
        if (ready()) attempt = 0
      }
      if (feed && feed.topics.includes(msg.topic) && msg.data) {
        if (msg.topic.startsWith(WS_PREFIX.ticker)) lastQuote = Date.now()
        feed.receive(msg.topic, msg.data)
      }
      if (
        ordersLive.value &&
        msg.topic === privateTopic &&
        typeof msg.data?.is_simulation === 'boolean' &&
        (!feed?.symbol ||
          (msg.data.symbol === feed.symbol && msg.data.is_simulation === feed.isSim)) &&
        msg.data.member_id === identity?.member.id &&
        msg.data.order_id
      ) {
        order.value = msg.data
      }
    }
    heartbeat = window.setInterval(() => {
      if (socket !== ws) return
      if (
        !ready() ||
        Date.now() - lastMessage > TIMEOUT_MS.silence ||
        (feed && feed.isSim !== false && Date.now() - lastQuote > TIMEOUT_MS.silence)
      ) {
        reconnect()
        return
      }
      if (ws.readyState === WebSocket.OPEN) send({ op: WS_OP.ping })
    }, TIMEOUT_MS.heartbeat)
  }
  function online() {
    if (!socket || socket.readyState !== WebSocket.OPEN) connect()
  }
  watch(
    () => session.value?.token,
    () => {
      order.value = undefined
      attempt = 0
      connect()
    },
    { immediate: true, flush: 'sync' },
  )
  window.addEventListener('online', online)
  onScopeDispose(() => {
    window.removeEventListener('online', online)
    close()
  })
  return { live, ordersLive, order }
}

export function provideStream(feed: Feed) {
  const stream = useStream(feed)
  provide(streamKey, stream)
  return stream
}

// Orders are pushed immediately. Coalesce related balance, history and fill
// requests, then reconcile occasionally in case a broker notification was lost.
export function useOrderSync(
  load: () => void,
  apply?: (o: Order) => void,
  stream = inject(streamKey)!,
) {
  const { order, ordersLive } = stream
  let pending = 0
  watch(
    ordersLive,
    (connected, _, cleanup) => {
      if (!session.value) return
      load()
      const interval = window.setInterval(
        () => {
          if (!document.hidden) load()
        },
        connected ? POLL_MS.orders : POLL_MS.fallback,
      )
      cleanup(() => clearInterval(interval))
    },
    { immediate: true },
  )
  watch(
    order,
    (o) => {
      if (!o) return
      apply?.(o)
      if (!pending)
        pending = window.setTimeout(() => {
          pending = 0
          load()
        }, TIMEOUT_MS.orderSync)
    },
    { flush: 'sync' },
  )
  onScopeDispose(() => clearTimeout(pending))
  return ordersLive
}
