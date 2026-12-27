<template>
  <main class="festival" :class="{ gala: cfg?.theme === 'celebration' }">
    <template v-if="cfg && data">
      <section class="sky" :style="background ? {background:'linear-gradient(115deg,#0007,transparent),'+background} : undefined">
        <div v-if="cfg.ops?.snow!==false && snow" class="flakes" aria-hidden="true"></div>
        <nav class="wrap topbar">
          <RouterLink class="brand" to="/home">
            <img :src="siteLogo || '/logo.svg'" width="30" height="30" alt=""/>
            <strong>{{ app.siteName }}</strong>
          </RouterLink>
          <div class="links">
            <a v-if="check?.enabled || wheel?.enabled" href="#play">每日福利</a>
            <a v-if="cfg.ops" href="#stars" @click="hub?.openShop()">星星商城</a>
            <a v-if="games.length" href="#social">{{ games.length===2?'助力砍价':games[0]==='cut'?'砍一刀':'邀请助力' }}</a>
            <a v-if="cfg.invite && data.affiliate_enabled" href="#invite">邀请好友</a>
            <a v-if="cfg.recharge && data.payment_enabled" href="#recharge">充值礼遇</a>
            <a v-if="cfg.card" href="#card">AI 贺卡</a>
          </div>
          <RouterLink class="console" :to="auth.isAuthenticated ? '/dashboard' : login">
            {{ auth.isAuthenticated ? '进入控制台' : '登录参与' }}<ArrowUpRight :size="16"/>
          </RouterLink>
        </nav>
        <div class="wrap hero">
          <div class="copy">
            <div class="overline"><span/>{{ christmas ? 'MERRY CHRISTMAS' : 'SPECIAL CELEBRATION' }}<span/></div>
            <h1 :class="{ long: cfg.title.length > 7 }">{{ cfg.title }}<Sparkles aria-hidden="true"/></h1>
            <p>{{ cfg.subtitle }}</p>
            <div class="countdown">
              <span>{{ preview ? '只读预览' : ended ? '本期活动已结束' : before ? '距离活动开始' : '距离活动结束' }}</span>
              <template v-if="!ended && !preview">
                <template v-for="(unit, i) in ['天','时','分','秒']" :key="unit"><b>{{ clock[i] }}</b>{{ unit }}</template>
              </template>
            </div>
            <button class="rules" @click="show('rules')">活动规则 <ChevronRight :size="14"/></button>
            <button v-if="cfg.ops?.snow" class="rules" @click="toggleSnow">{{ snow?'关闭飘雪':'开启飘雪' }}</button>
          </div>
          <WinterScene v-if="christmas" class="scene" />
          <img v-else class="scene celebration" :src="parcel" alt=""/>
        </div>
        <svg class="hills" viewBox="0 0 1440 80" preserveAspectRatio="none" aria-hidden="true">
          <path d="M0 0Q180 49 441 38T915 45T1440 10V80H0" fill="#deeae1"/>
          <path d="M0 17Q175 61 490 44T810 50T1440 18V80H0" fill="#fcf9f0"/>
        </svg>
      </section>

      <div class="wrap content">
        <section class="summary panel">
          <div v-for="stat in stats" :key="stat.name" class="stat">
            <span class="stat-icon"><component :is="stat.icon" :size="21" /></span>
            <div><small>{{ stat.name }}</small><strong>{{ auth.isAuthenticated ? stat.value : '—' }}</strong></div>
          </div>
          <button class="history" @click="openHistory"><ScrollText :size="16"/> 我的奖励 <ChevronRight :size="14"/></button>
        </section>
        <section v-if="cfg.invite && data.affiliate_enabled" id="invite" class="panel extra">
          <header><span class="stamp"><Users :size="20"/></span><h2>{{ before && data.warmup_invite ? '预热邀请已开启' : '邀请好友，共享好礼' }}</h2></header>
          <div class="invite-lines">
            <div>
              <p v-for="item in invitation" :key="item.title">
                <strong>{{ item.title }}</strong><span v-if="item.pair.inviter">你得 <b>${{ item.pair.inviter }}</b></span><span v-if="item.pair.invitee">好友得 <b>${{ item.pair.invitee }}</b></span>
              </p>
              <small v-if="before">{{ data.warmup_invite ? '现在即可邀请好友，充值奖励在正式开场后生效。' : '当前展示活动期间的奖励，开放后即可邀请。' }}</small>
              <small>奖励发至返利账户，受预算、上限、冻结期及风控规则限制。<RouterLink to="/affiliate">查看邀请记录 ↗</RouterLink></small>
            </div>
            <div class="invite-actions">
              <button class="action" :disabled="!canInvite" @click="copyInvite()">
                <Copy :size="16"/>{{ auth.isAuthenticated ? '复制邀请链接' : '登录后邀请' }}
              </button>
              <button v-if="auth.isAuthenticated" class="action message" :disabled="!canInvite" @click="copyInvite(true)">
                <MailOpen :size="16"/>复制邀请语
              </button>
            </div>
          </div>
          <p v-if="data.exhausted" class="invite-hint">活动剩余预算不足，暂时无法邀请。</p>
          <p v-else-if="app.cachedPublicSettings?.registration_enabled===false" class="invite-hint">网站暂未开放注册。</p>
          <div v-if="canInvite && auth.isAuthenticated" class="invite-preview">
            <small>{{ personalLink ? '邀请语预览 · 已生成你的专属链接' : '邀请语预览 · 复制时自动带上你的专属链接' }}</small>
            <p>{{ inviteMessage(cfg, personalLink || '〔个人注册链接〕') }}</p>
            <textarea v-if="manualCopy" aria-label="请手动复制" :value="manualCopy" readonly @focus="($event.target as HTMLTextAreaElement).select()"/>
          </div>
        </section>
        <div v-if="notice" class="notice" role="status">{{ notice }} <button @click="load">刷新</button></div>
        <div v-if="cfg.paused" class="notice">活动已暂停，暂时不能领奖或兑换。</div>
        <div v-else-if="data.exhausted && live" class="notice">当前活动预算已用完，暂停发奖。</div>
        <section id="play" class="panels">
          <article v-if="check?.enabled" class="panel play">
            <header><span class="stamp"><CalendarCheck :size="19"/></span><h2>每日拆礼盒</h2><small>每日 1 次</small></header>
            <div class="activity">
              <div class="art parcel" :class="{ shake: busy === 'check_in' }"><img :src="parcel" alt="金色丝带礼盒" /></div>
              <div class="detail">
                <p>今日消费满 {{ money(check.threshold_cents) }} 可拆</p>
                <strong>{{ money(check.min_reward_cents) }} – {{ money(check.max_reward_cents) }}</strong>
                <div class="track"><i :style="{width: Math.min(100,spent/check.threshold_cents*100)+'%'}"/></div>
                <small>{{ status?.checked_in ? '今日已领取，明天再来' : checkGap ? '还差 '+money(checkGap)+' 解锁' : '已达标，快来拆礼盒吧' }}</small>
                <button class="action red" :disabled="blocked || (auth.isAuthenticated && (!!status?.checked_in || checkGap > 0))" @click="participate('check_in')">
                  <Gift :size="17"/>{{ actionLabel('check_in') }}
                </button>
              </div>
            </div>
          </article>
          <article v-if="wheel?.enabled" class="panel play">
            <header><span class="stamp green"><Dices :size="20"/></span><h2>幸运转盘</h2><small>每日最多 {{ wheel.daily_limit }} 次</small></header>
            <div class="activity">
              <div class="art wheel" aria-hidden="true">
                <div class="spinning" :style="{background: gradient, transform: 'rotate('+rotation+'deg)'}">
                  <div v-for="(p,i) in wheel.prizes" :key="i" class="slice" :style="{transform: 'rotate('+(i*sector)+'deg)'}">
                    <b :class="{tiny: wheel.prizes.length>7 || p.reward_cents>=10000}">{{ p.reward_cents ? '$'+(p.reward_cents/100) : '再来' }}</b>
                    <Star v-if="wheel.prizes.length<=7" :size="11" fill="currentColor"/>
                  </div>
                </div>
                <i class="pin"/><div class="center"><Star fill="currentColor" :size="19"/></div>
              </div>
              <div class="detail">
                <p>每消费 {{ money(wheel.threshold_cents) }} 获 1 次机会</p>
                <strong>最高 {{ money(maxPrize) }}</strong>
                <small>{{ wheelHint }}</small>
                <button class="action" :disabled="blocked || (auth.isAuthenticated && !draws)" @click="participate('wheel')">
                  <RotateCw :size="16"/>{{ actionLabel('wheel') }}
                </button>
              </div>
            </div>
          </article>
        </section>

        <div v-if="wheel?.enabled && data.stats.winners?.length" class="winners">
          <strong><Megaphone :size="17"/> 中奖动态</strong>
          <span v-for="(entry,i) in data.stats.winners.slice(0,4)" :key="i">
            {{ shanghai(entry.time).slice(-5) }} 有人抽中了 <b>{{ money(entry.cents) }}</b>
          </span>
        </div>
        <section v-if="social && (games.length || shared)" id="social" ref="socialRef" class="social-games" aria-label="好友互动">
          <div v-if="shared && !games.includes(shared.kind)" class="notice">这项好友活动暂未开启。</div>
          <FestivalShareCard v-for="game in games" :key="cfg.key+game+(shared?.code || '')"
            :kind="game" :cfg="cfg" :options="social" :progress="progress" :incoming="shared?.kind===game?shared.code:''"
            :signed="auth.isAuthenticated" :login="login" :preview="preview" :loading="loading" :registration="!!app.cachedPublicSettings?.registration_enabled"
            :disabled="preview || !!busy || loading || !live || !!cfg.paused || !!notice" :exhausted="data.exhausted" @refresh="refreshHub"/>
        </section>
        <FestivalHub v-if="cfg.ops" :key="cfg.key" ref="hub" :cfg="cfg" :o="cfg.ops" :progress="progress" :now="now"
          :disabled="preview || !!busy || loading || !live || !!cfg.paused || !!notice" :signed="auth.isAuthenticated"
          :invite="cfg.invite && data.affiliate_enabled" :can-invite="canInvite" :login="login" @refresh="refreshHub" @invite="copyInvite"/>
        <section v-if="cfg.recharge && data.payment_enabled" id="recharge" class="panel extra">
          <header><span class="stamp green"><Wallet :size="19"/></span><h2>节日充值礼遇</h2>
            <RouterLink v-if="live && !preview" to="/purchase">{{ data.exhausted || cfg.paused ? '普通充值' : '去充值' }} <ArrowUpRight :size="16"/></RouterLink>
          </header>
          <p v-if="data.exhausted || cfg.paused">节日赠金暂不可用，仍可按日常规则充值。</p>
          <div v-else class="tiers">
            <div v-for="tier in cfg.tiers" :key="tier.min_amount">
              <strong>+{{ tier.bonus_percent }}%</strong><span>单笔满 ${{ tier.min_amount }}</span>
            </div>
          </div>
          <small>仅限余额充值，取单笔满足的最高档位，不叠加首充赠金。预算有限，以订单确认为准。</small>
        </section>
        <section v-if="cfg.card" id="card" class="panel extra greeting">
          <div><header><span class="stamp"><MailOpen :size="19"/></span><h2>给好友一张 AI 贺卡</h2></header>
            <p>将节日提示词带入 Muse 生图，编辑后再生成。按模型正常计费。</p>
          </div>
          <button class="action" :disabled="preview || !live" @click="makeCard"><WandSparkles :size="17"/>去制作贺卡</button>
        </section>
        <footer>{{ period }} · 北京时间 <button @click="show('rules')">活动规则</button></footer>
      </div>
      <dialog ref="modal" class="panel modal" aria-labelledby="dialog-title" @click.self="modal?.close()">
        <section>
          <button class="close" aria-label="关闭" @click="modal?.close()"><X :size="19"/></button>
          <h2 id="dialog-title">{{ dialogTitle }}</h2>
          <template v-if="mode === 'rules'">
            <p>{{ period }}（北京时间，结束时刻不含）</p>
            <p v-if="check?.enabled || wheel?.enabled">仅计活动期间的余额消费，每日零点重置。签到和转盘可共享当日消费进度。抽奖按后台奖项权重随机，扇区大小不代表概率。</p>
            <p v-if="wheel?.enabled">转盘奖项：{{ wheel.prizes.map(p => p.name+' '+money(p.reward_cents)).join('、') }}。</p>
            <p v-if="social?.boost_enabled">发起助力后，每位好友可帮你点亮一次星星，直接计入星星余额。助力人数不计入注册邀请榜。</p>
            <p v-if="social?.cut_enabled">每人每期可发起一次砍价，每位好友可帮砍一刀。砍至零元后请在活动结束前领取余额红包，领取时需有足够预算。</p>
            <p v-if="social && games.length">两种玩法分别计次，每种最多帮 {{ social.help_limit }} 位好友，不能帮自己。参与需要登录，受账号、网络和浏览器限制。</p>
            <p v-if="cfg.invite && data.affiliate_enabled">新用户注册时首次绑定邀请关系可获得注册奖励。充值邀请奖励按好友在线实充达标计算，不含赠金、兑换码或订阅。{{ cfg.rewards.every_recharge ? '每笔达标均可获奖。' : '每位好友仅限首次达标，曾获充值奖励的好友不再重复发放。' }}活动期间不叠加比例返利。</p>
            <p>每日及整期奖励预算有限，剩余额度不足时无法发奖。签到与抽奖奖励直接计入站内余额，邀请奖励需在返利账户解冻后转入余额。</p>
          </template>
          <template v-else-if="mode === 'history'">
            <p>累计获得 {{ money(data.stats.earned) }} · 最近 30 笔</p>
            <div v-for="(entry,i) in data.stats.entries" :key="i" class="entry">
              <span>{{ names[entry.kind] }}</span><small>{{ shanghai(entry.time).slice(5).replace('T',' ') }}</small><b>+{{ money(entry.cents) }}</b>
            </div>
            <p v-if="!data.stats.entries?.length">还没有奖励，去参加活动吧。</p>
          </template>
          <template v-else-if="result">
            <img :src="parcel" class="result-art" alt=""/>
            <strong class="won">{{ money(result.reward_cents) }}</strong>
            <p class="result-note">{{ result.reward_cents ? '奖励已存入你的余额' : '再接再厉，下次好运' }}</p>
            <button class="action" @click="modal?.close()">知道了</button>
          </template>
        </section>
      </dialog>
    </template>
    <div v-else class="blank">
      <Gift :size="42"/><h2>{{ loading ? '正在准备礼物…' : notice || '暂时没有开放的节日活动' }}</h2>
      <button v-if="notice" @click="load">重试</button>
      <RouterLink to="/home">返回首页</RouterLink>
    </div>
  </main>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, nextTick, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ArrowUpRight, CalendarCheck, ChevronRight, Coins, Copy, Dices, Gift, MailOpen, Megaphone, RotateCw, ScrollText, Sparkles, Star, Users, Wallet, WandSparkles, X } from '@/components/icons/siteGlyphs'
