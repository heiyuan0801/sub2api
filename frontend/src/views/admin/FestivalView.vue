<template>
  <AppLayout>
    <div class="editor mx-auto max-w-6xl space-y-5">
      <PageHeader title="节日活动" description="设置节日页面与限时奖励。活动结束后，系统自动恢复日常规则。">
        <template #actions>
          <Button variant="outline" :disabled="!data || saving" @click="load()"><RefreshCw :size="15"/>刷新</Button>
          <Button variant="outline" :disabled="!data" as-child>
            <RouterLink :to="{path:'/admin/festival/preview',query:{key:data?.config.revision ? data.config.key:undefined}}" target="_blank"><Eye :size="16"/>预览已保存页面</RouterLink>
          </Button>
          <Button form="campaign" type="submit" :disabled="saving || !changed"><Save :size="15"/>{{ saving ? '保存中…' : '保存配置' }}</Button>
        </template>
      </PageHeader>
      <p v-if="error" role="alert" class="error">{{ error }} <button @click="load()">重新加载</button></p>
      <p v-if="loading">正在读取活动配置…</p>
      <form v-if="cfg && data" id="campaign" class="space-y-5" @submit.prevent="save" @invalid.capture="reveal">
        <div class="library">
          <select class="catalog" aria-label="活动库" :value="cfg.revision?cfg.key:''" :disabled="loading || saving" @change="selectCampaign">
            <option v-if="!cfg.revision" value="">未保存的活动</option>
            <option v-for="c in report?.campaigns" :key="c.key" :value="c.key">{{ c.title }} · {{ c.archived?'已归档':!c.enabled?'未启用':c.paused?'暂停':shanghai(c.start).slice(0,10) }}</option>
          </select>
          <button type="button" @click="create(false)"><Plus :size="15"/>新建活动</button>
          <button type="button" @click="create(true)"><Copy :size="15"/>复制本期</button>
          <button v-if="data.config.enabled && cfg.revision" class="danger" type="button" :disabled="saving" @click="togglePause">{{ data.config.paused ? '恢复发奖':'紧急暂停' }}</button>
          <button type="button" @click="archive">{{ cfg.archived?'取消归档':'归档活动' }}</button>
        </div>
        <div v-if="warning && cfg.revision" class="warning" role="status">{{ warning }}</div>
        <div class="overview">
          <div class="banner" :style="bannerColor?{background:'linear-gradient(120deg,#0006,transparent),'+bannerColor}:undefined" :class="{red: cfg.theme === 'celebration'}">
            <WinterScene v-if="cfg.theme === 'christmas'" class="art"/>
            <img v-else class="art" :src="parcel" alt=""/>
            <div>
              <span class="badge"><span/>{{ phase }}{{ changed ? ' · 未保存' : '' }}</span>
              <h2>{{ cfg.title || '活动名称' }}</h2>
              <button type="button" @click="copyURL"><Copy :size="13"/>复制活动链接</button>
            </div>
          </div>
          <div class="box summary">
            <div v-for="(stat,i) in metrics" :key="stat.name" class="metric">
              <small>{{ stat.name }}</small>
              <strong>{{ money(stat.value) }}</strong>
              <progress :value="stat.value" :max="stat.max || 1"/>
              <small>{{ i === 2 ? '含待支付订单、未核销券' : '预算 '+money(stat.max) }}</small>
            </div>
          </div>
        </div>
        <div class="sections">
          <button v-for="(item,i) in tabs" :key="item.name" type="button" :class="{selected: tab === i}" @click="tab=i">
            <component :is="item.icon" :size="16"/>{{ item.name }}
          </button>
        </div>
        <section v-show="tab === 0" class="box" data-index="0">
          <header><h3>基本信息</h3><label class="toggle"><input v-model="cfg.enabled" :disabled="cfg.archived" type="checkbox"/>启用活动</label></header>
          <div class="fields">
            <label>活动名称<input v-model.trim="cfg.title" maxlength="24" required/></label>
            <label>页面主题<select v-model="cfg.theme"><option v-for="(theme,id) in themes" :key="id" :value="id">{{ theme[0] }}</option></select></label>
            <label class="full">活动副标题<input v-model="cfg.subtitle" maxlength="90"/></label>
            <label>开始时间（北京时间）<input type="datetime-local" required :value="shanghai(cfg.starts_at)" @change="dateChanged('starts_at',$event)"/></label>
            <label>结束时间（不含，北京时间）<input type="datetime-local" required :value="shanghai(cfg.ends_at)" @change="dateChanged('ends_at',$event)"/></label>
            <label>活动标识<input v-model.trim="cfg.key" pattern="[a-z0-9][a-z0-9\-]{0,47}" maxlength="48" :readonly="!!cfg.revision" required/></label>
            <label class="toggle"><input v-model="cfg.card" type="checkbox"/>显示 Muse 贺卡入口</label>
          </div>
          <p>每期独立统计消费、预算和领取记录。已保存的标识不可修改，可提前启用时间不重叠的多期活动。</p>
          <hr/>
          <h3>奖励预算</h3>
          <div class="fields">
            <AmountField v-model="cfg.daily_cents" label="每日上限（USD）" :min="0.01" :max="100000000"/>
            <AmountField v-model="cfg.total_cents" label="整期上限（USD）" :min="0.01" :max="100000000"/>
          </div>
          <p>签到、抽奖、邀请、充值、商城、红包和榜单共用预算，每日零点重置当日额度。订单创建时预留赠金，未结算订单也占用额度。额度不足时不发放邀请奖励，不消耗抽奖次数。</p>
        </section>
        <section v-show="tab === 1" class="box" data-index="1">
          <header><h3>每日拆礼盒</h3><label class="toggle"><input v-model="cfg.activities.check_in.enabled" type="checkbox"/>开启签到</label></header>
          <div class="fields three">
            <AmountField v-model="cfg.activities.check_in.threshold_cents" label="当日消费门槛（USD）" :min="0.01"/>
            <AmountField v-model="cfg.activities.check_in.min_reward_cents" label="最低奖励（USD）" :min="0.01"/>
            <AmountField v-model="cfg.activities.check_in.max_reward_cents" label="最高奖励（USD）" :min="0.01"/>
          </div>
          <p>活动期间单独累计每日余额消费，签到与抽奖共用进度。节日签到和转盘替代日常消费活动，关闭其中一项即暂停该项。</p>
          <hr/>
          <header><h3>幸运转盘</h3><label class="toggle"><input v-model="cfg.activities.wheel.enabled" type="checkbox"/>开启抽奖</label></header>
          <div class="fields">
            <AmountField v-model="cfg.activities.wheel.threshold_cents" label="每次抽奖所需消费（USD）" :min="0.01"/>
            <AmountField v-model="cfg.activities.wheel.daily_limit" label="每日最多抽奖次数" :scale="1" :step="1" :min="1" :max="100"/>
          </div>
          <div v-for="(prize,i) in cfg.activities.wheel.prizes" :key="i" class="row">
            <label>奖项 {{ i+1 }}<input v-model.trim="prize.name" maxlength="40" required/></label>
            <AmountField v-model="prize.reward_cents" label="奖励（USD）"/>
            <AmountField v-model="prize.weight" label="权重" :scale="1" :step="1" :min="1"/>
            <span>{{ weight ? (prize.weight/weight*100).toFixed(2) : '0' }}%</span>
            <button type="button" aria-label="删除奖项" :disabled="cfg.activities.wheel.prizes.length<=2" @click="cfg.activities.wheel.prizes.splice(i,1)"><Trash2 :size="16"/></button>
          </div>
          <div class="bottom">
            <Button type="button" variant="outline" :disabled="cfg.activities.wheel.prizes.length>=12" @click="cfg.activities.wheel.prizes.push({name:'新奖项',reward_cents:10,weight:1})"><Plus :size="16"/>添加奖项</Button>
            <small>单次期望发放 {{ expected }} USD · 仅管理员可见权重</small>
          </div>
        </section>
        <section v-show="tab === 2" class="box" data-index="2">
          <header><h3>注册与充值奖励</h3><label class="toggle"><input v-model="cfg.invite" type="checkbox"/>使用节日邀请规则</label></header>
          <p v-if="!data.affiliate_enabled" class="warning">系统邀请返利未开启，注册和充值返利暂不可用。下方两种好友玩法可独立开启。</p>
          <p>开启后暂停比例返利，使用下方固定奖励。保留返利账户冻结期、有效期和每位好友上限。填 0 可关闭单方奖励。</p>
          <div class="fields">
            <AmountField v-model="cfg.rewards.signup.inviter" label="注册 · 邀请人（USD）" :scale="1"/>
            <AmountField v-model="cfg.rewards.signup.invitee" label="注册 · 新好友（USD）" :scale="1"/>
            <AmountField v-model="cfg.rewards.recharge.inviter" label="充值 · 邀请人（USD）" :scale="1"/>
            <AmountField v-model="cfg.rewards.recharge.invitee" label="充值 · 好友（USD）" :scale="1"/>
            <AmountField v-model="cfg.rewards.min_recharge" label="单笔最低实充（USD）" :scale="1"/>
            <label>好友充值奖励次数<select v-model="cfg.rewards.every_recharge"><option :value="false">仅首次达标（含既往已奖）</option><option :value="true">每次达标</option></select></label>
          </div>
          <template v-if="cfg.ops?.social">
            <header><h3>邀请助力</h3><label class="toggle"><input v-model="cfg.ops.social.boost_enabled" type="checkbox"/>开启助力</label></header>
            <p>新老用户均可帮忙。每位好友点亮一次，星星自动发给发起人，独立于注册邀请榜。</p>
            <div v-if="cfg.ops.social.boost_enabled" class="fields">
              <label>每次助力奖励（星）<input v-model.number="cfg.ops.social.boost_stars" type="number" min="1" max="10000" required/></label>
              <label>每人最多收到助力（人）<input v-model.number="cfg.ops.social.boost_limit" type="number" min="1" max="1000" required/></label>
            </div>
            <header><h3>砍一刀</h3><label class="toggle"><input v-model="cfg.ops.social.cut_enabled" type="checkbox"/>开启砍价红包</label></header>
            <p>每人每期可发起一轮，每位好友随机砍一次，最后一刀不超过剩余金额。砍到零后由本人领取余额，领取时扣减活动预算。</p>
            <div v-if="cfg.ops.social.cut_enabled" class="fields">
              <AmountField v-model="cfg.ops.social.cut_cents" label="红包面额（USD）" :min=".01" :max="cfg.daily_cents/100"/>
              <AmountField v-model="cfg.ops.social.cut_min" label="单刀最低（USD）" :min=".01"/>
              <AmountField v-model="cfg.ops.social.cut_max" label="单刀最高（USD）" :min=".01"/>
            </div>
            <template v-if="cfg.ops.social.boost_enabled || cfg.ops.social.cut_enabled">
              <div class="fields">
                <label>每人每种玩法最多帮几位好友<input v-model.number="cfg.ops.social.help_limit" type="number" min="1" max="100" required/></label>
              </div>
              <p>奖励、单刀范围和接收人数按发起时锁定。开关、帮忙次数和风控上限即时生效。关闭后暂停该玩法的发起、帮忙和领取。</p>
            </template>
          </template>
        </section>
        <section v-show="tab === 3" class="box" data-index="3">
          <header><h3>余额充值赠金</h3><label class="toggle"><input v-model="cfg.recharge" type="checkbox"/>使用节日充值档位</label></header>
          <p v-if="!data.payment_enabled" class="warning">系统余额充值未开启，请先在支付设置中启用。</p>
          <p>按单笔支付金额匹配最高达标档位，替代平日阶梯，不叠加首充赠金。已创建的订单保留原报价。额度不足可按日常规则充值，不发放节日赠金。</p>
          <div v-for="(tier,i) in cfg.tiers" :key="i" class="row tier">
            <AmountField v-model="tier.min_amount" label="单笔最低支付金额" :scale="1"/>
            <AmountField v-model="tier.bonus_percent" label="赠金比例（%）" :scale="1" :max="1000"/>
            <button type="button" aria-label="移除档位" @click="cfg.tiers.splice(i,1)"><Trash2 :size="16"/></button>
          </div>
          <div class="bottom"><Button type="button" variant="outline" :disabled="cfg.tiers.length >= 20" @click="cfg.tiers.push({min_amount:(cfg.tiers.at(-1)?.min_amount ?? 0)+10,bonus_percent:5})"><Plus :size="16"/>添加档位</Button></div>
        </section>
        <FestivalOptions v-if="cfg.ops" v-model="cfg.ops" :cfg="cfg" :tab="tab"/>
        <FestivalReportView v-if="cfg.revision && report && tab>=7" :report="report" :tab="tab" :query="query" :page="page" @search="fetchReport"/>
        <p v-else-if="tab>=7">保存活动后即可查看运营数据。</p>
        <div v-if="changed" class="savebar">
          <span>有未保存的修改</span>
          <Button type="button" variant="outline" :disabled="saving" @click="reset">撤销修改</Button>
          <Button type="submit" :disabled="saving">保存配置</Button>
        </div>
      </form>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { BarChart3, CalendarDays, ClipboardList, Megaphone, Star } from '@/components/icons/siteGlyphs'
