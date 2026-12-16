<template>
  <section v-show="tab===4" class="box" data-index="4">
    <h3>任务奖励 · 星星</h3>
    <div class="grid-set">
      <label v-for="field in fields" :key="field.key">{{ field.label }}
        <input v-model.number="o[field.key]" type="number" min="0" max="10000" required/>
      </label>
      <label>参与纪念徽章<input v-model="o.badge" maxlength="28" placeholder="留空不发放"/></label>
    </div>
    <p>奖励填 0 关闭对应任务。首次 API 调用不限模型，文本、图片等调用产生使用记录后，每天可领一次。连续七天拆礼盒每期可领一次。邀请以新好友注册绑定为准。</p>
    <header><h3>星星商城</h3><button type="button" @click="addItem"><Plus :size="15"/>新增商品</button></header>
    <article v-for="(p,i) in o.shop" :key="p.id">
      <div class="grid-set">
        <label>商品名称<input v-model="p.name" maxlength="36" required/></label>
        <label>类型<select v-model="p.kind"><option v-for="(name,id) in itemNames" :key="id" :value="id">{{ name }}</option></select></label>
        <label>所需星星<input v-model.number="p.stars" type="number" min="1" required/></label>
        <label>总库存<input v-model.number="p.stock" type="number" min="0" required/></label>
        <label>每人限兑<input v-model.number="p.limit" type="number" min="1" required/></label>
        <AmountField v-if="p.kind!=='draw'" v-model="p.cents" :label="p.kind==='balance'?'发放金额 ($)':'返还上限 ($)'" :min=".01"/>
        <template v-if="!['balance','draw'].includes(p.kind)">
          <label>有效小时<input v-model.number="p.hours" type="number" min="1" max="8760" required/></label>
          <label>适用分组 ID，0 为全部<input v-model.number="p.group_id" type="number" min="0" required/></label>
          <label v-if="p.kind==='group'">返还比例 (%)<input v-model.number="p.percent" type="number" min="1" max="100" required/></label>
        </template>
        <button type="button" @click="o.shop.splice(i,1)">移除商品</button>
      </div>
    </article>
    <p>兑换券会先占用返还上限，系统自动匹配余额付费的调用，一笔用一张。余额红包即时发放，额外抽奖本期有效。</p>
  </section>
  <section v-show="tab===5" class="box" data-index="5">
    <header><h3>特殊日期与奖池</h3><button type="button" @click="addDay">添加日期</button></header>
    <p>北京时间。单日预算填 0 沿用默认预算。指定奖项的权重只在当天放大，不改变奖励金额。</p>
    <article v-for="(d,i) in o.days" :key="i" class="grid-set">
      <label>日期<input v-model="d.date" type="date" required/></label>
      <AmountField v-model="d.budget" label="当日预算 ($)"/>
      <label>日历星星<input v-model.number="d.stars" type="number" min="0" required/></label>
      <label>加成奖项<select v-model.number="d.prize" required><option v-for="(p,j) in cfg.activities.wheel.prizes" :key="j" :value="j">{{ p.name }}</option></select></label>
      <label>权重倍数<input v-model.number="d.boost" type="number" min="1" max="100" required/></label>
      <button type="button" @click="o.days.splice(i,1)">移除日期</button>
    </article>
    <header><h3>限时红包雨</h3><button type="button" @click="o.packet_start=o.packet_start?'':cfg.starts_at">{{ o.packet_start?'关闭红包':'开启红包' }}</button></header>
    <div v-if="o.packet_start" class="grid-set">
      <label>开始时间（北京时间）<input :value="shanghai(o.packet_start)" type="datetime-local" required @change="timeChange"/></label>
      <label>持续分钟<input v-model.number="o.packet_minutes" type="number" min="1" max="1440" required/></label>
      <label>红包总份数<input v-model.number="o.packet_stock" type="number" min="1" required/></label>
      <AmountField v-model="o.packet_min" label="最低金额 ($)" :min=".01"/>
      <AmountField v-model="o.packet_max" label="最高金额 ($)" :min=".01"/>
    </div>
    <header><h3>邀请榜结算</h3><button type="button" @click="o.ranking.push(100)">增加名次</button></header>
    <p>活动结束后自动按有效邀请排名，奖励发到余额。请留足整期和结算日预算，未结算前请勿关闭、归档活动。</p>
    <div class="grid-set">
      <div v-for="(_,i) in o.ranking" :key="i"><AmountField v-model="o.ranking[i]" :label="'第 '+(i+1)+' 名 ($)'" :min=".01"/>
        <button type="button" @click="o.ranking.splice(i,1)">移除</button></div>
    </div>
  </section>
  <section v-show="tab===6" class="box" data-index="6">
    <h3>全站宣传</h3>
    <div class="grid-set">
      <label><input v-model="o.banner" type="checkbox"/> 首页横幅与倒计时</label>
      <label><input v-model="o.popup" type="checkbox"/> 登录后控制台弹窗</label>
      <label><input v-model="o.snow" type="checkbox"/> 活动页飘雪</label>
      <label>横幅文案<input v-model="o.banner_text" maxlength="70" placeholder="默认使用活动标题"/></label>
      <label>默认弹窗文案<input v-model="o.popup_text" maxlength="240" placeholder="默认使用活动副标题"/></label>
      <label>主视觉背景色<input v-model="o.background" pattern="#[0-9a-fA-F]{6}" placeholder="留空跟随主题，例如 #145648"/></label>
    </div>
    <FestivalReminders v-if="o.reminders" v-model="o.reminders" :cfg="cfg"/>
    <h3>预算与异常邀请</h3>
    <div class="grid-set">
      <label>预算预警比例 (%)<input v-model.number="o.warning" type="number" min="1" max="100" required/></label>
      <label>同 IP 每日邀请上限<input v-model.number="o.ip_limit" type="number" min="0" required/></label>
      <label>同浏览器本期邀请上限<input v-model.number="o.device_limit" type="number" min="0" required/></label>
    </div>
    <p>上限填 0 关闭对应规则。注册邀请与好友互动分别按账号去重计数，助力和砍价共用互动上限。超限仍可注册，不能参与相应奖励。浏览器标识可被清除，不能用于认定用户身份。</p>
  </section>
