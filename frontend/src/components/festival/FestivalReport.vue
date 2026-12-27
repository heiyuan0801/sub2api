<template>
  <section class="box">
    <template v-if="tab===7">
      <div class="numbers">
        <div v-for="m in metrics" :key="m[0]"><small>{{ m[0] }}</small><b>{{ m[1] }}</b></div>
      </div>
      <p>访问按浏览器去重，参与按账号去重。新增用户、实付人数和充值为同期全站数据，充值按支付订单记录，不作活动归因。</p>
      <template v-if="report.social">
        <h3>好友互动</h3>
        <div class="numbers">
          <div><small>发起助力 / 成功助力</small><b>{{ report.social.invites }} / {{ report.social.boosts }}</b></div>
          <div><small>助力发放星星</small><b>{{ report.social.stars }} ★</b></div>
          <div><small>发起砍价 / 砍价次数</small><b>{{ report.social.rounds }} / {{ report.social.cuts }}</b></div>
          <div><small>已领红包 / 余额发放</small><b>{{ report.social.claims }} / {{ money(report.social.paid) }}</b></div>
        </div>
      </template>
      <h3>参与转化</h3>
      <div v-for="bar in funnel" :key="bar.name" class="bar"><span>{{ bar.name }}</span><progress :value="bar.value" :max="maxFunnel"/><b>{{ bar.value }}</b></div>
      <h3>充值与奖励趋势
        <select v-if="currencies.length>1" v-model="selected" aria-label="支付币种"><option v-for="s in currencies" :key="s">{{ s }}</option></select>
      </h3>
      <p>按北京时间展示有记录的日期。绿色为订单支付金额（{{ currency }}），金色为已发放奖励（USD），按各自峰值缩放。</p>
      <div class="chart">
        <div v-for="d in trend" :key="d.day" class="point" :title="d.day+' · 实付 '+d.paid+' · 发放 '+money(d.rewards)">
          <small>{{ d.paid }} / {{ money(d.rewards) }}</small>
          <div><i :style="{height:(d.paid/maxTrend*100)+'%'}"/><i :style="{height:(d.rewards/maxRewards*100)+'%'}"/></div>
          <small>{{ d.day.slice(5) }}</small>
        </div>
        <p v-if="!report.trend.length">暂无支付与发奖记录</p>
      </div>
      <h3>转盘奖项分布</h3>
      <div v-for="p in report.prizes" :key="p.name" class="bar"><span>{{ p.name }}</span><progress :value="p.count" :max="draws"/><b>{{ p.count }} 次 · {{ money(p.cents) }}</b></div>
      <p v-if="!draws">本期还没有抽奖记录</p>
      <h3>异常邀请 · 最近 100 条</h3>
      <p v-if="!report.risks.length">暂无异常邀请</p>
      <p v-for="r in report.risks" :key="r.user">{{ stamp(r.time) }} · 用户 #{{ r.user }} · 邀请人 #{{ r.owner }} · {{ r.reason==='ip'?'同 IP 当日超限':'同浏览器本期超限' }}</p>
    </template>
    <template v-else>
      <div class="tools">
        <input v-model.trim="search" aria-label="查询奖励" placeholder="邮箱、用户 ID、订单 ID" @keydown.enter.prevent="filter(search)"/>
        <button type="button" @click="filter(search)">查询</button>
        <select :value="query" @change="filter(($event.target as HTMLSelectElement).value)">
          <option value="">全部记录</option>
          <option v-for="(name,k) in {...grantNames,...states}" :key="k" :value="k">{{ name }}</option>
        </select>
      </div>
      <div class="scroll">
        <table><thead><tr><th>发放时间</th><th>用户</th><th>奖励</th><th>原始金额</th><th>占用预算</th><th>订单 ID</th><th>状态</th></tr></thead>
          <tbody><tr v-for="l in report.ledger" :key="l.id">
            <td>{{ stamp(l.created_at) }}</td><td>#{{ l.user_id }} {{ l.email }}<small v-if="l.friend_id">好友 #{{ l.friend_id }}</small></td><td>{{ grantNames[l.kind] }}</td>
            <td>{{ money(l.amount_cents) }} {{ l.friend_cents?' + '+money(l.friend_cents):'' }}</td><td>{{ money(l.cost) }}</td><td>{{ l.order_id || '—' }}</td>
            <td>{{ states[l.state] }}<small v-if="l.recovered+l.friend_recovered">已冲回 {{ money(l.recovered+l.friend_recovered) }}</small>
              <small v-if="l.pending>0" class="warn">待人工核对 {{ money(l.pending) }}</small></td>
          </tr></tbody>
        </table>
        <p v-if="!report.ledger.length">暂无匹配记录</p>
      </div>
      <div class="tools"><span>共 {{ report.count }} 条 · 第 {{ page }} 页</span>
        <button type="button" :disabled="page<=1" @click="$emit('search',query,page-1)">上一页</button>
        <button type="button" :disabled="page*25>=report.count" @click="$emit('search',query,page+1)">下一页</button></div>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { grantNames, money, shanghai, type FestivalReport } from '@/api/festival'
