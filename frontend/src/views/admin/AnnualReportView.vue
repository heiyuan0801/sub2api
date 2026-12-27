<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ArrowDown, ArrowUp, Eye, Plus, RefreshCw, Save, Trash2 } from '@/components/icons/siteGlyphs'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import { Button } from '@/components/ui/button'
import AmountField from '@/components/festival/AmountField.vue'
import { useAppStore } from '@/stores/app'
import {
  getAnnualAdmin,
  saveAnnual,
  pages,
  metrics,
  type AnnualConfig,
  type AnnualAdmin,
  type Page
} from '@/api/annual'
const app = useAppStore()
const data = ref<AnnualAdmin>()
const cfg = ref<AnnualConfig>()
const pending = ref(false)
const error = ref('')
const tabs = ['发布设置', '页面与称号', '奖励与邀请', '归档与数据']
const tab = ref(0)
let timer: number | undefined
const toggles = {
  archive: '启用按日归档',
  enabled: '开放年度报告',
  entry: '首页和侧栏入口',
  notify: '开放后发站内通知',
  rank: '显示调用百分位',
  costs: '允许本人查看账单',
  sharing: '允许匿名分享'
}
const colors = { midnight: '午夜蓝', aurora: '极光绿', sunset: '落日紫' }
const missing = computed(() => (Object.keys(pages) as Page[]).filter((p) => !cfg.value?.pages.includes(p)))
const kpis = computed(() => {
  const a = data.value
  return a
    ? {
        访问人数: a.visitors,
        打开次数: a.views,
        读完人数: a.finished,
        生成分享卡: a.shares,
        年报来源注册: a.signups,
        发放金额: '$' + (a.paid / 100).toFixed(2)
      }
    : {}
})
function local(iso: string) {
  if (!Number.isFinite(Date.parse(iso))) return ''
  return new Date(Date.parse(iso) + 8 * 3600000).toISOString().slice(0, 16)
}
function move<T>(items: T[], i: number, dx: number) {
  items.splice(i + dx, 0, ...items.splice(i, 1))
}
function populate(d: AnnualAdmin) {
  data.value = d
  cfg.value = structuredClone(d.config)
}
async function load() {
  try {
    error.value = ''
    populate(await getAnnualAdmin())
  } catch {
    error.value = '载入失败，请重试'
  }
}
async function save(rebuild = false) {
  if (!cfg.value || pending.value) return
  if (cfg.value.enabled && !cfg.value.archive) {
    app.showError('开放年度报告需要先启用按日归档')
    return
  }
  if (
    cfg.value.notify &&
    cfg.value.enabled &&
    !data.value?.notified &&
    !confirm('进入开放时间且归档完成后，将向全站用户发送一次站内通知。确认保存？')
  )
    return
  if (rebuild && !confirm('将保存配置，按剩余明细在后台逐日重算全部用户。确定继续？')) return
  pending.value = true
  try {
    populate(await saveAnnual(cfg.value, rebuild))
    app.showSuccess(rebuild ? '已提交后台重算' : '年度报告已保存')
  } catch (e) {
    app.showError((e as Error).message || '保存失败，请检查设置')
  } finally {
    pending.value = false
  }
}
onMounted(() => {
  void load()
  timer = window.setInterval(async () => {
    if (!data.value?.pending || pending.value || document.hidden) return
    try {
      const d = await getAnnualAdmin()
      if (cfg.value?.revision === d.config.revision) data.value = d
    } catch {
      /* retry next tick */
    }
  }, 8000)
})
onUnmounted(() => window.clearInterval(timer))
</script>
<template>
  <AppLayout>
    <div class="editor mx-auto max-w-6xl space-y-5">
      <PageHeader title="年度报告" description="把用户的模型调用、创作与活跃记录整理成一份私人年报。">
        <template #actions>
          <Button variant="outline" :disabled="pending" @click="load"><RefreshCw :size="15" />刷新</Button>
          <Button variant="outline" as-child
            ><RouterLink to="/admin/annual-report/preview" target="_blank"
              ><Eye :size="15" />预览已保存页面</RouterLink
            ></Button
          >
          <Button type="submit" form="annual-config" :disabled="!cfg || pending"
            ><Save :size="15" />{{ pending ? '保存中…' : '保存配置' }}</Button
          >
        </template>
      </PageHeader>
      <p v-if="error" role="alert">{{ error }}</p>
      <form v-if="cfg && data" id="annual-config" @submit.prevent="save()">
        <div class="banner" :class="cfg.theme">
          <span>✦ &nbsp; AI YEAR IN REVIEW</span>
          <h2>{{ cfg.year }} &nbsp; {{ cfg.headline }}</h2>
          <p>
            {{ data.config.enabled ? '已启用' : '未开放' }} · {{ data.days }} 天有调用明细 ·
            {{ data.pending ? '待归档 ' + data.pending + ' 天' : '无待处理任务' }}
          </p>
        </div>
        <div class="tabs">
          <button
            v-for="(name, i) in tabs"
            :key="name"
            type="button"
            :class="{ chosen: tab === i }"
            @click="tab = i"
          >
            {{ name }}
          </button>
        </div>
        <div v-show="tab === 0" class="panel">
          <h3>时间与可见性</h3>
          <div class="fields">
            <label
              >报告年份<input v-model.number="cfg.year" type="number" min="2026" max="2100" required
            /></label>
            <label
              >开放时间 · 北京时间<input
                :value="local(cfg.opens)"
                type="datetime-local"
                required
                @change="cfg.opens = ($event.target as HTMLInputElement).value + ':00+08:00'"
            /></label>
            <label
              >结束时间 · 北京时间<input
                :value="local(cfg.closes)"
                type="datetime-local"
                required
                @change="cfg.closes = ($event.target as HTMLInputElement).value + ':00+08:00'"
            /></label>
          </div>
          <div class="fields">
            <label v-for="(name, k) in toggles" :key="k" class="toggle"
              ><input v-model="cfg[k]" type="checkbox" />{{ name }}</label
            >
          </div>
          <p>
            开放前只显示倒计时，到期后关闭报告和分享页。站内通知待归档完成后发送，每个年份只发一次。{{
              data.notified ? '本年度已通知。' : ''
            }}
          </p>
          <h3>页面风格</h3>
          <div class="fields">
            <label
              >主题<select v-model="cfg.theme">
                <option v-for="(name, k) in colors" :key="k" :value="k">{{ name }}</option>
              </select></label
            >
            <label>封面标题<input v-model.trim="cfg.headline" maxlength="28" required /></label>
            <label>结束语<input v-model.trim="cfg.ending" maxlength="90" /></label>
          </div>
          <div class="fields">
            <label
              >背景图地址（选填）<input v-model.trim="cfg.background" placeholder="https://" type="url"
            /></label>
            <label
              >背景音乐（点击播放）<input v-model.trim="cfg.music" placeholder="https://" type="url"
            /></label>
          </div>
          <p>资源仅支持 HTTPS，建议使用本站资源。账单默认隐藏金额，个人信息和金额不会进入分享卡。</p>
        </div>
        <div v-show="tab === 1" class="panel">
          <h3>页面顺序</h3>
          <p>封面与年度印记固定保留，缺少对应数据的页面自动跳过。隐藏章节不影响结尾的四项汇总。</p>
          <div v-for="(p, i) in cfg.pages" :key="p" class="item">
            <span>{{ i + 1 }} · {{ pages[p] }}</span>
            <button type="button" aria-label="上移" :disabled="i === 0" @click="move(cfg.pages, i, -1)">
              <ArrowUp />
            </button>
            <button
              type="button"
              aria-label="下移"
              :disabled="i === cfg.pages.length - 1"
              @click="move(cfg.pages, i, 1)"
            >
              <ArrowDown />
            </button>
            <button
              type="button"
              aria-label="隐藏页面"
              :disabled="cfg.pages.length === 1"
              @click="cfg.pages.splice(i, 1)"
            >
              <Trash2 />
            </button>
          </div>
          <button v-for="p in missing" :key="p" type="button" class="add" @click="cfg.pages.push(p)">
            <Plus />{{ pages[p] }}
          </button>
          <h3>年度称号</h3>
          <p>
            按顺序匹配，达到首个门槛即获得称号。没有匹配时显示「灵感新星」。凌晨按北京时间 0 点至 6 点前计算。
          </p>
          <div v-for="(r, i) in cfg.rules" :key="i" class="item rule">
            <input v-model="r.icon" aria-label="图标" maxlength="5" />
            <input v-model.trim="r.name" aria-label="称号" maxlength="16" required />
            <select v-model="r.metric" aria-label="统计指标">
              <option v-for="(name, k) in metrics" :key="k" :value="k">{{ name }}</option>
            </select>
            <input v-model.number="r.minimum" type="number" aria-label="门槛" min="1" required />
            <button type="button" aria-label="上移" :disabled="i === 0" @click="move(cfg.rules, i, -1)">
              <ArrowUp />
            </button>
            <button
              type="button"
              aria-label="下移"
              :disabled="i === cfg.rules.length - 1"
              @click="move(cfg.rules, i, 1)"
            >
              <ArrowDown />
            </button>
            <button type="button" aria-label="删除称号" @click="cfg.rules.splice(i, 1)"><Trash2 /></button>
          </div>
          <button
            class="add"
            type="button"
            :disabled="cfg.rules.length >= 20"
            @click="cfg.rules.push({ name: '灵感捕手', icon: '✦', metric: 'requests', minimum: 100 })"
          >
            <Plus />添加称号
          </button>
        </div>
        <div v-show="tab === 2" class="panel">
          <h3>余额奖励 · USD</h3>
          <p>
            金额填 0 即关闭。仅限有活跃记录的用户，每人每年每项一次，从年度总预算扣除。已发放 ${{
              (data.paid / 100).toFixed(2)
            }}。
          </p>
          <div class="fields">
            <AmountField v-model="cfg.budget" label="总预算" />
            <AmountField v-model="cfg.view_cents" :max="100" label="读完年报" />
            <AmountField v-model="cfg.poster_cents" :max="100" label="生成匿名分享卡" />
            <AmountField v-model="cfg.active_cents" :max="100" label="活跃达标" />
            <label
              >活跃天数门槛<input v-model.number="cfg.active_days" type="number" min="1" max="366" required
            /></label>
          </div>
          <h3>好友注册与首充</h3>
          <p>
            启用站内邀请后，用户可以勾选在分享链接和海报二维码中带上公开邀请码。注册、充值的金额、门槛与发放方式沿用站内邀请及节日规则，年报不重复发放。
          </p>
          <RouterLink class="underline" to="/admin/settings">管理邀请奖励 ↗</RouterLink>
        </div>
        <div v-show="tab === 3" class="panel">
          <h3>年度数据</h3>
          <div class="fields">
            <div v-for="(n, k) in kpis" :key="k" class="stat">
              {{ k }}<strong>{{ n }}</strong>
            </div>
          </div>
          <p>
            注册按 utm_source=annual_report
            与对应年份统计，生成分享卡人数包含撤回链接的用户。管理员预览使用本人记录，不计访问、不发奖。
          </p>
          <h3>明细归档</h3>
          <p>
            按北京时间逐日汇总可用明细，最近两天每小时刷新。早期仅有活跃日期的记录用于日历和连续天数，不补算调用次数和消费。相同时间范围内有明细的用户满
            10 人才展示百分位。
          </p>
          <Button
            type="button"
            variant="outline"
            :disabled="pending || !cfg.archive || !!data.pending"
            @click="save(true)"
            ><RefreshCw :size="15" />保存并重算所有用户</Button
          >
        </div>
      </form>
    </div>
  </AppLayout>