import FestivalShareCard from '@/components/festival/FestivalShareCard.vue'
import FestivalHub from '@/components/festival/FestivalHub.vue'
import { getProgress, type SocialGame, type FestivalProgress, grantNames, themes, getFestival, manageFestival, money, shanghai, type Festival } from '@/api/festival'
import { claimReward, getRewardActivityStatus, type RewardActivityClaim, type RewardActivityKind, type RewardActivityStatus } from '@/api/rewardActivities'
import { getAffiliateDetail } from '@/api/user'
import { inviteMessage, registrationLink } from '@/components/festival/promotion'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'
import { extractApiErrorMessage } from '@/utils/apiError'
import WinterScene from '@/components/festival/WinterScene.vue'
import parcel from '@/assets/festival/parcel.svg'

const app = useAppStore()
const siteLogo = computed(() => sanitizeUrl(app.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const auth = useAuthStore()
const router = useRouter()
const route=useRoute()
const preview = route.name === 'AdminFestivalPreview'
const key=computed(()=>String(route.query?.key || ''))
const shared=computed(()=>{
  if(preview)return null
  for(const kind of ['boost','cut'] as const){
    const code=route.query?.[kind]
    if(typeof code==='string' && code)return {kind,code:code.slice(0,64)}
  }
  return null
})
const socialRef=ref<HTMLElement>()
const social=computed(()=>cfg.value?.ops?.social)
const games=computed<SocialGame[]>(()=>{
  const out:SocialGame[]=[]
  if(social.value?.boost_enabled)out.push('boost')
  if(social.value?.cut_enabled)out.push('cut')
  return out
})
const snow=ref(localStorage.getItem('festival-snow')!=='off')
const hub=ref<InstanceType<typeof FestivalHub>>()
const progress=ref<FestivalProgress>()
const draws=computed(()=>(status.value?.draws_available ?? 0)+(progress.value?.draws || 0))
const background=computed(()=>cfg.value?.ops?.background || themes[cfg.value?.theme || 'christmas']?.[1])
function toggleSnow(){
  snow.value=!snow.value
  localStorage.setItem('festival-snow',snow.value?'on':'off')
}
function refreshHub(){
  void load()
  void auth.refreshUser().catch(()=>{})
}
const login = computed(()=>{
  const args=new URLSearchParams()
  if(key.value)args.set('key',key.value)
  if(shared.value)args.set(shared.value.kind,shared.value.code)
  return '/login?redirect=/christmas'+(args.size?encodeURIComponent('?'+args.toString()):'')
})
const { copyToClipboard } = useClipboard()
const data = ref<Festival|null>(null)
const cfg = computed(() => data.value?.config)
const christmas = computed(() => cfg.value?.theme === 'christmas')
const check = computed(() => cfg.value?.activities.check_in)
const wheel = computed(() => cfg.value?.activities.wheel)
const status = ref<RewardActivityStatus>()
const notice = ref('')
const busy = ref<RewardActivityKind>()
const loading = ref(true)
const now = ref(Date.now())
let skew = 0
const start = computed(() => cfg.value ? Date.parse(cfg.value.starts_at) : 0)
const end = computed(() => cfg.value ? Date.parse(cfg.value.ends_at) : 0)
const before = computed(() => now.value < start.value)
const ended = computed(() => now.value >= end.value)
const live = computed(() => !before.value && !ended.value)
const blocked = computed(() => preview || !!cfg.value?.paused || !!busy.value || loading.value || !!notice.value || !live.value || data.value?.exhausted)
const period = computed(() => cfg.value ? [cfg.value.starts_at,cfg.value.ends_at].map(x => shanghai(x).replace('T',' ')).join(' 至 ') : '')
const clock = computed(() => {
  const t = Math.max(0, Math.floor(((before.value ? start.value : end.value)-now.value)/1000))
  return [Math.floor(t/86400), Math.floor(t/3600)%24, Math.floor(t/60)%60, t%60].map(n => String(n).padStart(2,'0'))
})
const spent = computed(() => status.value?.spent_cents || 0)
const checkGap = computed(() => Math.max(0,(check.value?.threshold_cents || 0)-spent.value))
const stats = computed(() => [
  { name: '今日消费', value: money(spent.value), icon: Wallet },
  { name: '可用抽奖次数', value: draws.value+' 次', icon: Dices },
  { name: '已邀请好友', value: (data.value?.stats.invited ?? 0)+' 人', icon: Users },
  { name: '累计奖励', value: money(data.value?.stats.earned ?? 0), icon: Coins },
])
const invitation = computed(() => {
  const r = cfg.value!.rewards
  return [
    { title: '好友注册并绑定', pair: r.signup },
    { title: '好友'+(r.every_recharge ? '每次' : '首次')+'单笔实充满 $'+r.min_recharge, pair: r.recharge },
  ].filter(i => i.pair.inviter || i.pair.invitee)
})
const rotation = ref(0)
const sector = computed(() => 360/(wheel.value?.prizes.length || 1))
const gradient = computed(() => {
  const colors = ['#c8392f','#15715a','#db9230','#bf3828','#16624f','#d58b26']
  return 'conic-gradient(from -'+sector.value/2+'deg,'+(wheel.value?.prizes || []).map((_,i) => colors[i%6]+' '+i*sector.value+'deg '+(i+1)*sector.value+'deg').join(',')+')'
})
const maxPrize = computed(() => Math.max(0,...(wheel.value?.prizes || []).map(p => p.reward_cents)))
const wheelHint = computed(() => {
  const s = status.value
  if (!s || !wheel.value) return '每日零点重置机会'
  if (progress.value?.draws) return '当前可抽 '+draws.value+' 次，含兑换 '+progress.value.draws+' 次'
  if (s.draws_used >= wheel.value.daily_limit) return '今日次数已用完'
  if (s.draws_available) return '当前可抽 '+s.draws_available+' 次'
  return '还差 '+money(wheel.value.threshold_cents-Math.max(0,spent.value-s.draw_spend_used_cents))+' 解锁'
})
const modal = ref<HTMLDialogElement>()
const mode = ref<'rules'|'history'|'result'>('rules')
const result = ref<RewardActivityClaim>()
const names = grantNames
const dialogTitle = computed(() => mode.value === 'rules' ? '活动规则' : mode.value === 'history' ? '我的奖励' : result.value?.prize_name || '礼盒已拆开')
async function show(tab: typeof mode.value) {
  mode.value = tab
  await nextTick()
  modal.value?.showModal()
}
function openHistory() {
  if (!auth.isAuthenticated) return router.push(login.value)
  void show('history')
}
function actionLabel(kind: RewardActivityKind) {
  if (preview) return '只读预览'
  if (!live.value) return before.value ? '即将开启' : '活动已结束'
  if (data.value?.exhausted) return '额度已用完'
  if (!auth.isAuthenticated) return '登录参与'
  if (busy.value === kind) return kind === 'wheel' ? '抽奖中…' : '拆开中…'
  return kind === 'wheel' ? '开始抽奖' : status.value?.checked_in ? '今日已领取' : '拆开礼盒'
}

let loadingSequence=0
let visitedKey:string|undefined
async function load() {
  const seq=++loadingSequence
  const selected=key.value
  loading.value = true
  notice.value = ''
  try {
    const next = preview ? await manageFestival(undefined,selected) : await getFestival(auth.isAuthenticated,selected,visitedKey!==selected)
    if(seq!==loadingSequence)return
    if(next?.config.key!==cfg.value?.key){progress.value=undefined; status.value=undefined}
    data.value = next
    if (!next) return
    visitedKey=selected
    skew = Date.parse(next.now)-Date.now()
    now.value = Date.now()+skew
    const personal=!preview && auth.isAuthenticated
    const [current,details]=await Promise.all([
      personal && live.value ? getRewardActivityStatus() : undefined,
      personal && next.config.ops ? getProgress(next.config.key, shared.value?.code) : undefined,
    ])
    if(seq===loadingSequence){
      status.value=current
      progress.value=details
    }
  } catch (e) {
    if(seq===loadingSequence)notice.value = extractApiErrorMessage(e,'活动数据加载失败')
  } finally { if(seq===loadingSequence)loading.value = false }
}

const pending: Partial<Record<RewardActivityKind,string>> = {}
async function participate(kind: RewardActivityKind) {
  if (!auth.isAuthenticated) return router.push(login.value)
  if (blocked.value || !cfg.value) return
  busy.value = kind
  try {
    const id = pending[kind] ??= crypto.randomUUID()
    const claim = await claimReward(kind,id,cfg.value.revision)
    delete pending[kind]
    result.value = claim
    if (kind === 'wheel') rotation.value = (Math.floor(rotation.value/360)+5)*360-claim.prize_index*sector.value
    if (!matchMedia('(prefers-reduced-motion: reduce)').matches) {
      await new Promise(resolve => setTimeout(resolve, kind === 'wheel' ? 2350 : 580))
    }
    void auth.refreshUser().catch(() => {})
    await show('result')
  } catch (e) {
    const code = (e as {status?:number}).status
    if (code && code >= 400 && code < 500) delete pending[kind]
    app.showError(extractApiErrorMessage(e,'领奖失败，请重试'))
  } finally {
    await load()
    busy.value = undefined
  }
}

const copying = ref(false)
const manualCopy = ref('')
const personalLink = ref('')
const canInvite = computed(() => !preview && !cfg.value?.paused && !data.value?.exhausted &&
  !notice.value && !copying.value && !!cfg.value?.invite && !!data.value?.affiliate_enabled &&
  app.cachedPublicSettings?.registration_enabled !== false && (live.value || (before.value && !!data.value.warmup_invite)))
watch([key, () => cfg.value?.key, () => auth.user?.id], () => { manualCopy.value = ''; personalLink.value = '' })
async function copyInvite(withMessage = false) {
  if (!canInvite.value || !cfg.value) return
  if (!auth.isAuthenticated) return router.push(login.value)
  const campaign = cfg.value
  const uid = auth.user?.id
  copying.value = true
  manualCopy.value = ''
  try {
    const detail = await getAffiliateDetail()
    if (!detail.aff_code || uid !== auth.user?.id || campaign.key !== cfg.value?.key) throw new Error('邀请信息已变化，请刷新')
    const link = registrationLink(campaign, detail.aff_code)
    personalLink.value = link
    const text = withMessage ? inviteMessage(campaign, link) : link
    if (!await copyToClipboard(text, withMessage ? '邀请语和专属链接已复制' : '邀请链接已复制')) manualCopy.value = text
  } catch (e) { app.showError(extractApiErrorMessage(e,'复制失败')) }
  finally { copying.value = false }
}
function makeCard() {
  if (!auth.isAuthenticated) return router.push(login.value)
  sessionStorage.setItem('festival-greeting', christmas.value
    ? '请绘制一张精致的圣诞节贺卡，雪夜、暖灯、红围巾雪人、挂满金色彩灯的松树，复古手绘插画，给好友的留白祝福区域。'
    : '请绘制一张节日贺卡，绽放的礼花与金色丝带，温暖的手绘风格，留白供手写祝福。')
  return router.push('/playground?from=festival')
}
let timer: ReturnType<typeof setInterval>
let nextLoad = 0
watch([key,shared],()=>{progress.value=undefined; status.value=undefined;void load()})
watch([socialRef,shared],async ([el,link])=>{
  if(el && (link || route.hash==='#social')){
    await nextTick()
    el.scrollIntoView?.({block:'start'})
  }
},{flush:'post'})
onMounted(() => {
  void load()
  nextLoad = Date.now()+60000
  timer = setInterval(() => {
    const wasLive = live.value
    now.value = Date.now()+skew
    if (!busy.value && !loading.value && (wasLive !== live.value || (Date.now() >= nextLoad && !document.hidden))) {
      nextLoad = Date.now()+60000
      void load()
    }
  },1000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped src="./festival.css"></style>
