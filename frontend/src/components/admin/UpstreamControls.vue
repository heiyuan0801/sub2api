<template>
  <div class="space-y-3">
    <p class="text-xs leading-5 text-muted-foreground">
      {{
        quality
          ? zh
            ? '定时发送真实的随机算术题，可能产生费用。只有连续返回错误整数才会触发隔离，仅影响该账号的该模型。超时或无法判定会清空连续计数。保存同名规则会重新开始并解除隔离。'
            : 'Scheduled arithmetic questions incur real requests. Only consecutive incorrect integers isolate this account/model. Inconclusive results reset the streak. Saving a rule releases existing isolation.'
          : zh
            ? '读取近一小时的美元钱包余额。跌破阈值和恢复时发送邮件，失败五分钟后重试。请启用已有的余额探测，或手动查询。'
            : 'Reads USD wallet samples from the last hour. Sends email on low balance and recovery. Retries after five minutes. Enable balance probes or refresh manually.'
      }}
    </p>
    <form @submit.prevent="save()" class="flex flex-wrap items-end gap-3">
      <label class="min-w-0 max-w-full"
        >{{ zh ? '上游账号' : 'Account'
        }}<select v-model="account" class="input" required>
          <option disabled :value="0">{{ zh ? '选择账号' : 'Select' }}</option>
          <option v-for="a in accounts" :key="a.id" :value="a.id">#{{ a.id }} · {{ a.name }}</option>
        </select></label
      >
      <template v-if="quality"
        ><label>{{ zh ? '模型' : 'Model' }}<input required v-model.trim="model" class="input" /></label>
        <label
          >{{ zh ? '间隔（分钟）' : 'Minutes'
          }}<input required class="input w-24" type="number" v-model="interval" min="10" max="1440"
        /></label>
        <label
          >{{ zh ? '连续答错' : 'Failures'
          }}<input required class="input w-20" type="number" v-model="fail" min="2" max="10"
        /></label>
        <label
          >{{ zh ? '恢复次数' : 'Recovery'
          }}<input required class="input w-20" type="number" v-model="pass" min="1" max="10"
        /></label>
        <label class="pb-2"
          ><input type="checkbox" v-model="isolate" /> {{ zh ? '自动隔离' : 'Auto isolate' }}</label
        >
      </template>
      <template v-else
        ><label
          >{{ zh ? '低于 USD' : 'Below USD'
          }}<input required v-model="threshold" type="number" step="any" min="0.00000001" class="input"
        /></label>
        <label
          >{{ zh ? '收件邮箱' : 'Email'
          }}<input required type="email" class="input" v-model.trim="email" /></label
      ></template>
      <button class="btn btn-primary" :disabled="busy || !account">
        {{ zh ? '保存规则' : 'Save rule' }}
      </button>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="load">
        {{ zh ? '刷新' : 'Refresh' }}
      </button>
    </form>
    <p v-if="error" class="text-red-600">{{ error }}</p>
    <div class="overflow-x-auto" v-if="data">
      <table v-if="quality">
        <thead>
          <tr>
            <th>{{ zh ? '账号 / 模型' : 'Account / Model' }}</th>
            <th>{{ zh ? '间隔 / 错 / 对' : 'Min / fail / pass' }}</th>
            <th>{{ zh ? '状态' : 'State' }}</th>
            <th>{{ zh ? '最近结果' : 'Verdict' }}</th>
            <th>{{ zh ? '下次' : 'Next' }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="q in data.quality" :key="q.account_id + q.model">
            <td>{{ name(q.account_id) }} / {{ q.model }}</td>
            <td>{{ q.interval_minutes }} / {{ q.fail_limit }} / {{ q.pass_limit }}</td>
            <td :class="q.blocked ? 'text-red-600' : ''">
              {{
                q.blocked
                  ? zh
                    ? '已隔离'
                    : 'Isolated'
                  : q.isolate
                    ? zh
                      ? '自动隔离开启'
                      : 'Automatic'
                    : zh
                      ? '仅观察'
                      : 'Observe'
              }}
            </td>
            <td>{{ verdict(q.verdict) }} · {{ q.failures || q.successes }} · {{ q.latency_ms ?? '—' }} ms</td>
            <td>{{ date(q.due) }}</td>
            <td>
              <button class="me-3 underline" @click="edit(q)">{{ zh ? '编辑' : 'Edit' }}</button
              ><button :disabled="busy" class="text-red-600" @click="save(q.account_id, q.model)">
                {{ zh ? '移除并解隔离' : 'Remove and release' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <table v-else>
        <thead>
          <tr>
            <th>{{ zh ? '账号' : 'Account' }}</th>
            <th>USD</th>
            <th>Email</th>
            <th>{{ zh ? '余额状态' : 'State' }}</th>
            <th>{{ zh ? '采样时间' : 'Sample' }}</th>
            <th>{{ zh ? '上次通知' : 'Notified' }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in data.alerts" :key="a.account_id">
            <td>{{ name(a.account_id) }}</td>
            <td>{{ a.threshold }}</td>
            <td>{{ a.email }}</td>
            <td>
              {{
                !a.sampled_at || Date.now() - Date.parse(a.sampled_at) > 3600000
                  ? '—'
                  : a.low
                    ? zh
                      ? '不足'
                      : 'Low'
                    : zh
                      ? '充足'
                      : 'OK'
              }}
            </td>
            <td>{{ date(a.sampled_at) }}</td>
            <td>{{ a.pending ? (zh ? '待发送' : 'Pending') : date(a.notified_at) }}</td>
            <td>
              <button
                class="me-3 underline"
                @click="editAlert(a)"
              >
                {{ zh ? '编辑' : 'Edit' }}</button
              ><button :disabled="busy" class="text-red-600" @click="save(a.account_id)">
                {{ zh ? '删除' : 'Remove' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
      <p class="p-3 text-muted-foreground" v-if="!(quality ? data.quality : data.alerts).length">
        {{ zh ? '尚未配置规则' : 'No rules configured' }}
      </p>
      <details v-if="quality" class="mt-3">
        <summary class="cursor-pointer">{{ zh ? '最近 50 次检测' : 'Last 50 checks' }}</summary>
        <table>
          <tbody>
            <tr v-for="e in data.events" :key="e.id">
              <td>{{ date(e.created_at) }}</td>
              <td>{{ name(e.account_id) }}</td>
              <td>{{ e.model }}</td>
              <td>{{ verdict(e.verdict) }}</td>
              <td>{{ e.latency_ms }} ms</td>
              <td>{{ e.blocked ? (zh ? '已隔离' : 'Isolated') : '' }}</td>
            </tr>
          </tbody>
        </table>
      </details>
    </div>
    <TotpStepUpDialog :controller="proof" funds />
  </div>
</template>
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AssetRow } from '@/api/admin/upstreamAssets'
import { ops, type Controls } from '@/api/operations'
import { useStepUp, StepUpCancelledError } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
const props = defineProps<{ accounts: AssetRow[]; quality: boolean }>()
const { locale } = useI18n(),
  zh = computed(() => locale.value.startsWith('zh')),
  proof = useStepUp()
const model = ref(''),
  account = ref(0),
  interval = ref(30),
  pass = ref(2),
  fail = ref(3),
  isolate = ref(false),
  threshold = ref(10),
  email = ref(''),
  busy = ref(false),
  error = ref(''),
  data = ref<Controls>()
const date = (v?: string) => (v ? new Date(v).toLocaleString() : '—')
const name = (id: number) => props.accounts.find((a) => a.id === id)?.name || '#' + id
function verdict(v: string) {
  const labels: Record<string, string> = { waiting: '待检测', pass: '正确', wrong: '错误', unknown: '未判定' }
  return zh.value ? labels[v] || v : v
}
function editAlert(a: Controls['alerts'][number]) {
  account.value = a.account_id
  threshold.value = a.threshold
  email.value = a.email
}
function edit(q: Controls['quality'][number]) {
  account.value = q.account_id
  model.value = q.model
  interval.value = q.interval_minutes
  pass.value = q.pass_limit
  fail.value = q.fail_limit
  isolate.value = q.isolate
}
async function load() {
  error.value = ''
  try {
    data.value = (await ops.controls()).data
  } catch {
    error.value = zh.value ? '获取规则失败' : 'Failed to load rules'
  }
}
async function save(removeID?: number, m?: string) {
  if (busy.value) return
  const id = removeID || account.value
  const kind = props.quality ? 'quality' : 'alert'
  const req = removeID
    ? { account_id: id, model: m, remove: true }
    : props.quality
      ? {
          account_id: id,
          model: model.value,
          interval_minutes: interval.value,
          pass_limit: pass.value,
          fail_limit: fail.value,
          isolate: isolate.value
        }
      : { account_id: id, threshold: threshold.value, email: email.value }
  if (
    !confirm(
      name(id) +
        ' · ' +
        (removeID
          ? zh.value
            ? '确认移除规则？'
            : 'Remove rule?'
          : props.quality
            ? zh.value
              ? '确认启用定时付费检测？'
              : 'Enable recurring paid checks?'
            : zh.value
              ? '确认设置余额提醒？'
              : 'Set alert?')
    )
  )
    return
  busy.value = true
  try {
    await proof.run(() => ops.set(kind, req))
    await load()
  } catch (e) {
    if (!(e instanceof StepUpCancelledError))
      error.value = (e as Error).message || (zh.value ? '保存失败' : 'Save failed')
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>
