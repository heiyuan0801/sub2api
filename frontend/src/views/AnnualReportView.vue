<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpRight,
  ChevronLeft,
  Copy,
  Download,
  Eye,
  EyeOff,
  Music2,
  Sparkles,
  VolumeX
} from '@/components/icons/siteGlyphs'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { getAffiliateDetail } from '@/api/user'
import {
  annualAction,
  getAnnualPoster,
  getAnnualStatus,
  getAnnualStory,
  pages,
  type AnnualConfig,
  type AnnualPoster,
  type AnnualStory
} from '@/api/annual'
import OrbitArt from '@/components/annual/OrbitArt.vue'
import { calendar, chapters, coverage, downloadPoster, num, registerLink } from '@/components/annual/report'

const origin = window.location.origin
const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()
const preview = route.name === 'AdminAnnualPreview'
const share = String(route.params.token || '')
const status = ref('正在整理你的足迹…')
const cfg = ref<AnnualConfig>()
const v = ref<AnnualStory>()
const poster = ref<AnnualPoster>()
const deck = ref<HTMLElement>()
const index = ref(0)
const money = ref(false)
const music = ref<HTMLAudioElement>()
const playing = ref(false)
const busy = ref(false)
const finished = ref(false)
const aff = ref('')
const includeCode = ref(false)
const referral = computed(() => (share || includeCode.value ? aff.value : ''))
const countdown = ref(0)
let timer: number | undefined
const list = computed(() => (cfg.value && v.value ? chapters(cfg.value, v.value) : []))
const titles = { ...pages, cover: '序章', end: '年度印记' }
const cells = computed(() => (v.value ? calendar(v.value) : []))
const best = computed(() => Object.entries(v.value?.daily || {}).sort((a, b) => b[1] - a[1])[0])
const month = computed(() => {
  const totals: Record<string, number> = {}
  for (const [d, n] of Object.entries(v.value?.daily || {}))
    totals[d.slice(5, 7)] = (totals[d.slice(5, 7)] || 0) + n
  return Object.entries(totals).sort((a, b) => b[1] - a[1])[0]
})
const weekend = computed(
  () => v.value?.active?.filter((d) => [0, 6].includes(new Date(d).getUTCDay())).length || 0
)
const peak = computed(() => Math.max(...(v.value?.hourly || [0])))
const invite = computed(() =>
  registerLink(location.origin, v.value?.year || poster.value?.year || 2026, referral.value)
)
const publicLink = computed(
  () =>
    location.origin +
    '/annual-report/share/' +
    v.value?.share_id +
    (referral.value ? '?aff=' + encodeURIComponent(referral.value) : '')
)
const end = computed(() => index.value === list.value.length - 1)
const grants = computed(() => {
  const c = cfg.value,
    d = v.value
  if (!c || !d || !d.days || preview || d.pending) return []
  return [
    { kind: 'view', title: '读完年报', value: c.view_cents, ready: finished.value },
    {
      kind: 'active',
      title: '活跃 ' + c.active_days + ' 天',
      value: c.active_cents,
      ready: finished.value && d.days >= c.active_days
    },
    { kind: 'poster', title: '生成分享卡', value: c.poster_cents, ready: finished.value && !!d.share_id }
  ] as const
})
const remaining = computed(() => {
  const s = countdown.value
  return (
    Math.floor(s / 86400) +
    ' 天 ' +
    [Math.floor(s / 3600) % 24, Math.floor(s / 60) % 60, s % 60]
      .map((n) => String(n).padStart(2, '0'))
      .join(' : ')
  )
})
function scroll() {
  if (!deck.value) return
  const y = deck.value.scrollTop + deck.value.clientHeight * 0.45
  const last = Array.from(deck.value.children).filter((x) => (x as HTMLElement).offsetTop <= y)
  index.value = Math.max(0, last.length - 1)
}
function go(n: number) {
  const e = deck.value?.children[n] as HTMLElement | undefined
  if (e)
    deck.value?.scrollTo({
      top: e.offsetTop,
      behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth'
    })
}
function key(e: KeyboardEvent) {
  if (e.altKey || e.metaKey || e.ctrlKey || !deck.value) return
  if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End'].includes(e.key)) {
    e.preventDefault()
    go(
      e.key === 'End'
        ? list.value.length - 1
        : e.key === 'Home'
          ? 0
          : index.value + (/Down/.test(e.key) ? 1 : -1)
    )
  }
}
async function load() {
  try {
    if (share) {
      poster.value = await getAnnualPoster(share)
      if (typeof route.query.aff === 'string' && /^[\w-]{1,32}$/.test(route.query.aff))
        aff.value = route.query.aff
      return
    }
    if (!preview) {
      const s = await getAnnualStatus()
      if (!s.enabled) {
        status.value = '本期年度报告暂未开放'
        return
      }
      if (!s.open && s.now && s.opens) {
        status.value = s.year + ' · ' + s.headline
        const until = Date.now() + Date.parse(s.opens) - Date.parse(s.now)
        const tick = () => {
          countdown.value = Math.max(0, Math.ceil((until - Date.now()) / 1000))
          if (!countdown.value) {
            window.clearInterval(timer)
            void load()
          }
        }
        timer = window.setInterval(tick, 1000)
        tick()
        return
      }
      if (!auth.isAuthenticated) {
        status.value = '登录后，查看你的 ' + s.year + ' 年度报告'
        return
      }
    }
    const data = await getAnnualStory(preview)
    cfg.value = data.config
    v.value = data.report
    if (!preview && data.config.sharing && app.cachedPublicSettings?.affiliate_enabled) {
      void getAffiliateDetail()
        .then((d) => {
          aff.value = d.aff_code
        })
        .catch(() => {})
    }
  } catch {
    status.value = share ? '这张分享卡已失效或被撤回' : '暂时无法打开年度报告，请稍后重试'
  }
}
async function finish() {
  if (finished.value || !v.value || preview) return
  try {
    await annualAction(v.value.year, 'finish')
    finished.value = true
  } catch {
    app.showError('阅读进度保存失败，请重试')
  }
}
watch(end, (atEnd) => {
  if (atEnd) void finish()
})
async function action(kind: 'share' | 'revoke' | 'view' | 'poster' | 'active') {
  const d = v.value
  if (busy.value || !d || preview) return
  busy.value = true
  try {
    if (!finished.value) await finish()
    if (!finished.value) return
    const result = await annualAction(d.year, kind)
    if (kind === 'share' || kind === 'revoke') {
      d.share_id = result.share_id
      app.showSuccess(kind === 'share' ? '分享卡已生成，可复制链接或下载海报' : '分享链接已撤回')
    } else {
      d.claimed.push(kind)
      app.showSuccess('年报奖励已存入余额')
      void auth.refreshUser().catch(() => {})
    }
  } catch {
    app.showError('操作未完成，请检查活动时间、领取条件及剩余预算')
  } finally {
    busy.value = false
  }
}
async function copy(url: string) {
  try {
    await navigator.clipboard.writeText(url)
    app.showSuccess('链接已复制')
  } catch {
    window.prompt('请复制链接', url)
  }
}
async function save() {
  if (v.value)
    try {
      await downloadPoster(v.value, app.siteName, invite.value)
    } catch {
      app.showError('海报生成失败，请重试')
    }
}
async function toggleSound() {
  if (!music.value) return
  if (playing.value) music.value.pause()
  else
    try {
      await music.value.play()
    } catch {
      app.showError('背景音乐无法播放')
    }
}
onMounted(() => {
  void load()
  window.addEventListener('keydown', key)
})
onUnmounted(() => {
  window.removeEventListener('keydown', key)
  window.clearInterval(timer)
})
</script>

