<template>
  <article class="game" :class="{ cut: isCut, invited: incoming }">
    <header>
      <span class="icon"><Scissors v-if="isCut" :size="22"/><Users v-else :size="22"/></span>
      <h3>{{ isCut ? '砍一刀' : '邀请助力' }}</h3>
      <span class="tag">{{ tag }}</span>
    </header>
    <template v-if="invalid">
      <p>这条邀请链接无效或已失效，请向好友索取新链接。</p>
    </template>
    <template v-else-if="guestLink">
      <strong>{{ isCut ? '帮好友砍一刀' : '帮好友点亮星星' }}</strong>
      <p>登录后可以查看好友的实时进度。每种玩法每期只能帮同一位好友一次。</p>
    </template>
    <template v-else>
      <div class="score">
        <strong v-if="isCut">{{ money(target) }} <small>余额红包</small></strong>
        <strong v-else>+{{ stars }} <small>{{ unit }} / 人</small></strong>
        <b v-if="isCut">{{ complete ? '已砍至 $0.00' : '还差 '+money(target-saved) }}</b>
        <b v-else>{{ count }} / {{ limit }} 人</b>
      </div>
      <progress :value="isCut ? saved : count" :max="isCut ? target : limit" :aria-label="isCut ? '砍价进度' : '助力进度'"/>
      <p v-if="isCut">
        {{ count }} 人已砍 {{ money(saved) }}。每刀 {{ money(low) }}–{{ money(high) }}，最后一刀以剩余金额为限。砍至零后请在活动结束前领取，受预算限制。
      </p>
      <p v-else>已点亮 {{ stars * count }} 颗星。每位好友可助力一次，星星直接发给发起人。助力不计入注册邀请榜。</p>
    </template>

    <div class="actions">
      <button v-if="!signed && !preview" :disabled="disabled" @click="router.push(login)">
        {{ guestLink ? isCut ? '登录帮砍' : '登录助力' : '登录参与' }}
      </button>
      <RouterLink v-if="guestLink && registration && !preview && !disabled" :to="register">注册后参与</RouterLink>
      <button v-else-if="helper" :disabled="locked || share?.helped || complete || capped" @click="run(kind)">
        {{ share?.helped ? isCut ? '已帮砍' : '已助力' : complete ? '好友已达成' : capped ? '次数已用完' : isCut ? '帮好友砍一刀' : '为好友助力' }}
      </button>
      <template v-else-if="!invalid && (signed || preview)">
        <button v-if="preview" disabled>只读预览</button>
        <button v-else-if="!share" :disabled="locked" @click="run(kind+'_start')">
          <Gift :size="16"/>{{ isCut ? '发起砍价' : '发起助力' }}
        </button>
        <button v-else-if="!complete" :disabled="locked" @click="copyLink">
          <Copy :size="16"/>{{ isCut ? '复制砍价链接' : '复制助力链接' }}
        </button>
        <button v-else-if="isCut" :disabled="locked || share.claimed || exhausted" @click="run('bargain')">
          {{ share.claimed ? '红包已到账' : exhausted ? '预算不足' : '领取 '+money(target)+' 红包' }}
        </button>
        <button v-else disabled><Check :size="16"/>助力已满</button>
      </template>
      <button v-if="incoming" class="plain" @click="router.replace({path:'/festival',query:{key:cfg.key},hash:'#social'})">查看我的活动</button>
      <button v-if="share && !preview" class="plain" :disabled="busy || loading" @click="emit('refresh')"><RefreshCw :size="14"/> 刷新</button>
    </div>
    <input v-if="manualLink" readonly :aria-label="isCut ? '砍价链接' : '助力链接'" :value="manualLink" @focus="selectLink"/>
    <p v-if="note" class="note" :class="{error}" role="status">{{ note }}</p>
    <details v-if="share?.recent.length">
      <summary>最近{{ isCut ? '砍价' : '助力' }} · {{ count }} 人</summary>
      <div v-for="(event,i) in share.recent" :key="i" class="record">
        <span>{{ event.me ? '我' : '好友' }} · {{ shanghai(event.time).slice(5).replace('T',' ') }}</span>
        <b>{{ isCut ? '砍掉 '+money(event.cut) : '+'+event.stars+' ★' }}</b>
      </div>
    </details>
  </article>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Check, Copy, Gift, RefreshCw, Scissors, Users } from '@/components/icons/siteGlyphs'
import { festivalAction, money, shanghai, type FestivalConfig, type FestivalProgress, type FestivalSocial, type SocialGame } from '@/api/festival'
import { useClipboard } from '@/composables/useClipboard'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  cfg: FestivalConfig
  options: FestivalSocial
  kind: SocialGame
  incoming: string
  progress?: FestivalProgress
  loading: boolean
  preview: boolean
  disabled: boolean
  exhausted: boolean
  signed: boolean
  login: string
  registration: boolean
}>()
const emit = defineEmits<{refresh:[]}>()
const router = useRouter()
const { copyToClipboard } = useClipboard()
const note = ref('')
const error = ref(false)
const manualLink = ref('')
const busy = ref(false)
const locked = computed(() => props.disabled || !props.progress || busy.value)
const isCut = computed(() => props.kind === 'cut')
const unit = computed(() => props.cfg.theme === 'christmas' ? '圣诞星' : '节日星')
const share = computed(() => props.progress?.shares?.find(s =>
  s.kind === props.kind && (props.incoming ? s.code === props.incoming : s.own)))