import FestivalOptions from '@/components/festival/FestivalOptions.vue'
import FestivalReportView from '@/components/festival/FestivalReport.vue'
import { getFestivalReport, themes, type FestivalReport } from '@/api/festival'
import { Copy, Dices, Eye, Gift, Plus, RefreshCw, Save, Trash2, Users, Wallet } from '@/components/icons/siteGlyphs'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import { Button } from '@/components/ui/button'
import WinterScene from '@/components/festival/WinterScene.vue'
import AmountField from '@/components/festival/AmountField.vue'
import parcel from '@/assets/festival/parcel.svg'
import { manageFestival, money, shanghai, type Festival, type FestivalConfig } from '@/api/festival'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const data = ref<Festival>()
const cfg = ref<FestivalConfig>()
const app = useAppStore()
const saving = ref(false)
const loading = ref(false)
const error = ref('')
const tab = ref(0)
const tabs = [{name:'活动设置',icon:Gift},{name:'签到与转盘',icon:Dices},{name:'邀请好友',icon:Users},{name:'充值赠金',icon:Wallet},
  {name:'任务商城',icon:Star},{name:'节日玩法',icon:CalendarDays},{name:'宣传与风控',icon:Megaphone},{name:'运营看板',icon:BarChart3},{name:'奖励流水',icon:ClipboardList}]
