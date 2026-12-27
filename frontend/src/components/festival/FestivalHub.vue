<template>
  <section id="stars" class="hub">
    <div class="gold">
      <span class="seal"><Star :size="24" fill="currentColor"/></span>
      <div><small>我的{{ unit }}</small><b>{{ progress?.stars ?? '—' }}</b></div>
      <div class="spacer"><strong>{{ o.badge && progress?.badges.includes(o.badge) ? '已点亮 · '+o.badge : '收集星星，兑换礼物' }}</strong><p>每日任务北京时间零点更新，星星和抽奖次数本期有效。</p></div>
      <button v-if="signed" @click="tab=3">收支明细 <ChevronRight :size="14"/></button>
      <RouterLink v-else :to="login">登录参与</RouterLink>
    </div>
    <div v-if="o.packet_start" class="packet">
      <Gift :size="24"/><div><b>限时红包雨</b><p>{{ stamp(o.packet_start) }} 开始 · {{ o.packet_minutes }} 分钟 · {{ money(o.packet_min) }} – {{ money(o.packet_max) }}</p></div>
      <button :disabled="locked || !packetLive || !packets || done('packet')" @click="take('packet')">
        {{ done('packet') ? '已领取' : now<packetStart ? '即将开抢' : !packetLive ? '已结束' : !packets ? '已抢完' : '抢红包 · 剩 '+packets+' 份' }}
      </button>
      <div v-if="packetLive && packets" aria-hidden="true"><i v-for="n in 12" :key="n" :style="{left:(n*8)+'%',animationDelay:-(n%5)*0.7+'s'}"/></div>
    </div>
    <div class="paper">
      <nav><button v-for="(name,i) in ['每日任务','星星商城','邀请榜单','我的明细']" :key="name" :class="{on:i===tab}" @click="tab=i">{{ name }}</button></nav>
      <p v-if="feedback" class="feedback" role="status">{{ feedback }}</p>
      <template v-if="tab===0">
        <h3><CalendarDays :size="18"/> 节日日历 <small>每日可领一次，错过不补发</small></h3>
        <div class="days">
          <button v-for="d in calendar" :key="d.date" :disabled="locked || d.date!==today || d.claimed || !d.stars"
            :class="{today:d.date===today,claimed:d.claimed}" :aria-current="d.date===today?'date':undefined" @click="take('calendar')">
            <small>{{ d.date.slice(5).replace('-','/') }}</small><Gift :size="19"/><b>{{ d.claimed?'已领取':d.date<today?'已错过':'+'+d.stars+' ★' }}</b>
          </button>
        </div>
        <div class="tasks">
          <div v-for="t in tasks" :key="t.id" class="task">
            <component :is="t.icon" :size="19"/><div><b>{{ t.name }}</b><p>+{{ t.n }} {{ unit }}<span v-if="t.id==='api_call'"> · 文本、图片等均可</span></p></div>
            <button :disabled="locked || done(t.id) || !t.ready" @click="take(t.id)">{{ done(t.id)?'已领取':t.ready?'领取':'待完成' }}</button>
          </div>
        </div>
      </template>
      <template v-if="tab===1">
        <div class="store">
          <article v-for="p in shop" :key="p.id">
            <component :is="icons[p.kind]" :size="24"/>
            <h3>{{ p.name }}</h3><p>{{ description(p) }}</p>
            <small>剩余 {{ p.left }} 份 · 已兑 {{ p.mine }}/{{ p.limit }}</small>
            <button :disabled="locked || !p.left || p.mine>=p.limit || (progress?.stars || 0)<p.stars || (p.kind==='draw'&&!cfg.activities.wheel.enabled)" @click="take('shop',p.id)">
              {{ p.stars }} ★ · {{ !p.left?'已售罄':p.mine>=p.limit?'已达上限':'兑换' }}
            </button>
          </article>
        </div>
        <p v-if="!shop.length">本期暂无可兑换商品</p>
        <p class="note">体验券按兑换后的实际余额消费自动返还，约每分钟结算一次。每笔仅用一张，优先使用即将到期的券，返还不足一美分不核销。生图、视频按单个作品返还。</p>
      </template>
      <template v-if="tab===2">
        <div class="social">
          <div><h3><Users :size="18"/> 有效注册 {{ progress?.tasks.assisted || 0 }} 人</h3><p>新好友通过邀请链接注册并绑定，审核通过即助力成功。每人只计一次。</p>
          <button v-if="invite" :disabled="!canInvite" @click="$emit('invite')">复制邀请链接</button>
          <button v-if="invite && o.assist" :disabled="locked || !progress?.tasks.friends" @click="take('friends')">领取邀请奖励 · {{ (progress?.tasks.friends || 0)*o.assist }} ★</button></div>
          <div><h3><Trophy :size="18"/> 邀请榜</h3>
          <p v-if="o.ranking.length">结束后按排名发放 {{ o.ranking.map(money).join(' / ') }}，同分按先达成排序。</p>
          <p v-if="!progress?.board.length">{{ signed ? '还没有好友上榜' : '登录查看邀请榜' }}</p>
          <div v-for="u in progress?.board" :key="u.pos" class="line"><b>{{ u.pos }} · {{ u.me?'我':u.name }}</b><span>{{ u.score }} 人</span></div></div>
        </div>
      </template>
      <template v-if="tab===3">
        <h3>我的体验券</h3>
        <p v-if="!progress?.coupons.length">尚未兑换体验券</p>
        <div v-for="(c,i) in progress?.coupons" :key="i" class="line">
          <b>{{ itemNames[c.type] }} {{ c.group?'#'+c.group:'' }} · {{ money(c.cents) }}</b>
          <span>{{ c.used?'已返还':now>=Date.parse(c.expires)?'已到期':stamp(c.expires)+' 到期' }}</span>
        </div>
        <h3>近期星星收支</h3><p v-if="!progress?.history.length">暂无记录</p>
        <div v-for="(h,i) in progress?.history" :key="i" class="line"><span>{{ stamp(h.time) }} · {{ h.name || labels[h.kind] }}</span><b>{{ h.stars>0?'+':'' }}{{ h.stars }} ★</b></div>
      </template>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { CalendarDays, ChevronRight, Code2, Dices, Flame, Gift, Image, Star, Ticket, Trophy, Users, Video, Wallet } from '@/components/icons/siteGlyphs'