const props=defineProps<{report:FestivalReport;tab:number;query:string;page:number}>()
const emit=defineEmits<{search:[query:string,page:number]}>()
const search=ref('')
const stamp=(s:string)=>shanghai(s).replace('T',' ')
const states:Record<string,string>={credited:'已到账',released:'已释放',late:'延迟到账',refunded:'已退款',reserved:'预留中'}
function filter(value:string){emit('search',value,1)}
const selected=ref('')
const currencies=computed(()=>Object.keys(props.report.revenue))
const currency=computed(()=>currencies.value.includes(selected.value)?selected.value:currencies.value[0] || 'CNY')
const trend=computed(()=>props.report.trend.map(d=>({...d,paid:d.paid[currency.value] || 0})))
const maxRewards=computed(()=>Math.max(1,...trend.value.map(d=>d.rewards)))
const metrics=computed(()=>{
  const r=props.report
  return [['访问设备',r.visits],['参与用户',r.participants],['新增用户',r.new_users],['实付用户',r.paying],['充值总额',Object.entries(r.revenue).map(([code,sum])=>code+' '+sum).join(' / ') || '—'],['参与且付费占比',r.participants?(r.conversions/r.participants*100).toFixed(1)+'%':'—']]
})
const funnel=computed(()=>[{name:'访问设备',value:props.report.visits},{name:'参与用户',value:props.report.participants},{name:'参与且付费',value:props.report.conversions}])
const maxFunnel=computed(()=>Math.max(1,...funnel.value.map(v=>v.value)))
const maxTrend=computed(()=>Math.max(1,...trend.value.map(v=>v.paid)))
const draws=computed(()=>props.report.prizes.reduce((n,v)=>n+v.count,0))
</script>
<style scoped>
.box{background:var(--ui-bg);border:1px solid var(--ui-border);border-radius:12px;padding:22px;font-size:14px;min-width:0;box-shadow:none}h3{font-size:16px;font-weight:650;margin:22px 0 12px;color:var(--ui-text-highlighted)}.numbers{display:grid;grid-template-columns:repeat(auto-fit,minmax(125px,1fr));gap:12px}.numbers div{padding:15px;background:var(--ui-bg-elevated);border:1px solid var(--ui-border);border-radius:10px}.numbers b{display:block;font-size:20px;font-variant-numeric:tabular-nums;color:var(--ui-text-highlighted);overflow-wrap:anywhere}small,p{display:block;color:var(--ui-text-muted);font-size:12px}p{margin:12px 0}.bar,.chart,.point>div,.tools{display:flex;align-items:center;gap:14px;margin:10px 0}.bar span{min-width:88px}progress{flex:1;min-width:20px;accent-color:var(--ui-primary)}.bar b{font-weight:500;font-variant-numeric:tabular-nums}.chart,.scroll{overflow-x:auto}.point{min-width:100px;text-align:center;font-variant-numeric:tabular-nums}.point>div{align-items:end;justify-content:center;height:120px;gap:4px;border-bottom:1px solid var(--ui-border)}i{width:18px;background:var(--ui-primary);border-radius:4px 4px 0 0}i+i{background:var(--ui-warning)}table{width:100%;text-align:left;white-space:nowrap}td,th{border-bottom:1px solid var(--ui-border);padding:12px 8px;font-variant-numeric:tabular-nums}.tools{flex-wrap:wrap}.tools input{max-width:290px!important;margin:0!important}.tools button,select{background:var(--ui-bg);color:var(--ui-text-highlighted);border:1px solid var(--ui-border-accented);padding:8px 12px;border-radius:8px}.tools button:hover:not(:disabled){background:var(--ui-bg-elevated)}.tools button:disabled{opacity:.4}.warn{color:var(--ui-error)}
</style>
