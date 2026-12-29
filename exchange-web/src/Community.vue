<script setup lang="ts">
import { PAGE_SIZE, AUTH } from './constant/api'
import { COMMUNITY_TABS, COMMUNITY_LIMITS, COMMENT_SORT } from './constant/display'
import { ref, computed } from 'vue'
import { api, session, auth, date, notify, readPublic } from './api'
import { symbol } from './catalog'
interface Item {
  id: number
  member_id: number
  title?: string
  content: string
  symbol?: string
  created_at: number
  like_count: number
  comment_count: number
  favorite_count: number
  reply_count: number
  from_member_id: number
  to_member_id: number
  is_read: boolean
}
const tab = ref(0),
  post = ref<Item>(),
  thread = ref<Item>(),
  rows = ref<Item[]>([]),
  page = ref(1),
  sort = ref<string>(COMMENT_SORT.time)
const title = ref(''),
  content = ref(''),
  peer = ref(''),
  recipient = ref(''),
  compose = ref(false),
  busy = ref(false),
  error = ref('')
const path = computed(() =>
  thread.value
    ? 'comments/' + thread.value.id + '/replies'
    : post.value
      ? 'posts/' + post.value.id + '/comments'
      : ['posts', 'favorites', 'notifications', 'messages/' + recipient.value][tab.value]!,
)
let version = 0
async function load() {
  const id = ++version
  error.value = ''
  rows.value = []
  if (tab.value === 3 && !recipient.value) return
  try {
    const url = path.value + '?page=' + page.value + '&size=' + PAGE_SIZE + '&sort=' + sort.value
    const list = await (post.value || !tab.value ? readPublic<Item[]>(url) : api<Item[]>(url))
    if (version === id) rows.value = list ?? []
  } catch (e) {
    if (version === id) error.value = (e as Error).message
  }
}
function select(i: number, p?: Item, t?: Item) {
  if (i && !session.value) {
    auth.value = AUTH.login
    return
  }
  tab.value = i
  post.value = p
  thread.value = t
  compose.value = false
  page.value = 1
  content.value = title.value = ''
  load()
}
async function open(item: Item) {
  const id = ++version
  try {
    const p = await readPublic<Item>('posts/' + item.id)
    if (id === version) select(tab.value, p)
  } catch (e) {
    notify((e as Error).message)
  }
}
async function write(url: string, body: unknown, method = 'POST') {
  if (!session.value) {
    auth.value = AUTH.login
    return
  }
  if (busy.value) return
  busy.value = true
  try {
    await api(url, body, method)
    return true
  } catch (e) {
    notify((e as Error).message)
  } finally {
    busy.value = false
  }
}
async function send() {
  const body =
    tab.value === 3
      ? { content: content.value }
      : post.value
        ? { content: content.value, parent_id: thread.value?.id ?? 0 }
        : {
            title: title.value,
            symbol: symbol.value,
            content: content.value,
            visibility: 'public',
          }
  const url = post.value ? 'posts/' + post.value.id + '/comments' : path.value
  const id = version
  if ((await write(url, body)) && id === version) {
    notify('已发送')
    select(tab.value, post.value, thread.value)
  }
}
async function interact(item: Item, action: string, enabled: boolean) {
  const isPost = !!item.title
  if (await write((isPost ? 'posts/' : 'comments/') + item.id + '/' + action, { enabled }, 'PUT')) {
    notify((enabled ? '已' : '已取消') + (action === 'like' ? '点赞' : '收藏'))
    if (isPost && post.value?.id === item.id)
      post.value = await readPublic<Item>('posts/' + item.id).catch(() => item)
    else load()
  }
}
async function mark(item: Item) {
  if (
    await write((tab.value === 2 ? 'notifications/' : 'messages/') + item.id + '/read', {}, 'PUT')
  )
    item.is_read = true
}
load()
function goPage(n: number) {
  page.value = n
  load()
}
function openChat() {
  recipient.value = peer.value
  select(3)
}
</script>
<template>
  <div class="page community">
    <h1>交易社区</h1>
    <section class="tabs">
      <button
        v-for="(name, i) in COMMUNITY_TABS"
        :key="i"
        :class="{ active: i === tab }"
        @click="select(i)"
      >
        {{ name }}
      </button>
      <button
        v-if="!tab && !post"
        class="push primary"
        @click="session ? (compose = !compose) : (auth = AUTH.login)"
      >
        {{ compose ? '取消' : '发帖' }}
      </button>
    </section>
    <form class="row" v-if="tab === 3" @submit.prevent="openChat">
      <input required pattern="[1-9][0-9]*" placeholder="对方会员 ID" v-model.trim="peer" /><button>
        查看对话
      </button>
    </form>
    <button class="green" v-if="post" @click="select(tab, thread ? post : undefined)">
      ← 返回{{ thread ? '评论' : '列表' }}
    </button>
    <article v-if="post">
      <small>{{ post.symbol }} · 会员 #{{ post.member_id }} · {{ date(post.created_at) }}</small>
      <h2>{{ post.title }}</h2>
      <p>{{ post.content }}</p>
      <template v-for="(label, key) in { like: '点赞', favorite: '收藏' }" :key="key"
        ><button @click="interact(post, key, true)">
          {{ label }}
          {{ key === 'like' ? post.like_count : post.favorite_count }}</button
        ><button @click="interact(post, key, false)">取消{{ label }}</button></template
      >
      <p v-if="thread">回复 #{{ thread.member_id }} · {{ thread.content }}</p>
      <select v-else v-model="sort" aria-label="评论排序" @change="goPage(1)">
        <option :value="COMMENT_SORT.time">最新评论</option>
        <option :value="COMMENT_SORT.hot">热门评论</option>
      </select>
    </article>
    <form v-if="compose || post || (tab === 3 && recipient)" @submit.prevent="send">
      <input
        v-if="compose"
        :placeholder="(symbol || '市场') + ' · 帖子标题'"
        v-model.trim="title"
        required
        :maxlength="COMMUNITY_LIMITS.title"
      />
      <textarea
        v-model.trim="content"
        required
        :maxlength="compose ? COMMUNITY_LIMITS.post : COMMUNITY_LIMITS.comment"
        :placeholder="compose ? '分享你的交易观点' : post ? '写下评论' : '发送给会员 #' + recipient"
      ></textarea>
      <button class="primary" :disabled="busy || !content">
        {{ tab === 3 ? '发送私信' : '公开发布' }}
      </button>
    </form>
    <div class="empty" v-if="error">{{ error }}<button @click="load">重试</button></div>
    <div class="empty" v-else-if="!rows.length">暂无内容</div>
    <article v-for="item in rows" :key="item.id">
      <small
        >会员 #{{ item.member_id || item.from_member_id }} · {{ date(item.created_at) }}　{{
          item.symbol
        }}</small
      >
      <template v-if="item.title"
        ><h2>
          <button @click="open(item)">{{ item.title }}</button>
        </h2>
        <p class="clip">{{ item.content }}</p>
        <button @click="open(item)">
          评论 {{ item.comment_count }}　赞 {{ item.like_count }}　收藏
          {{ item.favorite_count }}
        </button></template
      >
      <template v-else
        ><p>{{ item.content }}</p>
        <template v-if="post"
          ><button @click="interact(item, 'like', true)">点赞 {{ item.like_count }}</button
          ><button @click="interact(item, 'like', false)">取消点赞</button
          ><button v-if="!thread" @click="select(tab, post, item)">
            回复 {{ item.reply_count }}
          </button></template
        >
        <button
          class="green"
          v-else-if="!item.is_read && item.to_member_id === session?.member.id"
          @click="mark(item)"
        >
          标为已读
        </button></template
      >
    </article>
    <div class="pager" v-if="page > 1 || rows.length === PAGE_SIZE">
      <button :disabled="page === 1" @click="goPage(page - 1)">上一页</button>{{ page
      }}<button :disabled="rows.length < PAGE_SIZE" @click="goPage(page + 1)">下一页</button>
    </div>
  </div>
</template>