</template>
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { itemNames, shanghai, type FestivalConfig, type FestivalOptions } from '@/api/festival'
import AmountField from './AmountField.vue'
import FestivalReminders from './FestivalReminders.vue'
const props=defineProps<{tab:number;cfg:FestivalConfig}>()
const o=defineModel<FestivalOptions>({required:true})
const fields=[{key:'login',label:'每日登录'},{key:'api_call',label:'今日首次 API 调用'},{key:'assist',label:'有效邀请'},{key:'streak',label:'七天连续签到'},{key:'calendar',label:'日历每日奖励'}] as const
function addItem(){
  o.value.shop.push({id:crypto.randomUUID(),name:'新礼物',kind:'balance',stars:10,cents:100,hours:24,percent:20,stock:100,limit:1,group_id:0})
}
function addDay(){
  o.value.days.push({date:shanghai(props.cfg.starts_at).slice(0,10),budget:0,stars:o.value.calendar,prize:0,boost:1})
}
function timeChange(e:Event){
  const value=(e.target as HTMLInputElement).value
  if(value)o.value.packet_start=new Date(value+'+08:00').toISOString()
}
</script>
<style scoped>
.box{border:1px solid var(--line);border-radius:18px;background:var(--app-surface-card,#fff);padding:24px}.grid-set{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(200px,100%),1fr));gap:12px 18px;align-items:end;margin:16px 0}h3{font-size:17px;font-weight:650}p{font-size:13px;color:var(--app-text-secondary);margin-bottom:18px}header,button{display:flex;gap:6px;align-items:center}header{justify-content:space-between;margin:20px 0 12px}button{font-size:13px;color:var(--app-text-secondary);font-weight:550;padding:9px 4px;justify-content:center}article{border-top:1px solid var(--line);padding-top:12px}select{display:block;background:transparent;border:1px solid var(--line);border-radius:9px;height:40px;margin-top:6px;width:100%;padding-inline:10px}
</style>
