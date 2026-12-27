<template>
  <section class="rounded-2xl border bg-card text-sm">
    <div class="flex flex-wrap items-center gap-2 p-3">
      <Settings2 :size="16" class="mx-1 text-muted-foreground" />
      <button
        v-for="(name, i) in labels"
        :key="i"
        class="rounded-lg px-3 py-2 font-medium hover:bg-muted"
        :aria-pressed="tab === i"
        :class="tab === i ? 'bg-muted text-foreground' : 'text-muted-foreground'"
        @click="tab = tab === i ? -1 : i"
      >
        {{ name }}
      </button>
    </div>
    <div v-if="tab >= 0" class="space-y-3 border-t p-4">
      <PriceCorrection v-if="tab === 0" :groups="snapshot.groups" />
      <UpstreamControls
        v-if="tab === 1 || tab === 2"
        :key="tab"
        :quality="tab === 1"
        :accounts="snapshot.accounts"
      />
      <CacheTest v-if="tab === 3" />
      <template v-if="tab === 4">
        <form class="flex flex-wrap gap-3" @submit.prevent="compare">
          <input
            required
            v-model.trim="model"
            :disabled="busy"
            class="input max-w-sm"
            :placeholder="zh ? '输入完整模型名' : 'Exact model ID'"
          />
          <button :disabled="busy" class="btn btn-primary">{{ zh ? '对比分组' : 'Compare groups' }}</button>
        </form>
        <p class="text-xs text-muted-foreground">
          {{
            zh
              ? '仅比较已明确列出该模型的分组。取当前首档基础单价 × 分组倍率 × 时段倍率，未计个人优惠。近一小时指标为分组整体表现。'
              : 'Only groups listing this model. First-tier price × group × current time multiplier, before individual discounts. Metrics are group-wide over 1h.'
          }}
        </p>
        <div v-if="offers.length" class="overflow-auto">
          <table>
            <thead>
              <tr>
                <th>{{ zh ? '分组' : 'Group' }}</th>
                <th>{{ zh ? '上游 / 计费模型' : 'Upstream / billing' }}</th>
                <th>{{ zh ? '倍率' : 'Rate' }}</th>
                <th>{{ zh ? '输入 / 输出 USD/M' : 'In / out USD/M' }}</th>
                <th>{{ zh ? '按次 USD' : 'USD / call' }}</th>
                <th>TTFT ms</th>
                <th>{{ zh ? '缓存率' : 'Cache' }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in offers" :key="r.group.id">
                <td>{{ r.group.name }}</td>
                <td>{{ r.price.upstream || '—' }} / {{ r.price.billed || '—' }}</td>
                <td>{{ r.price.rate }} × {{ r.price.time_rate }}</td>
                <td>{{ effective(r.price, 'input') ?? '—' }} / {{ effective(r.price, 'output') ?? '—' }}</td>
                <td>{{ effective(r.price, 'per_request') ?? '—' }}</td>
                <td>{{ r.group.metrics[60]?.ttft?.toFixed(0) ?? '—' }}</td>
                <td>
                  {{ r.group.metrics[60]?.cache == null ? '—' : r.group.metrics[60].cache?.toFixed(1) + '%' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <template v-if="tab === 5">
        <div class="flex flex-wrap items-center gap-2">
          <select
            v-model="modelTest"
            :disabled="busy"
            class="input w-auto"
            :aria-label="zh ? '复测内容' : 'Check'"
          >
            <option :value="false">{{ zh ? '上游余额' : 'Balance' }}</option>
            <option :value="true">{{ zh ? '指定模型连通性' : 'Model connectivity' }}</option>
          </select>
          <input
            v-if="modelTest"
            class="input max-w-xs"
            :disabled="busy"
            v-model.trim="testModel"
            :placeholder="zh ? '填写模型 ID' : 'Model ID'"
          />
        </div>
        <div class="flex flex-wrap gap-3">
          <button
            class="btn btn-secondary"
            :disabled="busy"
            @click="
              selected = accounts
                .filter((a) =>
                  results[a.id]
                    ? ['failed', 'unauthorized'].includes(results[a.id])
                    : !modelTest && ['failed', 'unauthorized'].includes(a.balance?.status || '')
                )
                .map((a) => a.id)
                .slice(0, 50)
            "
          >
            {{ zh ? '选择失败项' : 'Select failed' }}
          </button>
          <button class="btn btn-secondary" :disabled="busy" @click="selected = []">
            {{ zh ? '清空' : 'Clear' }}
          </button>
          <button
            class="btn btn-primary"
            :disabled="busy || !selected.length || (modelTest && !testModel)"
            @click="retest"
          >
            {{
              modelTest ? (zh ? '批量测试模型' : 'Test models') : zh ? '批量复查余额' : 'Retest balances'
            }}
            · {{ selected.length }} / 50
          </button>
        </div>
        <div class="max-h-72 overflow-auto">
          <table>
            <tbody>
              <tr v-for="a in accounts" :key="a.id">
                <td>
                  <label
                    ><input
                      v-model="selected"
                      type="checkbox"
                      :value="a.id"
                      :disabled="busy || (!selected.includes(a.id) && selected.length >= 50)"
                    />
                    #{{ a.id }} · {{ a.name }}</label
                  >
                </td>
                <td>{{ a.site }}</td>
                <td v-if="modelTest">{{ timings[a.id] != null ? timings[a.id] + ' ms' : '—' }}</td>
                <td v-else>{{ a.balance?.amount ?? '—' }} {{ a.balance?.unit }}</td>
                <td>{{ state(results[a.id] || (!modelTest && a.balance?.status) || '') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <div v-if="tab >= 4" class="flex items-center gap-3">
        <span role="status">{{ status }}</span><button
          v-if="busy"
          class="btn btn-secondary"
          @click="stopped = true"
        >
          {{ zh ? '停止后续请求' : 'Stop queue' }}
        </button>
      </div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { Settings2 } from '@/components/icons/siteGlyphs'
import { checkPrices, type AssetRow, type Price, type Snapshot } from '@/api/admin/upstreamAssets'
import { effective } from '@/api/operations'
import { probeUpstreamBalance, testAccountModel } from '@/api/admin/accounts'
import PriceCorrection from './PriceCorrection.vue'
import UpstreamControls from './UpstreamControls.vue'
import CacheTest from './CacheTest.vue'
const props = defineProps<{ snapshot: Snapshot }>(),
  emit = defineEmits<{ refresh: [] }>()
const { locale } = useI18n(),
  zh = computed(() => locale.value.startsWith('zh'))
const labels = computed(() =>
  zh.value
    ? ['倍率退差', '模型质量', '余额提醒', '缓存实测', '同模型比价', '批量复测']
    : ['Corrections', 'Model quality', 'Balance alerts', 'Cache test', 'Compare prices', 'Batch retest']
)
const accounts = computed(() => props.snapshot.accounts)
const modelTest = ref(false),
  testModel = ref(''),
  timings = ref<Record<number, number>>({})
const tab = ref(-1),
  selected = ref<number[]>([]),
  results = ref<Record<number, string>>({}),
  busy = ref(false),
  stopped = ref(false),
  status = ref(''),
  model = ref('')
const offers = ref<{ group: AssetRow; price: Price }[]>([])
function state(s: string) {
  const labels: Record<string, string> = {
    ok: '成功',
    failed: '失败',
    unauthorized: '鉴权失败',
    unsupported: '不支持',
    checking: '查询中'
  }
  return zh.value ? labels[s] || '未查询' : s || '—'
}
watch([modelTest, testModel], () => {
  results.value = {}
  timings.value = {}
  status.value = ''
})
watch(model, () => {
  offers.value = []
  status.value = ''
})
watch(tab, () => {
  stopped.value = true
  status.value = ''
})
onBeforeUnmount(() => {
  stopped.value = true
})
async function queue<T>(rows: T[], task: (item: T) => Promise<void>) {
  busy.value = true
  stopped.value = false
  let done = 0,
    failed = 0,
    index = 0
  const worker = async () => {
    while (index < rows.length && !stopped.value) {
      const row = rows[index++]
      try {
        await task(row)
      } catch {
        failed++
      }
      status.value = `${++done} / ${rows.length} · ${zh.value ? '失败' : 'Failed'} ${failed}`
    }
  }
  try {
    await Promise.all([worker(), worker()])
  } finally {
    busy.value = false
  }
}
async function compare() {
  if (busy.value || !model.value) return
  const name = model.value
  offers.value = []
  await queue(props.snapshot.groups, async (group) => {
    const price = (await checkPrices(group.id, '')).data.find((p) => p.model === name)
    if (price && name === model.value) offers.value.push({ price, group })
  })
  offers.value.sort(
    (a, b) => (effective(a.price, 'input') ?? Infinity) - (effective(b.price, 'input') ?? Infinity)
  )
  if (!offers.value.length) status.value += zh.value ? ' · 未找到匹配分组' : ' · No matching groups'
}
async function retest() {
  const message = modelTest.value
    ? zh.value
      ? `对 ${selected.value.length} 个账号发起 ${testModel.value} 真实测试？可能产生费用。`
      : `Test ${testModel.value} on ${selected.value.length} accounts? Charges may apply.`
    : zh.value
      ? '向选中账号的上游查询余额？'
      : 'Query selected upstream balances?'
  if (busy.value || !selected.value.length || (modelTest.value && !testModel.value) || !confirm(message))
    return
  results.value = {}
  timings.value = {}
  await queue([...selected.value].slice(0, 50), async (id) => {
    results.value[id] = 'checking'
    try {
      if (modelTest.value) {
        const check = await testAccountModel(id, { model_id: testModel.value })
        timings.value[id] = check.latency_ms
        if (check.status !== 'success') throw new Error('failed')
        results.value[id] = 'ok'
        return
      }
      const v = await probeUpstreamBalance(id)
      const s = v.error ? 'failed' : v.snapshot?.balance?.status || 'failed'
      results.value[id] = s
      if (s !== 'ok') throw new Error(s)
    } catch (e) {
      if (results.value[id] === 'checking') results.value[id] = 'failed'
      throw e
    }
  })
  emit('refresh')
}
</script>
<style scoped>
section :deep(table) {
  width: 100%;
  white-space: nowrap;
  font-size: 13px;
  text-align: left;
  font-variant-numeric: tabular-nums;
}
section :deep(th),
section :deep(td) {
  padding: 10px;
  border-bottom: 1px solid #8882;
}
section :deep(label .input) {
  display: block;
  margin-top: 5px;
}
</style>