import { festivalAction, itemNames, money, shanghai, type FestivalConfig, type FestivalItem, type FestivalOptions, type FestivalProgress } from '@/api/festival'
import { extractApiErrorMessage } from '@/utils/apiError'
const props=defineProps<{cfg:FestivalConfig;o:FestivalOptions;progress?:FestivalProgress;now:number;disabled:boolean;signed:boolean;invite:boolean;canInvite:boolean;login:string}>()
const emit=defineEmits<{refresh:[];invite:[]}>()
const tab=ref(location.hash==='#stars'?1:0)
defineExpose({openShop(){tab.value=1}})
const busy=ref(false)
const feedback=ref('')
const locked=computed(()=>props.disabled || !props.progress || busy.value)
const unit=computed(()=>props.cfg.theme==='christmas'?'圣诞星':'节日星')
const today=computed(()=>shanghai(new Date(props.now).toISOString()).slice(0,10))
const stamp=(iso:string)=>shanghai(iso).slice(5).replace('T',' ')
const packetStart=computed(()=>Date.parse(props.o.packet_start))
const packetLive=computed(()=>props.now>=packetStart.value && props.now<packetStart.value+60000*props.o.packet_minutes)
const packets=computed(()=>Math.max(0,props.o.packet_stock-(props.progress?.packets || 0)))
const done=(kind:string)=>props.progress?.done.includes(kind)
const icons={image:Image,video:Video,balance:Wallet,draw:Dices,group:Ticket}
const labels:Record<string,string>={login:'每日登录',api_call:'今日首次 API 调用',image:'生图奖励（历史）',video:'视频奖励（历史）',streak:'连续 7 天拆礼盒',calendar:'节日日历',friends:'注册助力',boost_received:'好友点亮助力'}
const tasks=computed(()=>[
  {id:'login',icon:Star,n:props.o.login,ready:true},
  {id:'api_call',icon:Code2,n:props.o.api_call,ready:props.progress?.tasks.api_call},
  {id:'streak',icon:Flame,n:props.o.streak,ready:props.progress?.tasks.streak}
].filter(t=>t.n>0).map(t=>({...t,name:labels[t.id]})))
const calendar=computed(()=>{
  const days=[]
  const day=86400000
  const from=Math.floor((Date.parse(props.cfg.starts_at)+28800000)/day)
  const to=Math.ceil((Date.parse(props.cfg.ends_at)+28800000)/day)
  const index=Math.floor((props.now+28800000)/day)
  const first=Math.max(from,Math.min(index-3,to-9))
  for(let n=first;n<Math.min(first+9,to);n++){
    const date=new Date(n*day).toISOString().slice(0,10)
    days.push({date,claimed:props.progress?.days.includes(date),stars:props.o.days.find(d=>d.date===date)?.stars ?? props.o.calendar})
  }
  return days
})
const shop=computed(()=>props.o.shop.map(p=>{
  const s=props.progress?.items.find(x=>x.id===p.id)
  return {...p,left:Math.max(0,p.stock-(s?.sold || 0)),mine:s?.mine || 0}
}))
function description(p:FestivalItem){
  if(p.kind==='draw')return '本期增加 1 次转盘机会'
  if(p.kind==='balance')return money(p.cents)+' 直接到账'
  return (p.group_id?'分组 #'+p.group_id+' · ':'')+(p.kind==='group'?'返 '+p.percent+'% · ':'')+'最高 '+money(p.cents)+' · '+p.hours+'h'
}
const requests:Record<string,string>={}
async function take(kind:string,item=''){
  if(locked.value)return
  busy.value=true
  feedback.value=''
  try{
    const key=props.cfg.key+':'+item
    const result=await festivalAction(props.cfg,kind,item,item?(requests[key]??=crypto.randomUUID()):'')
    delete requests[key]
    feedback.value=(result.message?'已兑换 '+result.message:'已领取')+(result.stars>0?' · +'+result.stars+' ★':'')+(result.cents?' · '+money(result.cents)+' 已到账':'')
  }catch(e){feedback.value=extractApiErrorMessage(e,'操作失败，请刷新后重试')}
  finally{emit('refresh');busy.value=false}
}
</script>
<style scoped>
.hub{margin-top:22px;scroll-margin-top:18px}.gold,.paper,.packet{border-radius:20px;border:1px solid #ebe1cc;padding:22px 28px;background:#fffefa}.gold,.task,.line,.packet,.gold button,.gold a,h3{display:flex;align-items:center;gap:14px}.gold{background:linear-gradient(110deg,#fff9df,#f9e9bd);color:#714518}.seal{display:grid;place-items:center;background:#fff6d7;color:#da942f;border:1px solid #eac77b;border-radius:50%;width:48px;height:48px}.gold b{display:block;font-size:25px;line-height:1.2}.spacer{flex:1;margin-left:12px;padding-left:22px;border-left:1px solid #dfc997}.gold button,.gold a{gap:4px;font-weight:600}.paper,.packet{margin-top:14px}.packet{background:#ac282a;color:#fff9dd;position:relative;isolation:isolate;overflow:hidden}.packet button{margin-left:auto;background:#fff0c4;color:#91231d}.packet i{position:absolute;top:-30px;width:16px;height:22px;border-radius:3px;background:linear-gradient(#ffd481 28%,#ef5d4d 29%);animation:rain 3.6s linear infinite;z-index:-1;opacity:.5}@keyframes rain{to{transform:translate(-28px,200px) rotate(120deg)}}@media(prefers-reduced-motion:reduce){.packet i{display:none}}
nav{display:flex;gap:25px;border-bottom:1px solid var(--line);margin-bottom:18px}nav button{font-weight:650;color:#706957;padding:0 0 13px;border-bottom:3px solid transparent}nav .on{border-color:var(--green);color:var(--green)}h3{font-size:16px;font-weight:650;gap:7px;margin:14px 0 8px}small,.note,.task p,.social p,article p{font-size:13px;color:#716f63;font-weight:400}h3 small{margin-left:auto}.days{display:grid;grid-template-columns:repeat(auto-fit,minmax(78px,1fr));gap:9px}.days button{border-radius:12px;background:#f8f4ea;color:#8d632b;display:grid;justify-items:center;gap:4px;padding:10px 4px}.days .today{background:#be3227;color:white}.today small{color:inherit}.days .claimed{color:#0d684e;background:#e1f1e6}.tasks,.social,.store{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 24px;margin-top:18px}.line,.task{border-top:1px solid var(--line);padding:14px 0 4px}.line{justify-content:space-between;flex-wrap:wrap}.task button,.social button,article button,.packet button{border-radius:22px;background:var(--green);color:white;font-weight:600;padding:7px 18px}.task button{margin-left:auto}.social button{margin:12px 6px 0 0}.store{grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px}article{background:#f7f4e9;border-radius:16px;padding:17px;display:flex;flex-direction:column}article p{flex:1}article small{margin:12px 0}button:disabled{cursor:not-allowed;opacity:.58}.feedback{padding:10px 14px;border-radius:10px;background:#e3f2e9;color:#175340}.note{margin-top:14px}.packet button{background:#ffefbc;color:#902922}
@media(max-width:680px){.gold,.paper,.packet{padding:15px}.gold,.packet{flex-wrap:wrap;gap:9px}.gold button,.gold a{margin-left:auto}.spacer{order:3;flex-basis:100%;border:0;padding:0;margin:0}.tasks,.social{grid-template-columns:1fr}nav{justify-content:space-between;gap:0;font-size:13px}.days{grid-template-columns:repeat(3,1fr)}.store{grid-template-columns:repeat(2,minmax(0,1fr))}article{padding:12px}article button{padding:6px 0}.line{gap:4px}}
</style>