</template>
<style scoped>
.editor {
  color: var(--foreground, inherit);
}
.banner {
  background: radial-gradient(circle at 86% 120%, #577dff, transparent 42%), #101d44;
  border-radius: 18px;
  padding: 24px 30px;
  color: white;
}
.banner.aurora {
  background: linear-gradient(110deg, #0a1931, #147878);
}
.banner.sunset {
  background: linear-gradient(110deg, #341536, #bd465e);
}
.banner span {
  font-size: 11px;
  letter-spacing: 3px;
  color: #e2edff;
}
.banner h2 {
  font-size: clamp(22px, 3vw, 32px);
  font-weight: 650;
  margin: 8px 0;
}
.banner p {
  margin: 0;
  font-size: 13px;
}
.tabs {
  display: flex;
  gap: 4px;
  overflow: auto;
  margin: 20px 0;
  border-bottom: 1px solid #8997a531;
}
.tabs button {
  padding: 13px 16px;
  white-space: nowrap;
  border-bottom: 2px solid transparent;
  font-size: 14px;
  opacity: 0.64;
}
.tabs .chosen {
  border-color: currentColor;
  opacity: 1;
  font-weight: 600;
}
.panel {
  border: 1px solid #8997a531;
  border-radius: 16px;
  padding: clamp(16px, 3vw, 32px);
  font-size: 14px;
}
h3 {
  font-size: 17px;
  font-weight: 650;
  margin-bottom: 14px;
}
h3:not(:first-child) {
  margin-top: 28px;
}
.panel p {
  font-size: 13px;
  line-height: 1.8;
  margin: 12px 0 18px;
  opacity: 0.72;
}
.fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
  gap: 16px;
  margin-bottom: 20px;
}
.fields :deep(label) {
  font-weight: 500;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13px;
}
.fields label.toggle {
  flex-direction: row;
  align-items: center;
}
.editor :deep(input:not([type='checkbox'])),
select {
  border: 1px solid #8793a34f;
  background: transparent;
  min-width: 0;
  width: 100%;
  font-size: 14px;
  color: inherit;
  border-radius: 9px;
  height: 40px;
  padding: 0 10px;
}
select option {
  color: #172033;
  background: white;
}
.item {
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid #8997a528;
  padding: 8px 0;
}
.item span {
  flex: 1;
}
.item button,
.add {
  display: inline-flex;
  gap: 5px;
  align-items: center;
  padding: 8px;
  border-radius: 6px;
}
.item button:hover,
.add:hover,
.stat {
  background: #8396b415;
}
.item svg,
.add svg {
  width: 16px;
  height: 16px;
}
button:disabled {
  opacity: 0.35;
}
.rule {
  display: grid;
  grid-template-columns: 52px 2fr 2fr 1.4fr repeat(3, 32px);
}
.stat {
  padding: 16px;
  border-radius: 10px;
  font-size: 13px;
}
.stat strong {
  display: block;
  font-size: 24px;
  margin-top: 8px;
}
@media (max-width: 690px) {
  .rule {
    grid-template-columns: 44px 1fr 1fr;
  }
  .rule input:nth-of-type(3) {
    grid-column: span 2;
  }
  .tabs button {
    padding-inline: 9px;
  }
}
</style>
