<template>
  <div class="space-y-3">
    <p class="text-xs leading-5 text-muted-foreground">
      {{
        zh
          ? '用管理员自己的单分组 Key 依次发出 2 至 5 次真实请求，复用同一长前缀，每次约数千输入 Token。按实际调用计费，停止后已发出的请求仍可能扣费。'
          : 'Uses your own single-group key for 2–5 sequential billable requests sharing a prefix of several thousand tokens. Stopping does not reverse submitted calls.'
      }}
    </p>
    <fieldset :disabled="busy" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <label
        >{{ zh ? '分组 / Key' : 'Group / key'
        }}<select v-model="id" class="input">
          <option disabled :value="0">{{ zh ? '选择单分组密钥' : 'Select key' }}</option>
          <option v-for="k in keys" :key="k.id" :value="k.id">
            {{ k.group?.name || k.group_id }} / {{ k.name }}
          </option>
        </select></label
      >
      <label
        >{{ zh ? '协议' : 'Protocol'
        }}<select v-model="path" class="input">
          <option value="chat/completions">Chat Completions</option>
          <option value="responses">Responses</option>
          <option value="messages">Claude Messages</option>
        </select></label
      >
      <label>{{ zh ? '文本模型' : 'Text model' }}<input class="input" v-model.trim="model" /></label>
      <label
        >{{ zh ? '次数' : 'Rounds'
        }}<select v-model="rounds" class="input">
          <option v-for="n in [2, 3, 4, 5]" :key="n" :value="n">{{ n }}</option>
        </select></label
      >
    </fieldset>
    <div class="flex flex-wrap gap-2">
      <button v-if="!busy" :disabled="!selected || !model" class="btn btn-primary" @click="run">
        {{ zh ? '开始付费实测' : 'Run billable test' }}
      </button>
      <button v-else class="btn btn-secondary" @click="stop">{{ zh ? '停止' : 'Stop' }}</button>
      <button v-if="results.length" class="btn btn-secondary" :disabled="busy" @click="sync">
        {{ zh ? '查询账单' : 'Match usage' }}
      </button>
    </div>
    <p v-if="error" class="text-red-600">{{ error }}</p>
    <div class="overflow-auto" v-if="results.length">
      <table>
        <thead>
          <tr>
            <th>#</th>
            <th>HTTP</th>
            <th>{{ zh ? '命中 / 总输入' : 'Hits / input' }}</th>
            <th>{{ zh ? '缓存率' : 'Cache' }}</th>
            <th>{{ zh ? '耗时' : 'Elapsed' }} ms</th>
            <th>TTFT ms</th>
            <th>USD</th>
            <th>{{ zh ? '请求 ID' : 'Request ID' }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in results" :key="r.rid">
            <td>{{ i + 1 }}</td>
            <td>{{ r.status }}</td>
            <td>{{ r.hits ?? '—' }} / {{ r.total ?? '—' }}</td>
            <td>{{ r.rate }}</td>
            <td>{{ r.ms }}</td>
            <td>{{ r.first ?? '—' }}</td>
            <td>{{ r.cost ?? '—' }}</td>
            <td>{{ r.rid }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="text-xs text-muted-foreground">
      {{
        zh
          ? '首轮为预热。缓存取自上游用量响应，未返回的字段及未匹配到账单的费用显示为 —。'
          : 'First call warms the cache. Missing upstream counters and unmatched charges show —.'
      }}
    </p>
  </div>
</template>
<script setup lang="ts">
import { onMounted, onBeforeUnmount, computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { list } from '@/api/keys'
import { usageAPI } from '@/api/usage'
import type { ApiKey } from '@/types'
import { cacheUsage } from '@/api/operations'
const { locale } = useI18n(),
  zh = computed(() => locale.value.startsWith('zh'))
const keys = ref<ApiKey[]>([]),
  id = ref(0),
  path = ref('chat/completions'),
  model = ref(''),
  rounds = ref(3),
  busy = ref(false),
  error = ref('')
const selected = computed(() => keys.value.find((k) => k.id === id.value))
type Result = ReturnType<typeof cacheUsage> & {
  rid: string
  ms: number
  status: number
  cost?: number
  first?: number | null
}
const results = ref<Result[]>([])
let controller: AbortController | undefined
let keyID = 0
function stop() {
  controller?.abort()
}
onBeforeUnmount(stop)
onMounted(async () => {
  try {
    keys.value = (await list(1, 100, { status: 'active' })).items.filter(
      (k) => k.group_id && !k.is_aggregate && k.status === 'active'
    )
  } catch {
    error.value = zh.value ? '密钥获取失败' : 'Unable to load keys'
  }
})
async function sync() {
  const batch = results.value
  try {
    const logs = (await usageAPI.list(1, 100, keyID)).items
    for (const r of batch) {
      const line = logs.find((v) => v.api_key_id === keyID && v.request_id === 'client:' + r.rid)
      if (line) {
        r.cost = line.actual_cost
        r.first = line.first_token_ms
      }
    }
  } catch {
    error.value = zh.value ? '账单尚未匹配' : 'Could not load usage'
  }
}
async function run() {
  const key = selected.value
  if (
    !key ||
    busy.value ||
    !model.value ||
    !confirm(
      zh.value
        ? `确认用 ${key.name} 对 ${model.value} 发起 ${rounds.value} 次付费请求？`
        : `Make ${rounds.value} billable calls with ${key.name} to ${model.value}?`
    )
  )
    return
  const cancel = new AbortController()
  controller = cancel
  busy.value = true
  results.value = []
  keyID = key.id
  error.value = ''
  try {
    const prefix =
      crypto.randomUUID() +
      '\n' +
      Array.from({ length: 850 }, (_, i) => 'item ' + i + ' is green.').join(' ') +
      '\nRespond only with OK.'
    for (let i = 0; i < rounds.value && !cancel.signal.aborted; i++) {
      const rid = crypto.randomUUID(),
        start = performance.now(),
        claude = path.value === 'messages'
      const message = {
        role: 'user',
        content: claude ? [{ type: 'text', text: prefix, cache_control: { type: 'ephemeral' } }] : prefix
      }
      const body = {
        model: model.value,
        stream: false,
        ...(path.value === 'responses'
          ? { input: prefix, max_output_tokens: 32 }
          : { messages: [message], max_tokens: 32 })
      }
      const response = await fetch('/v1/' + path.value, {
        method: 'POST',
        credentials: 'omit',
        redirect: 'error',
        referrerPolicy: 'no-referrer',
        headers: {
          Authorization: 'Bearer ' + key.key,
          'Content-Type': 'application/json',
          'X-Client-Request-ID': rid,
          ...(claude ? { 'anthropic-version': '2023-06-01' } : {})
        },
        body: JSON.stringify(body),
        signal: AbortSignal.any([cancel.signal, AbortSignal.timeout(60000)])
      })
      const parsed = response.ok ? await response.json() : null
      results.value.push({
        rid: response.headers.get('X-Client-Request-ID') || rid,
        status: response.status,
        ms: Math.round(performance.now() - start),
        ...cacheUsage(parsed?.usage)
      })
      if (!response.ok || parsed?.error || !parsed?.usage) break
    }
    if (results.value.length && !cancel.signal.aborted) await sync()
  } catch {
    error.value = cancel.signal.aborted
      ? zh.value
        ? '已停止'
        : 'Stopped'
      : zh.value
        ? '请求失败或超时，请在使用记录复核'
        : 'Request failed or timed out. Verify usage.'
  } finally {
    busy.value = false
  }
}
</script>