const { copyToClipboard } = useClipboard()
const changed = computed(() => JSON.stringify(data.value?.config) !== JSON.stringify(cfg.value))
const phase = computed(() => {
  const c = cfg.value
  if(c?.archived)return '已归档'
  if(c?.paused)return '暂停发奖'
  if (!c?.enabled) return '已关闭'
  const now = Date.parse(data.value!.now)
  return now < Date.parse(c.starts_at) ? '待开始' : now >= Date.parse(c.ends_at) ? '已结束' : '进行中'
})
const metrics = computed(() => {
  const {stats:s,config:c} = data.value!
  if (!cfg.value?.revision) return [{name:'今日已占用',value:0,max:cfg.value?.daily_cents || 0},{name:'整期已占用',value:0,max:cfg.value?.total_cents || 0},{name:'预留金额',value:0,max:0}]
  return [
    {name:'今日已占用',value:s.today,max:report.value?.today_limit || c.daily_cents},
    {name:'整期已占用',value:s.used,max:c.total_cents},
    {name:'订单及券预留',value:s.reserved,max:s.used},
  ]
})
const weight = computed(() => cfg.value?.activities.wheel.prizes.reduce((a,b) => a+b.weight,0) ?? 0)
const expected = computed(() => ((cfg.value?.activities.wheel.prizes.reduce((a,b) => a+b.weight*b.reward_cents,0) ?? 0)/(weight.value || 1)/100).toFixed(3))
function dateChanged(key:'starts_at'|'ends_at',event:Event) {
  const value = (event.target as HTMLInputElement).value
  if (value && cfg.value && Number.isFinite(Date.parse(value+'+08:00'))) cfg.value[key] = new Date(value+'+08:00').toISOString()
}
function copyURL() {
  void copyToClipboard(location.origin+'/festival?key='+cfg.value?.key,'活动链接已复制')
}
function reset() {
  cfg.value = JSON.parse(JSON.stringify(data.value!.config))
  error.value = ''
}
const report=ref<FestivalReport>()
const page=ref(1)
const query=ref('')
const bannerColor=computed(()=>cfg.value?.ops?.background || themes[cfg.value?.theme || 'christmas']?.[1])
const warning=computed(()=>{
  const item=data.value
  if(!item || !item.config.ops)return ''
  const pct=Math.max(item.stats.used/item.config.total_cents,item.stats.today/(report.value?.today_limit || item.config.daily_cents))*100
  return pct>=item.config.ops.warning?'预算提醒 · 单日或整期占用已达 '+pct.toFixed(1)+'%，请核对预留和待结算奖励。':''
})
let request=0
async function fetchReport(filter='',p=1){
  const token=++request
  try{
    const next=await getFestivalReport(data.value?.config.revision?data.value.config.key:'',filter,p)
    if(token!==request)return
    report.value=next
    page.value=p
    query.value=filter
  }catch(e){if(token===request)error.value=extractApiErrorMessage(e,'运营数据获取失败')}
}
function create(copy:boolean){
  if(!data.value || !cfg.value)return
  if(changed.value&&!window.confirm('将放弃未保存的修改，继续吗？'))return
  const c:FestivalConfig=JSON.parse(JSON.stringify(data.value.config))
  c.key='festival-'+Date.now()
  c.revision=''
  c.title=copy?c.title.slice(0,19)+' · 副本':'新年礼遇'
  c.archived=false
  c.enabled=false
  c.paused=false
  if(!copy){
    c.theme='newyear'
    c.subtitle='收集新年星星，和好友分享好礼'
    c.starts_at=new Date(Math.max(Date.now(),Date.parse(c.ends_at))).toISOString()
    c.ends_at=new Date(Date.parse(c.starts_at)+7*86400000).toISOString()
    if(c.ops){
      c.ops.days=[]
      c.ops.packet_start=''
      c.ops.background=''
      c.ops.badge='新年收藏家'
      c.ops.banner_text=''
      c.ops.popup_text=''
      if (c.ops.reminders) {
        const r = c.ops.reminders
        r.floating_text = ''
        r.invite_text = ''
        for (const stage of [r.warmup, r.started, r.ending]) stage.text = ''
      }
      c.ops.snow=false
    }
    c.activities.wheel.prizes.forEach((p,i)=>{p.name='新年礼物 '+(i+1)})
  }
  cfg.value=c
  tab.value=0
}
function archive(){
  if(!cfg.value)return
  cfg.value.archived=!cfg.value.archived
  cfg.value.enabled=false
  cfg.value.paused=false
}
async function togglePause(){
  if(!data.value||!window.confirm('按已保存的配置'+(data.value.config.paused?'恢复':'暂停')+'发奖？未保存的编辑将被丢弃。'))return
  reset()
  cfg.value!.paused=!data.value.config.paused
  await save()
}
async function selectCampaign(e:Event){
  const select=e.target as HTMLSelectElement
  await load(select.value)
  select.value=cfg.value?.revision?cfg.value.key:''
}
async function load(key=data.value?.config.revision?data.value.config.key:'') {
  if (changed.value && !window.confirm('刷新会放弃当前修改，继续吗？')) return
  loading.value = true
  try {
    data.value = await manageFestival(undefined,key)
    reset()
    report.value=undefined
    await fetchReport()
  } catch (e) {error.value = extractApiErrorMessage(e,'读取活动失败')}
  finally {loading.value = false}
}
async function save() {
  if (!cfg.value || saving.value || !changed.value) return
  saving.value = true
  try {
    data.value = await manageFestival(cfg.value)
    reset()
    await fetchReport()
    app.showSuccess('节日活动配置已保存')
  } catch (e) {
    error.value = extractApiErrorMessage(e,'保存失败，请检查配置')
    app.showError(error.value)
  } finally {saving.value = false}
}
function reveal(event:Event) {
  const section = (event.target as HTMLInputElement).closest('section')
  if (section) tab.value = Number(section.dataset.index)
}
onMounted(()=>load())
</script>

