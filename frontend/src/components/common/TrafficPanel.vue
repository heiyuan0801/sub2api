<template>
  <details class="rounded-xl border bg-card text-sm" @toggle="toggle">
    <summary class="cursor-pointer p-4 font-medium">
      {{ zh ? '实时请求与连接诊断' : 'Live requests and diagnostics' }}
      <span class="ms-2 text-xs font-normal text-muted-foreground">{{
        zh ? '当前节点 · 每 5 秒更新' : 'Current node · every 5s'
      }}</span>
    </summary>
    <div class="space-y-3 border-t p-4">
      <div class="flex flex-wrap items-center gap-3">
        <button v-if="admin" class="btn btn-secondary" @click="switchMode">
          {{
            reviews ? (zh ? '返回实时请求' : 'Live requests') : zh ? '零输出账单复核' : 'Review zero output'
          }}
        </button>
        <template v-if="!reviews">
          <span class="font-semibold text-emerald-600"
            >{{ list.filter((v) => !v.status).length }} {{ zh ? '处理中' : 'active' }}</span
          >
          <select class="input w-auto" v-model="filter" :aria-label="zh ? '状态' : 'Status'">
            <option value="all">{{ zh ? '全部' : 'All' }}</option>
            <option value="live">{{ zh ? '处理中' : 'Active' }}</option>
            <option value="error">{{ zh ? '失败和中断' : 'Errors and cancellations' }}</option>
          </select>
        </template>
        <button class="btn btn-secondary ms-auto" :disabled="busy" @click="load">
          {{ zh ? '刷新' : 'Refresh' }}
        </button>
      </div>
      <p v-if="error" class="text-red-600">{{ zh ? '获取失败，请重试' : 'Could not load, retry' }}</p>
      <template v-if="reviews">
        <p class="text-xs text-muted-foreground">
          {{
            zh
              ? '24 小时内最近 100 条零输出 Token 记录。工具调用、缓存写入和中断均可能产生费用，未核实的扣款显示为 —。'
              : 'Last 100 zero-output entries within 24 hours. Tool calls, cache writes and interruptions may incur charges. Unverified debits show —.'
          }}
        </p>
        <div class="overflow-x-auto">
          <table>
            <thead>
              <tr>
                <th
                  v-for="col in zh
                    ? ['时间', '模型', '用户 / 账号', '输入 / 缓存', '计费 / 实扣 USD', '复核线索', '请求 ID']
                    : [
                        'Time',
                        'Model',
                        'User / account',
                        'Input / cache',
                        'Cost / debit USD',
                        'Evidence',
                        'Request ID'
                      ]"
                  :key="col"
                >
                  {{ col }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in flagged" :key="r.id">
                <td>{{ date(r.at) }}</td>
                <td>{{ r.model }}</td>
                <td>{{ r.user }} / {{ r.account }}</td>
                <td>{{ r.input }} / {{ r.cache }}</td>
                <td>{{ r.amount }} / {{ r.paid ?? '—' }}</td>
                <td>{{ label(r.cause) }}</td>
                <td>{{ r.request }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-else>
        <p class="text-xs text-muted-foreground">
          {{
            zh
              ? '显示最多 200 个进行中的请求及最近 30 分钟内的完成记录，合计最多 300 条。中断原因以网关观察为准。'
              : 'Up to 200 active requests plus recent completions within 30 minutes, capped at 300. Causes reflect gateway observations.'
          }}
        </p>
        <div class="overflow-x-auto">
          <table>
            <thead>
              <tr>
                <th>{{ zh ? '开始' : 'Start' }}</th>
                <th>{{ zh ? '模型 / 接口' : 'Model / route' }}</th>
                <th v-if="admin">{{ zh ? '用户 / 账号' : 'User / account' }}</th>
                <th>Key / {{ zh ? '分组' : 'Group' }}</th>
                <th>{{ zh ? '状态' : 'State' }}</th>
                <th>HTTP</th>
                <th>{{ zh ? '首字 / 耗时' : 'TTFT / elapsed' }} (ms)</th>
                <th>{{ zh ? '选取次数' : 'Picks' }}</th>
                <th>ID</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in visible" :key="r.id + r.start">
                <td>{{ date(r.start) }}</td>
                <td>
                  {{ r.model || '—' }}<br /><small>{{ r.route }}</small>
                </td>
                <td v-if="admin">{{ r.user }} / {{ r.account ?? '—' }}</td>
                <td>{{ r.key }} / {{ r.group ?? '—' }}</td>
                <td :class="failed(r) ? 'text-red-600' : !r.status ? 'text-emerald-600' : ''">
                  {{ label(r.cause) }}
                </td>
                <td>{{ r.status || '—' }} {{ r.upstream ? ' / ' + r.upstream : '' }}</td>
                <td>{{ r.first ?? '—' }} / {{ r.elapsed }}</td>
                <td>{{ r.tries }}</td>
                <td>{{ r.id }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <p v-if="!busy && !error && !(reviews ? flagged : visible).length" class="text-muted-foreground">
        {{ zh ? '暂无数据' : 'No data' }}
      </p>
    </div>
  </details>
</template>
<script setup lang="ts">
import { ref, computed, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { ops, type Traffic, type Review } from '@/api/operations'
const props = defineProps<{ admin?: boolean }>()
const { locale } = useI18n()
const zh = computed(() => locale?.value?.startsWith('zh') ?? true)
const reasons: Record<string, string> = {
  receiving: '接收请求',
  routing: '调度中',
  processing: '上游处理中',
  cancelled: '请求上下文中断',
  stream_error: '流中断',
  upstream: '上游错误',
  gateway: '网关错误',
  rejected: '请求被拒',
  switched: '重新选取后完成',
  completed: '已完成',
  subscription: '订阅',
  cache_write: '缓存写入',
  first_seen: '有首字记录',
  no_first_stream: '流式无首字记录',
  no_output: '未报告输出'
}
const label = (s: string) => (zh.value ? reasons[s] || s : s.replace(/_/g, ' '))
const date = (d: string) => new Date(d).toLocaleTimeString()
const list = ref<Traffic[]>([]),
  flagged = ref<Review[]>([]),
  reviews = ref(false),
  busy = ref(false),
  error = ref(false),
  filter = ref('all')
const failed = (v: Traffic) => (v.status ?? 0) >= 400 || ['cancelled', 'stream_error'].includes(v.cause)
const visible = computed(() =>
  list.value.filter((v) => filter.value === 'all' || (filter.value === 'live' ? !v.status : failed(v)))
)
let timer: ReturnType<typeof setInterval> | undefined
async function load() {
  if (busy.value) return
  busy.value = true
  error.value = false
  try {
    if (reviews.value) flagged.value = (await ops.reviews()).data
    else list.value = (await ops.traffic(!!props.admin)).data
  } catch {
    error.value = true
  } finally {
    busy.value = false
  }
}
function switchMode() {
  if (!busy.value) {
    reviews.value = !reviews.value
    void load()
  }
}
function toggle(e: Event) {
  clearInterval(timer)
  if ((e.currentTarget as HTMLDetailsElement).open) {
    void load()
    timer = setInterval(() => {
      if (!document.hidden && !reviews.value) void load()
    }, 5000)
  }
}
onBeforeUnmount(() => clearInterval(timer))
</script>
<style scoped>
table {
  width: 100%;
  font-size: 12px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
th,
td {
  text-align: left;
  padding: 9px;
  border-bottom: 1px solid var(--color-border, #8882);
}
</style>