<template>
  <main class="yearbook" :class="cfg?.theme">
    <img v-if="cfg?.background" :src="cfg.background" referrerpolicy="no-referrer" alt="" class="backdrop" />
    <div class="stars" aria-hidden="true">
      <i
        v-for="n in 122"
        :key="n"
        :style="{
          left: ((n * 1237.35) % 100) + '%',
          top: ((n * n * 3.713) % 100) + '%',
          opacity: ((n % 7) + 1) / 11
        }"
      ></i>
    </div>
    <header>
      <RouterLink
        :to="preview ? '/admin/annual-report' : auth.isAuthenticated ? '/dashboard' : '/home'"
        class="brand"
        ><ChevronLeft :size="17" /><b>{{ app.siteName }}</b></RouterLink
      >
      <div class="row">
        <span class="edition"
          ><span class="edition-label">{{ preview ? '后台预览' : 'AI YEAR IN REVIEW' }} &nbsp; / &nbsp;</span>
          {{ cfg?.year || poster?.year || '✦' }}</span
        >
        <template v-if="cfg?.music"
          ><audio
            ref="music"
            :src="cfg.music"
            loop
            preload="none"
            @play="playing = true"
            @pause="playing = false"
          ></audio>
          <button class="round" :aria-label="playing ? '暂停音乐' : '播放音乐'" @click="toggleSound">
            <VolumeX v-if="playing" :size="16" /><Music2 v-else :size="16" /></button
        ></template>
      </div>
    </header>
    <section v-if="poster" class="alone">
      <div class="summary">
        <div class="eyebrow">{{ poster.year }} &nbsp; / &nbsp; 年度 AI 足迹</div>
        <h1>{{ poster.icon }} {{ poster.title }}</h1>
        <div class="numbers">
          <div
            v-for="(n, k) in {
              活跃天数: poster.days,
              调用次数: poster.requests,
              使用模型: poster.models,
              '累计 Token': poster.tokens
            }"
            :key="k"
          >
            <strong>{{ num(n) }}</strong
            >{{ k }}
          </div>
        </div>
        <p>
          {{ coverage(poster) }}<br />活跃记录{{
            poster.active_from ? '始于 ' + poster.active_from : '暂无数据'
          }}
          · 仅计留存记录
        </p>
        <RouterLink class="primary" :to="auth.isAuthenticated ? '/annual-report' : invite.replace(origin, '')"
          >{{ auth.isAuthenticated ? '查看我的年报' : '加入 ' + app.siteName }}<ArrowUpRight :size="17"
        /></RouterLink>
      </div>
    </section>
    <section v-else-if="!cfg || !v" class="alone">
      <div>
        <Sparkles class="accent" />
        <h2>{{ status }}</h2>
        <p v-if="countdown">距离开启还有 {{ remaining }}</p>
        <RouterLink
          v-if="!auth.isAuthenticated && !share"
          class="primary"
          :to="{ path: '/login', query: { redirect: '/annual-report' } }"
          >登录</RouterLink
        >
        <RouterLink v-else class="ghost" to="/home">返回首页</RouterLink>
      </div>
    </section>
    <section v-else-if="v.pending && !preview" class="alone">
      <div>
        <h2>正在整理年度足迹</h2>
        <p>还需处理 {{ v.pending }} 天的记录，完成后即可查看。</p>
        <button class="primary" @click="load">刷新进度</button>
      </div>
    </section>
    <template v-else>
      <div ref="deck" class="deck" @scroll.passive="scroll">
        <section v-for="(p, i) in list" :key="p" class="slide" :aria-label="titles[p]">
          <div class="inner" :class="p">
            <template v-if="p === 'cover'">
              <div class="art"><OrbitArt /></div>
              <div class="intro">
                <div class="eyebrow"><span class="dash"></span> 年度报告 &nbsp; / &nbsp; YEAR IN REVIEW</div>
                <div class="year">{{ v.year }}<sup>✦</sup></div>
                <h1>{{ cfg.headline }}</h1>
                <p>
                  从 {{ v.joined.split('-').join('.') }} 到统计日，<br />我们已经一起走过
                  <b>{{ num(v.together) }}</b> 天。
                </p>
                <button class="primary" @click="go(1)">展开我的年报 <ArrowDown :size="17" /></button>
              </div>
            </template>
            <template v-else-if="p === 'end'">
              <div class="summary">
                <div class="eyebrow">属于你的 {{ v.year }} &nbsp; · &nbsp; 年度称号</div>
                <h2>
                  <span class="accent">{{ v.icon }}</span> {{ v.title }}
                </h2>
                <p>{{ cfg.ending }}</p>
                <div class="numbers">
                  <div
                    v-for="(n, k) in {
                      活跃天数: v.days,
                      调用次数: v.requests,
                      使用模型: v.models,
                      '累计 Token': v.tokens
                    }"
                    :key="k"
                  >
                    <strong>{{ num(n) }}</strong
                    >{{ k }}
                  </div>
                </div>
                <p class="fine">
                  {{ coverage(v) }} · 活跃记录{{ v.active_from ? '始于 ' + v.active_from : '暂无数据'
                  }}<br />数据可能不连续，缺失日期未计入。{{
                    v.as_of ? '统计更新于 ' + v.as_of + '（北京时间）' : ''
                  }}
                </p>
                <template v-if="cfg.sharing && !preview">
                  <div class="row actions">
                    <button v-if="!v.share_id" class="primary" :disabled="busy" @click="action('share')">
                      <Sparkles :size="16" />生成匿名分享卡
                    </button>
                    <template v-else>
                      <button class="primary" @click="copy(publicLink)"><Copy :size="15" />复制分享链接</button>
                      <button class="ghost" @click="save"><Download :size="15" />下载海报</button>
                      <button class="textbutton" :disabled="busy" @click="action('revoke')">撤回链接</button>
                    </template>
                  </div>
                  <p class="fine">
                    只公开称号、上方四项数据与统计范围。海报二维码指向注册页。
                    <label v-if="aff" class="row">
                      <input type="checkbox" v-model="includeCode" /> 在链接与二维码中附上我的公开邀请码
                    </label>
                  </p>
                </template>
                <div class="row actions">
                  <template v-for="g in grants" :key="g.kind">
                    <button
                      v-if="g.value"
                      class="grant"
                      :disabled="!g.ready || busy || v.claimed.includes(g.kind)"
                      @click="action(g.kind)"
                    >
                      {{ g.title }} ·
                      {{ v.claimed.includes(g.kind) ? '已领取' : g.ready ? '领取' : '待达成' }} ${{
                        (g.value / 100).toFixed(2)
                      }}
                    </button>
                  </template>
                  <button v-if="!finished && !preview" class="textbutton" @click="finish">保存阅读进度</button>
                </div>
              </div>
            </template>
            <template v-else>
              <div class="eyebrow">
                <span class="dash"></span> {{ String(i).padStart(2, '0') }} &nbsp; / &nbsp; {{ titles[p] }}
              </div>
              <template v-if="p === 'calls'">
                <h2>
                  留下了 <em>{{ num(v.requests) }}</em> 次调用
                </h2>
                <p>
                  现存明细中的第一次调用，发生在 {{ v.first }}。<br />那一次，你选择了 <b>{{ v.first_model }}</b
                  >。
                </p>
                <div class="numbers">
                  <div>
                    <strong>{{ num(v.requests / Object.keys(v.daily).length) }}</strong
                    >每个有明细的活跃日平均调用
                  </div>
                  <div v-if="month">
                    <strong>{{ Number(month[0]) }} 月</strong>调用最密集 · {{ num(month[1]) }} 次
                  </div>
                  <div v-if="v.percentile != null">
                    <strong>{{ v.percentile }}%</strong>调用次数超过的用户比例 ·
                    {{ num(v.cohort) }} 位有明细用户
                  </div>
                </div>
              </template>
              <template v-if="p === 'tokens'">
                <h2>
                  <em>{{ num(v.tokens) }}</em> <br />个 Token 的往来
                </h2>
                <div class="stack">
                  <i
                    v-for="(n, j) in [v.input, v.output, v.read, v.write]"
                    :key="j"
                    :style="{ width: (100 * n) / v.tokens + '%' }"
                  ></i>
                </div>
                <div class="numbers">
                  <div
                    v-for="(n, k) in { 输入: v.input, 输出: v.output, 缓存读取: v.read, 缓存写入: v.write }"
                    :key="k"
                  >
                    <strong>{{ num(n) }}</strong
                    >{{ k }}
                  </div>
                </div>
              </template>
              <template v-if="p === 'models'">
                <h2>
                  最常见的搭档<br /><em>{{ v.top?.[0]?.name }}</em>
                </h2>
                <p>一共使用 {{ v.models }} 个模型，按请求的模型名统计。</p>
                <div v-for="(m, j) in v.top" :key="m.name" class="model">
                  <span>0{{ j + 1 }}</span
                  ><b>{{ m.name }}</b>
                  <div><i :style="{ width: (100 * m.count) / v.requests + '%' }"></i></div>
                  <span>{{ num(m.count) }} 次</span><b>{{ ((100 * m.count) / v.requests).toFixed(1) }}%</b>
                </div>
              </template>
              <template v-if="p === 'days'">
                <h2>
                  有 <em>{{ v.days }}</em> 天，我们见过
                </h2>
                <div class="calendar">
                  <i
                    v-for="(d, j) in cells"
                    :key="d.date"
                    :style="j === 0 ? { gridRow: ((new Date(d.date).getUTCDay() + 6) % 7) + 1 } : undefined"
                    :data-level="d.level"
                    :title="d.label"
                  ></i>
                </div>
                <p class="fine">
                  暗色为无记录，浅色为仅有活跃记录，越亮代表调用越多。<br />活跃记录从
                  {{ v.active_from }} 起，按留存日期去重，缺失日期不计。
                </p>
                <div class="numbers">
                  <div>
                    <strong>{{ v.streak }} 天</strong>最长连续活跃
                  </div>
                  <div>
                    <strong>{{ weekend }} 天</strong>周末活跃
                  </div>
                  <div v-if="best">
                    <strong>{{ best[0].slice(5) }}</strong
                    >明细峰值 · {{ num(best[1]) }} 次
                  </div>
                </div>
              </template>
              <template v-if="p === 'hours'">
                <h2>
                  灵感最常在 <em>{{ v.hourly.indexOf(peak) }} 点</em> 来访
                </h2>
                <div class="hours-chart">
                  <div v-for="(n, j) in v.hourly" :key="j" :title="j + ' 时 · ' + num(n) + ' 次'">
                    <i :class="{ peak: n === peak }" :style="{ height: (n / peak) * 100 + '%' }"></i
                    ><small v-if="j % 4 === 0">{{ j }}时</small>
                  </div>
                </div>
                <p>
                  北京时间 0 点至 6 点前，你留下了
                  {{ num(v.hourly.slice(0, 6).reduce((a, b) => a + b, 0)) }} 次调用。
                </p>
              </template>
              <template v-if="p === 'media'">
                <h2>灵感，有了画面。</h2>
                <div class="numbers">
                  <div v-if="v.images">
                    <strong>{{ num(v.images) }} 张</strong>生成图片
                  </div>
                  <div v-if="v.videos">
                    <strong>{{ num(v.videos) }} 个</strong>生成视频
                  </div>
                  <div v-if="v.measured">
                    <strong>{{ num(v.playback / 1000) }} 秒</strong>{{ v.measured }} 条实测视频总时长
                  </div>
                </div>
                <p v-if="v.resolution">记录到的作品分辨率 {{ v.resolution }}</p>
                <p v-else-if="v.videos && !v.measured">没有实测时长的作品仅统计数量。</p>
              </template>
              <template v-if="p === 'speed'">
                <h2>每一次回应，<br />都在争取时间。</h2>
                <div class="numbers">
                  <div>
                    <strong>{{ v.cache < 0 ? '暂无数据' : v.cache.toFixed(1) + '%' }}</strong
                    >缓存命中率
                  </div>
                  <div>
                    <strong>{{ v.ttft ? num(v.ttft) + ' ms' : '暂无数据' }}</strong
                    >平均首 Token 延迟
                  </div>
                  <div>
                    <strong>{{ v.tps ? num(v.tps) + ' t/s' : '暂无数据' }}</strong
                    >输出速度
                  </div>
                </div>
                <p class="fine">
                  只统计文本 Token
                  计费记录。缓存命中率按读取量占输入与缓存读写总量计算。速度仅含首字与总耗时有效的请求。
                </p>
              </template>
              <template v-if="p === 'wallet' && v.wallet">
                <h2>这一年的投入</h2>
                <button class="ghost" @click="money = !money">
                  <EyeOff v-if="money" :size="16" /><Eye v-else :size="16" />{{
                    money ? '隐藏金额' : '仅自己查看金额'
                  }}
                </button>
                <div class="numbers">
                  <div
                    v-for="(n, k) in {
                      钱包调用: v.wallet.balance,
                      订阅用量: v.wallet.subscription,
                      '充值净入账（含赠金）': v.wallet.credit - v.wallet.refund,
                      订单原赠金: v.wallet.bonus,
                      已退款: v.wallet.refund,
                      邀请返利: v.wallet.affiliate,
                      最高抽奖奖励: v.wallet.prize / 100
                    }"
                    :key="k"
                  >
                    <strong>{{ money ? '$' + n.toFixed(4) : '••••' }}</strong
                    >{{ k }}
                  </div>
                </div>
                <p class="fine">
                  调用以明细为准，充值按报告年度已支付的余额订单及当前退款状态统计。金额单位 USD，分享不含账单。
                </p>
              </template>
              <template v-if="p === 'friends'">
                <h2>这一年，<em>一起发光</em>。</h2>
                <div class="numbers">
                  <div
                    v-for="(n, k) in {
                      邀请好友: v.invited,
                      签到天数: v.checkins,
                      转盘抽奖: v.draws,
                      获奖节日活动: v.festivals
                    }"
                    :key="k"
                  >
                    <strong>{{ n }}</strong
                    >{{ k }}
                  </div>
                </div>
                <p>按本年度留存的注册、邀请和领奖记录统计。</p>
              </template>
              <p v-if="p !== 'friends'" class="fine scope">{{ coverage(v) }} · 北京时间</p>
            </template>
          </div>
        </section>
      </div>
      <nav>
        <button
          v-for="(p, i) in list"
          :key="p"
          :class="{ current: index === i }"
          :aria-current="index === i ? 'step' : undefined"
          :aria-label="titles[p]"
          :title="titles[p]"
          @click="go(i)"
        ></button>
      </nav>
      <footer>
        <span
          ><b>{{ String(index + 1).padStart(2, '0') }}</b> / {{ String(list.length).padStart(2, '0') }} &nbsp;
          {{ titles[list[index]] }}</span
        >
        <div class="progress"><i :style="{ width: ((index + 1) / list.length) * 100 + '%' }"></i></div>
        <button class="textbutton" @click="go(end ? 0 : index + 1)">
          {{ end ? '再看一次' : '下一页' }}<ArrowUp v-if="end" :size="15" /><ArrowDown v-else :size="15" />
        </button>
      </footer>
    </template>
  </main>
