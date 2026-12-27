<template>
  <div class="reminders">
    <h3><BellRing :size="17"/> 活动提醒</h3>
    <div class="settings">
      <label><input v-model="r.home" type="checkbox"/> 首页弹窗（含访客）</label>
      <label><input v-model="r.floating" type="checkbox"/> 活动期间显示悬浮礼盒</label>
      <label>提前预热（小时）<input v-model.number="r.warmup_hours" type="number" min="1" max="8760" required/></label>
      <label>结束前提醒（小时）<input v-model.number="r.end_hours" type="number" min="1" max="8760" required/></label>
      <label v-if="r.floating">礼盒文案<input v-model="r.floating_text" maxlength="16" placeholder="节日好礼"/></label>
    </div>
    <p>预热、开场和结束前分别提醒。结束提醒最多提前活动时长的一半。弹窗按浏览器和账号记录，用户可选择本阶段今日不再提醒。</p>
    <div v-for="phase in phases" :key="phase.key" class="phase">
      <div class="controls">
        <strong>{{ phase.title }}</strong>
        <label><input v-model="r[phase.key].popup" type="checkbox"/> 弹窗</label>
        <label><input v-model="r[phase.key].notify" type="checkbox"/> 站内通知</label>
        <select v-model="r[phase.key].frequency" :aria-label="phase.title+'弹窗频率'" :disabled="!r[phase.key].popup">
          <option value="once">本阶段一次</option>
          <option value="daily">每天一次</option>
          <option value="session">每个标签页一次</option>
          <option value="visit">每次进入</option>
        </select>
      </div>
      <textarea v-model.trim="r[phase.key].text" :aria-label="phase.title+'文案'" maxlength="240" rows="2" :placeholder="cfg.ops?.popup_text || cfg.subtitle || '填写提醒文案'"/>
    </div>
    <p>站内通知按阶段向现有账号发送一次，使用上面的文案和活动链接。修改文案不会重发。请在「邀请好友」中设置注册奖励。</p>
    <h3><Send :size="17"/> 预热邀请</h3>
    <label><input v-model="r.warmup_invite" type="checkbox"/> 预热期间开放邀请注册奖励</label>
    <p v-if="!cfg.invite" class="warn">请同时开启「邀请好友 → 使用节日邀请规则」。</p>
    <p v-else>通过有效邀请码首次注册并绑定，好友得 ${{ cfg.rewards.signup.invitee }}，邀请人得 ${{ cfg.rewards.signup.inviter }}。预热期间所有有效注册邀请使用本期规则，不叠加日常注册奖励。充值奖励在活动开始后生效。</p>
    <label>邀请语模板
      <textarea ref="editor" v-model="r.invite_text" rows="3" maxlength="500" placeholder="留空使用默认邀请语，末尾自动补充专属注册链接"/>
    </label>
    <div class="tokens">
      <button v-for="token in tokens" type="button" :key="token" @click="add(token)">+ {{ token }}</button>
    </div>
    <div class="sample"><b>邀请语预览</b><div>{{ inviteMessage(cfg, '〔个人注册链接〕') }}</div></div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { BellRing, Send } from '@/components/icons/siteGlyphs'
import type { FestivalConfig, FestivalReminders } from '@/api/festival'
import { inviteMessage, phases } from './promotion'

defineProps<{ cfg: FestivalConfig }>()
const r = defineModel<FestivalReminders>({required:true})
const tokens = ['活动名称', '好友奖励', '邀请人奖励', '开始时间', '结束时间', '邀请链接']
const editor = ref<HTMLTextAreaElement>()
function add(token: string) {
  const el = editor.value
  if (!el || el.value.length - (el.selectionEnd - el.selectionStart) + token.length + 2 > 500) return
  el.setRangeText('{' + token + '}', el.selectionStart, el.selectionEnd, 'end')
  r.value.invite_text = el.value
  el.focus()
}
</script>

<style scoped>
.reminders {margin:22px 0; border-block:1px solid var(--line);padding-bottom:20px}
h3,.controls,.tokens {display:flex;flex-wrap:wrap;align-items:center;gap:10px}
h3 {font-size:17px;font-weight:650;margin:24px 0 16px}
.settings {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(235px,100%),1fr));gap:15px}
p,.sample {font-size:13px;line-height:1.7;color:var(--ui-text);margin:12px 0}
.phase,.sample {border:1px solid var(--line);padding:14px;border-radius:13px;margin-top:12px}
.controls {gap:12px 18px;font-size:14px}
input[type=checkbox] {accent-color:#157452;vertical-align:-2px;width:15px;height:15px}
textarea,select {background:transparent;border:1px solid var(--line);border-radius:8px;padding:8px 10px;color:inherit;font-size:14px}
textarea {width:100%;resize:vertical;display:block;margin-top:10px;line-height:1.6}
select {margin-left:auto}
.tokens {margin-top:10px;gap:7px}
.tokens button {border:1px solid var(--line);padding:5px 9px;font-size:12px;border-radius:8px}
.tokens button:hover,.sample {background:#1897650d}
.sample {white-space:pre-wrap;overflow-wrap:anywhere;margin-bottom:0}
.sample b {display:block;color:var(--ui-text-highlighted);margin-bottom:5px}
.warn {color:#c5721d}
@media(max-width:580px){select{width:100%}.controls strong{width:100%}}
</style>