const guestLink = computed(() => props.incoming && !props.signed)
const invalid = computed(() => props.incoming && props.signed && !props.loading && !share.value)
const helper = computed(() => share.value && !share.value.own)
const capped = computed(() => (props.progress?.helped?.[props.kind] || 0) >= props.options.help_limit)
const count = computed(() => share.value?.count ?? 0)
const saved = computed(() => share.value?.saved ?? 0)
const target = computed(() => share.value?.kind === 'cut' ? share.value.target : props.options.cut_cents)
const low = computed(() => share.value?.kind === 'cut' ? share.value.low : props.options.cut_min)
const high = computed(() => share.value?.kind === 'cut' ? share.value.high : props.options.cut_max)
const stars = computed(() => share.value?.kind === 'boost' ? share.value.stars : props.options.boost_stars)
const limit = computed(() => share.value?.kind === 'boost' ? share.value.limit : props.options.boost_limit)
const complete = computed(() => isCut.value ? saved.value >= target.value : count.value >= limit.value)
const tag = computed(() => {
  if (invalid.value) return '链接失效'
  if (helper.value || guestLink.value) return '好友邀请'
  if (share.value?.claimed) return '已领取'
  if (complete.value) return isCut.value ? '已达标' : '已集满'
  return share.value ? '进行中' : '每期一次'
})
const register = computed(() => ({path:'/register',query:{festival:props.cfg.key, [props.kind]:props.incoming}}))

function selectLink(event: Event) {
  (event.target as HTMLInputElement).select()
}
async function copyLink() {
  if (!share.value?.own) return
  const link = new URL('/festival',location.origin)
  link.searchParams.set('key',props.cfg.key)
  link.searchParams.set(props.kind,share.value.code)
  const copied = await copyToClipboard(link.href, isCut.value ? '砍价链接已复制' : '助力链接已复制')
  manualLink.value = copied ? '' : link.href
  note.value = copied ? '链接已复制，发给好友来帮忙吧。' : '请手动复制上面的邀请链接。'
  error.value = !copied
}
async function run(action: string) {
  if (locked.value) return
  busy.value = true
  error.value = false
  note.value = ''
  try {
    const r = await festivalAction(props.cfg,action,'','',props.incoming)
    if (action === 'bargain') note.value = money(r.cents)+' 红包已存入余额。'
    else if (action === 'cut') note.value = '你为好友砍掉了 '+money(r.cut || 0)+'！'
    else if (action === 'boost') note.value = '你为好友点亮了 '+r.boost+' 颗星！'
    else note.value = '已发起，复制专属链接邀请好友吧。'
    emit('refresh')
  } catch(e) {
    note.value = extractApiErrorMessage(e,'操作失败，请刷新进度后重试')
    error.value = true
    emit('refresh')
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.game{--accent:#096149;--tint:#ddf1df;--edge:#c4e1cf;color:var(--accent);background:linear-gradient(115deg,#f0f8ed,#fffefa 73%);border:1px solid var(--edge);border-radius:22px;padding:24px 28px;display:flex;flex-direction:column;min-width:0;scroll-margin-top:16px}
.cut{--accent:#ae3028;--tint:#ffe0cf;--edge:#f2d1b9;background:linear-gradient(115deg,#fff0df,#fffefa 73%)}
.invited{box-shadow:inset 0 0 0 1px var(--accent);order:-1}
header,.score,.actions,.actions button,.icon,.record{display:flex;align-items:center;gap:10px}
.icon{border-radius:13px;width:40px;height:40px;justify-content:center;background:var(--tint)}
h3{font-size:19px;font-weight:750;letter-spacing:-.5px}
.tag{margin-left:auto;font-size:12px;background:var(--tint);padding:3px 11px;border-radius:20px}
.score,.record{justify-content:space-between;flex-wrap:wrap;gap:0 10px}
strong{font-size:28px;letter-spacing:-.8px;line-height:1.4;margin:16px 0 9px}
small{font-size:14px;font-weight:550;letter-spacing:0}
progress{width:100%;height:8px;appearance:none;border:none;border-radius:8px;background:var(--tint);overflow:hidden;accent-color:var(--accent)}
progress::-webkit-progress-bar{background:var(--tint)}
progress::-webkit-progress-value{background:var(--accent);border-radius:8px;transition:width .3s}
progress::-moz-progress-bar{background:var(--accent)}
p{color:#536258;font-size:13px;line-height:1.75;margin:13px 0 0}
.actions{flex-wrap:wrap;padding-top:18px;margin-top:auto}
button{font-weight:600;background:var(--accent);color:white;border-radius:26px;min-height:39px;padding:8px 18px;justify-content:center;transition:filter .2s}
button:enabled:hover{filter:brightness(1.15)}button:disabled{cursor:not-allowed;opacity:.59}
button.plain{background:transparent;color:inherit;padding:5px;gap:5px;font-size:13px}
button:focus-visible,summary:focus-visible,a:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
input{margin-top:10px;background:white;padding:7px 10px;width:100%;border:1px solid var(--edge);border-radius:9px}
.note{font-weight:600;color:var(--green)}.error{color:#a72f1b}
details{border-top:1px dashed var(--edge);margin-top:15px;padding-top:12px;font-size:13px}
summary{cursor:pointer;font-weight:600}.record{padding-top:8px;color:#536258}
@media(max-width:680px){.game{padding:18px}strong{font-size:23px}.score{margin:10px 0 6px}strong{margin:0}h3{font-size:17px}.actions{gap:7px}}
</style>