<style scoped>
.library,.library button{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.library button,.library select{padding:9px 12px;border:1px solid var(--line);border-radius:10px;color:inherit;font-size:13px}
.editor .library select.catalog{flex:1;min-width:180px;margin:0}
.library .danger{color:#bc3928;background:#fff3ed}
.warning{padding:10px 14px;color:#924710;background:#fff3cd;border-radius:12px}
.sections{flex-wrap:wrap}
.editor {--line:var(--ui-border);color:var(--ui-text-highlighted)}
.box,.banner,.sections,.savebar {border:1px solid var(--line);border-radius:18px;background:var(--app-surface-card,#fff);padding:24px}
.overview {display:grid;grid-template-columns:1fr 1.65fr;gap:16px}
.banner {position:relative;overflow:hidden;background:linear-gradient(130deg,#06382e,#09644d);color:#fff7de;min-height:165px;display:flex;align-items:center}
.red {background:linear-gradient(130deg,#482035,#982529)}
.art {position:absolute;width:65%;right:-8%;bottom:-8%;max-height:108%;mask-image:linear-gradient(to right,transparent,black 24%)}
.banner div {position:relative;max-width:70%}
.badge,.banner button,header,.sections,.sections button,.toggle,.bottom,.savebar {display:flex;align-items:center;gap:8px}
.badge,.banner button {font-size:12px}
.badge span{width:7px;height:7px;border-radius:100%;background:#f3d080}
.banner h2 {font-size:26px;font-weight:800;margin:9px 0 14px;line-height:1.3;overflow-wrap:anywhere}
.banner button {border-bottom:1px solid #fff5ce66;padding-bottom:3px}
.summary {display:grid;grid-template-columns:repeat(3,1fr);align-items:center;gap:24px}
.metric {min-width:0;display:grid;gap:6px}
.metric strong {font-size:clamp(17px,2vw,25px);letter-spacing:-.7px;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
small,p {font-size:13px;color:var(--ui-text);line-height:1.65}
progress {width:100%;height:6px;appearance:none;border-radius:8px;overflow:hidden;accent-color:#138467}
progress::-webkit-progress-bar {background:#8b928d2b}
progress::-webkit-progress-value {background:#138467}
.sections {padding:5px;gap:4px;border-radius:14px;overflow-x:auto}
.sections button {justify-content:center;font-size:14px;padding:10px 18px;flex:auto;border-radius:10px;white-space:nowrap;color:var(--ui-text);font-weight:550}
.sections .selected {background:#105541;color:white}
h3 {font-size:17px;font-weight:670}
header,.bottom {justify-content:space-between;flex-wrap:wrap}
.bottom {margin-top:20px}
.fields,.row {display:grid;grid-template-columns:1fr 1fr;gap:16px 22px;align-items:end;margin:18px 0}
.three {grid-template-columns:repeat(3,1fr)}
.row {grid-template-columns:1.4fr 1fr 1fr 76px 32px;padding-top:14px;border-top:1px solid var(--line)}
.row.tier {grid-template-columns:1fr 1fr 36px}
.row span,.row button {display:flex;align-items:center;min-height:40px;font-size:13px}
.row button {justify-content:center;color:#bd4237}
.row button:disabled {opacity:.35;cursor:not-allowed}
.full {grid-column:1/-1}
.editor :deep(label) {font-size:13px;min-width:0;font-weight:500}
.editor :deep(input:not([type="checkbox"])),select {font-size:14px;font-weight:400;display:block;width:100%;max-width:100%;min-width:0;height:40px;border:1px solid var(--app-border-default,#b6b9b969);border-radius:9px;padding:0 11px;margin-top:6px;background:transparent;color:inherit}
input:read-only:not([type="checkbox"]) {opacity:.6}
.toggle {cursor:pointer;min-height:40px}
.toggle input {width:17px;height:17px;accent-color:#105541}
hr {margin:22px 0;border-color:var(--line)}
header + p {margin-top:10px}
.warning,.error {padding:12px 16px;background:#e8a43718;color:#bf7714;border-radius:10px}
.error {color:#c44230}
.savebar {position:sticky;bottom:12px;justify-content:flex-end;padding:12px 16px;box-shadow:0 5px 18px #0001;z-index:3;backdrop-filter:blur(28px)}
.savebar span {margin-right:auto;font-size:13px}
@media(max-width:980px) {
 .overview {grid-template-columns:1fr}.banner {min-height:144px}.art {right:-1%;width:auto;height:108%}
 .row {column-gap:10px}.summary {gap:12px}
}
@media(max-width:660px) {
 .fields,.row {grid-template-columns:1fr 1fr;gap:12px}
 .fields label:not(.toggle) {grid-column:1/-1}
 .tier.row {grid-template-columns:1fr 1fr 22px}
 .box {padding:16px}.sections button {font-size:13px;padding:8px}
 .metric small {font-size:11px}.metric strong {font-size:16px}
 .row:not(.tier) label:first-child {grid-column:1/-1}
 .row button {justify-self:end}
 .art {right:-12%}.savebar span {display:none}
}
</style>