</template>

<style scoped>
.yearbook {
  --sky: #91caff;
  --sea: #3868ed;
  --deep: #16295e;
  --gold: #ffd597;
  --line: #cee1ff38;
  --soft: #aec0e0;
  position: fixed;
  inset: 0;
  isolation: isolate;
  overflow: hidden;
  color: #f6f8ff;
  background:
    radial-gradient(ellipse at 74% 48%, var(--deep), transparent 61%),
    linear-gradient(136deg, #080e22, #0c142b 60%, #070d1d);
  font:
    16px/1.6 system-ui,
    'PingFang SC',
    sans-serif;
  color-scheme: dark;
}
.aurora {
  --sky: #8affdc;
  --sea: #008f98;
  --deep: #073e4a;
  --gold: #fff2ad;
}
.sunset {
  --sky: #ffab97;
  --sea: #c34969;
  --deep: #51204c;
  --gold: #ffe198;
}
.backdrop,
.stars {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: -1;
  object-fit: cover;
}
.backdrop {
  opacity: 0.22;
}
.stars i {
  position: absolute;
  width: 1.4px;
  height: 1.4px;
  background: #eaf4ff;
  border-radius: 50%;
}
.stars i:nth-child(7n) {
  box-shadow: 0 0 7px 1px var(--sky);
  width: 2.5px;
  height: 2.5px;
}
header,
footer {
  position: absolute;
  z-index: 2;
  left: 5.3%;
  right: 5.3%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
}
header {
  top: max(26px, env(safe-area-inset-top));
}
footer {
  bottom: max(26px, env(safe-area-inset-bottom));
  font-size: 13px;
  letter-spacing: 1px;
  color: var(--soft);
}
footer b,
.intro b,
.model b {
  color: white;
}
button,
a,
.row {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
button,
a {
  color: inherit;
  justify-content: center;
  text-decoration: none;
  transition: 0.2s;
  cursor: pointer;
}
button:hover,
a:hover {
  color: var(--gold);
}
button:disabled {
  opacity: 0.5;
  cursor: default;
}
button:focus-visible,
a:focus-visible {
  outline: 2px solid var(--sky);
  outline-offset: 4px;
}
.brand {
  font-size: 16px;
  min-width: 0;
}
.brand b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 36vw;
}
.edition,
.eyebrow {
  font:
    500 12px/1.6 ui-monospace,
    monospace;
  letter-spacing: 0.16em;
  color: var(--soft);
}
.eyebrow {
  color: var(--sky);
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 22px;
}
.dash {
  width: 34px;
  height: 1px;
  background: currentColor;
}
.deck,
.alone {
  height: 100%;
  overflow-y: auto;
  position: relative;
  scroll-snap-type: y proximity;
  overscroll-behavior: contain;
  scrollbar-width: none;
}
.deck::-webkit-scrollbar {
  display: none;
}
.slide,
.alone {
  display: grid;
  place-items: center;
  min-height: 100%;
  padding: 92px 9vw;
  scroll-snap-align: start;
  position: relative;
  overflow-x: clip;
  grid-template-columns: minmax(0, 1fr);
}
.inner,
.alone > div {
  width: min(100%, 1100px);
  position: relative;
}
.inner.cover {
  width: min(100%, 1280px);
  display: flex;
  align-items: center;
}
.intro {
  z-index: 1;
  width: 51%;
}
.art {
  position: absolute;
  width: min(59%, 80vh);
  right: -2%;
  animation: float 12s ease-in-out infinite;
}
@keyframes float {
  50% {
    transform: translateY(-9px);
  }
}
.year {
  display: flex;
  align-items: start;
  font: 550 clamp(90px, 11.4vw, 173px)/1 system-ui;
  letter-spacing: -0.083em;
  margin: 0 0 22px -0.052em;
}
.year sup {
  font-size: 0.28em;
  margin: 0.6em 0 0 0.42em;
  color: var(--gold);
}
h1,
h2 {
  font-size: clamp(34px, 4.7vw, 72px);
  line-height: 1.24;
  font-weight: 640;
  letter-spacing: -0.045em;
  text-wrap: balance;
  overflow-wrap: anywhere;
}
h1 {
  font-size: clamp(34px, 3.9vw, 62px);
}
h2 em,
.accent {
  color: var(--gold);
  font-style: normal;
}
p {
  font-size: clamp(15px, 1.35vw, 20px);
  color: var(--soft);
  line-height: 1.85;
  margin: 24px 0;
  overflow-wrap: anywhere;
}
p.fine {
  font-size: 13px;
  margin: 14px 0;
  line-height: 1.8;
}
p.scope {
  margin: 32px 0 0;
}
.primary,
.ghost,
.round,
.grant {
  font-size: 14px;
  font-weight: 600;
  border-radius: 40px;
  padding: 13px 23px;
  background: #f6f7ff;
  color: #0d1a35;
  gap: 16px;
  border: 1px solid transparent;
}
.primary:hover {
  color: #0d1a35;
  background: var(--gold);
  transform: translateY(-2px);
}
.intro .primary {
  margin-top: 12px;
}
.ghost,
.round,
.grant {
  background: #c0d4ff0d;
  color: white;
  border-color: var(--line);
}
.round {
  padding: 10px;
}
.textbutton {
  font-size: 13px;
  min-height: 36px;
}
.grant {
  padding: 8px 14px;
  font-size: 12px;
}
nav {
  position: absolute;
  right: 4%;
  top: 50%;
  transform: translateY(-50%);
  display: grid;
}
nav button {
  height: 26px;
  width: 32px;
}
nav button:after {
  content: '';
  height: 5px;
  width: 5px;
  background: #afc5f074;
  border-radius: 6px;
}
nav button.current:after,
nav button:hover:after {
  background: var(--gold);
  height: 17px;
}
.progress,
.stack,
.model div {
  background: var(--line);
  height: 2px;
  flex: 1;
  border-radius: 5px;
}
.progress i,
.model i {
  display: block;
  height: 100%;
  background: var(--sky);
  transition: width 0.4s;
  border-radius: 6px;
}
.stack {
  display: flex;
  height: 14px;
  margin: 44px 0;
  overflow: hidden;
}
.stack i,
.model i {
  background: var(--sky);
}
.stack i:nth-child(2) {
  background: var(--gold);
}
.stack i:nth-child(3) {
  background: #84e7cc;
}
.stack i:nth-child(4) {
  background: #b49cfb;
}
.numbers {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(190px, 100%), 1fr));
  gap: 24px 16px;
  margin: 38px 0 24px;
}
.numbers div {
  border-top: 1px solid var(--line);
  padding-top: 18px;
  font-size: 14px;
  color: var(--soft);
}
.numbers strong {
  display: block;
  color: white;
  font-size: clamp(22px, 2.3vw, 36px);
  letter-spacing: -0.04em;
  overflow-wrap: anywhere;
  line-height: 1.35;
  font-weight: 570;
  margin-bottom: 6px;
}
.model {
  display: grid;
  grid-template-columns: 34px minmax(110px, 1fr) 1fr 105px 68px;
  gap: 15px;
  align-items: center;
  border-top: 1px solid var(--line);
  padding: 13px 0;
  color: var(--soft);
  font-size: 14px;
}
.model b {
  overflow-wrap: anywhere;
  font-weight: 500;
}
.model div {
  height: 7px;
}
.model :nth-last-child(-n + 2) {
  text-align: right;
}
.calendar {
  display: grid;
  grid-template-rows: repeat(7, 1fr);
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: clamp(2px, 0.28vw, 5px);
  margin: 32px 0 0;
}
.calendar i {
  aspect-ratio: 1;
  border-radius: 2px;
  background: #b7cfff12;
}
.calendar i[data-level='1'] {
  background: #99b0d356;
}
.calendar i[data-level='2'] {
  background: color-mix(in srgb, var(--sea), transparent 42%);
}
.calendar i[data-level='3'] {
  background: var(--sea);
}
.calendar i[data-level='4'] {
  background: var(--sky);
}
.calendar i[data-level='5'] {
  background: var(--gold);
}
.hours-chart {
  display: flex;
  gap: 1%;
  height: clamp(130px, 28vh, 300px);
  margin: 38px 0 52px;
  border-bottom: 1px solid var(--line);
  background: repeating-linear-gradient(to bottom, var(--line), transparent 1px, transparent 25%);
}
.hours-chart div {
  flex: 1;
  position: relative;
  display: flex;
  align-items: flex-end;
}
.hours-chart i {
  width: 100%;
  display: block;
  background: linear-gradient(var(--sky), var(--sea));
  border-radius: 5px 5px 0 0;
}
.hours-chart i.peak {
  background: var(--gold);
}
.hours-chart small {
  position: absolute;
  white-space: nowrap;
  top: 104%;
  color: var(--soft);
}
.summary {
  max-width: 940px;
  margin: auto;
}
.actions {
  flex-wrap: wrap;
  gap: 12px;
}
.wallet h2 {
  margin-bottom: 22px;
}
@media (max-width: 760px) {
  header,
  footer {
    left: 6%;
    right: 6%;
    gap: 12px;
  }
  header {
    top: max(16px, env(safe-area-inset-top));
  }
  footer {
    bottom: max(14px, env(safe-area-inset-bottom));
    font-size: 11px;
  }
  .edition {
    white-space: nowrap;
    font-size: 9px;
    letter-spacing: 0.06em;
  }
  .brand {
    font-size: 13px;
    gap: 4px;
  }
  .slide,
  .alone {
    padding: 80px 7vw;
  }
  .inner.cover {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
  }
  .art {
    position: relative;
    width: min(90%, 38svh);
    right: auto;
  }
  .intro {
    width: 100%;
    text-align: center;
  }
  .intro p {
    font-size: 14px;
    margin: 14px 0;
  }
  .intro .eyebrow {
    justify-content: center;
    margin-bottom: 8px;
    font-size: 10px;
  }
  .intro .dash,
  nav {
    display: none;
  }
  .year {
    justify-content: center;
    margin: 0 0 12px;
    font-size: clamp(68px, 10svh, 100px);
  }
  h1 {
    font-size: 32px;
  }
  h2 {
    font-size: clamp(27px, 7vw, 40px);
  }
  .eyebrow {
    font-size: 11px;
  }
  p.fine {
    font-size: 12px;
  }
  .numbers {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    margin: 22px 0;
  }
  .numbers div {
    font-size: 12px;
    padding-top: 10px;
  }
  .numbers strong {
    font-size: clamp(18px, 5vw, 28px);
  }
  .calendar {
    grid-template-rows: repeat(14, 1fr);
  }
  .model {
    grid-template-columns: 18px 1fr auto 48px;
    gap: 8px;
    font-size: 12px;
    padding: 10px 0;
  }
  .model div {
    grid-column: 2/-1;
    grid-row: 2;
    height: 3px;
  }
  .primary,
  .ghost {
    font-size: 13px;
    padding: 11px 15px;
    gap: 9px;
  }
  .actions {
    gap: 7px;
  }
}
@media (max-width: 460px) {
  .edition-label {
    display: none;
  }
  .brand b {
    max-width: 60vw;
  }
}
@media (max-height: 570px) {
  nav {
    display: none;
  }
  .art {
    width: min(50%, 60vh);
  }
  .year {
    font-size: 68px;
  }
  .slide {
    padding-block: 75px;
  }
  .deck {
    scroll-snap-type: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .art {
    animation: none;
  }
  * {
    transition: none !important;
  }
}
</style>
