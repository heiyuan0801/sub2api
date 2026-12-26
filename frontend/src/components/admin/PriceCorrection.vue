<template>
  <div class="space-y-3">
    <p class="text-xs leading-5 text-muted-foreground">
      {{
        zh
          ? '仅退回已核实的余额多扣款。按原始基础费用 × 正确的最终倍率重算，不补扣。跳过无扣款凭据、涉及试用金、订阅、非 Token 计费或已退差的记录。时间按本地时区，含开始、不含结束，每批最多 31 天、1000 条。'
          : 'Only verified wallet overcharges are credited. Original base cost × corrected final rate. Excludes trial, subscription, non-token, unverified and corrected rows. Local time, exclusive end. Up to 31 days and 1,000 rows.'
      }}
    </p>
    <fieldset :disabled="busy" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <label
        >{{ zh ? '分组' : 'Group'
        }}<select v-model="form.group_id" class="input">
          <option :value="0" disabled>{{ zh ? '请选择' : 'Select' }}</option>
          <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
        </select></label
      >
      <label>{{ zh ? '原记录模型' : 'Logged model' }}<input v-model.trim="form.model" class="input" /></label>
      <label
        >{{ zh ? '用户 ID，0 为全部' : 'User ID, 0 for all'
        }}<input v-model.number="form.user_id" type="number" min="0" class="input"
      /></label>
      <label
        >{{ zh ? '开始' : 'From' }}<input type="datetime-local" v-model="form.from" class="input"
      /></label>
      <label>{{ zh ? '结束' : 'To' }}<input type="datetime-local" v-model="form.to" class="input" /></label>
      <label
        >{{ zh ? '正确最终倍率' : 'Correct final multiplier'
        }}<input v-model.trim="form.rate" inputmode="decimal" class="input" placeholder="0.1"
      /></label>
      <label class="sm:col-span-2"
        >{{ zh ? '调整原因' : 'Reason' }}<input v-model.trim="form.reason" maxlength="80" class="input"
      /></label>
      <button class="btn btn-secondary self-end" @click="adjust(false)" :disabled="!valid">
        {{ zh ? '生成退差预览' : 'Preview correction' }}
      </button>
    </fieldset>
    <div v-if="plan" class="rounded-xl border p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <strong
          >{{ plan.applied ? (zh ? '已退差' : 'Credited') : zh ? '预计退差' : 'Preview' }} ${{ plan.total }} ·
          {{ plan.lines.length }} {{ zh ? '笔' : 'rows' }} · {{ zh ? '跳过' : 'Skipped' }}
          {{ plan.skipped }}</strong
        >
        <button
          v-if="!plan.applied && plan.lines.length"
          :disabled="busy"
          class="btn btn-primary"
          @click="adjust(true)"
        >
          {{ zh ? '确认退回余额' : 'Credit balances' }}
        </button>
      </div>
      <div class="max-h-60 overflow-auto">
        <table>
          <thead>
            <tr>
              <th>{{ zh ? '请求' : 'Request' }}</th>
              <th>{{ zh ? '用户' : 'User' }} / Key</th>
              <th>{{ zh ? '原实扣' : 'Paid' }}</th>
              <th>{{ zh ? '退回余额' : 'Credit' }}</th>
              <th>{{ zh ? '返还额度' : 'Quota' }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="line in plan.lines" :key="line.id">
              <td>{{ line.request }}</td>
              <td>{{ line.user_id }} / {{ line.key }}</td>
              <td>{{ line.paid }}</td>
              <td>{{ line.refund }}</td>
              <td>{{ line.quota }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <p role="alert" v-if="error" class="text-red-600">{{ error }}</p>
    <details @toggle="load">
      <summary class="cursor-pointer">{{ zh ? '最近 100 条退差记录' : 'Latest 100 corrections' }}</summary>
      <div class="max-h-64 overflow-auto">
        <table>
          <tbody>
            <tr v-for="v in entries" :key="v.item + v.at">
              <td>{{ new Date(v.at).toLocaleString() }}</td>
              <td>{{ v.item }}</td>
              <td>+${{ v.amount }}</td>
              <td>{{ zh ? '操作人' : 'Operator' }} #{{ v.actor }}</td>
              <td>{{ v.details }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </details>
    <TotpStepUpDialog :controller="proof" funds />
  </div>
</template>
<script setup lang="ts">
import { computed, ref, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AssetRow } from '@/api/admin/upstreamAssets'
import { ops, type Plan, type Entry } from '@/api/operations'
import { useStepUp, StepUpCancelledError } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
defineProps<{ groups: AssetRow[] }>()
const { locale } = useI18n(),
  zh = computed(() => locale.value.startsWith('zh')),
  proof = useStepUp()
const form = reactive({ group_id: 0, user_id: 0, model: '', rate: '', reason: '', from: '', to: '' })
const busy = ref(false),
  plan = ref<Plan>(),
  error = ref(''),
  entries = ref<Entry[]>([])
const valid = computed(
  () =>
    form.group_id &&
    form.model &&
    form.from &&
    form.to &&
    form.from < form.to &&
    form.reason &&
    /^\d+(\.\d{1,8})?$/.test(form.rate) &&
    Number.isInteger(form.user_id) &&
    form.user_id >= 0
)
watch(form, () => {
  plan.value = undefined
  error.value = ''
})
async function load() {
  try {
    entries.value = (await ops.entries(true)).data
  } catch {
    error.value = zh.value ? '读取记录失败' : 'Could not load entries'
  }
}
async function adjust(apply: boolean) {
  if (busy.value || !valid.value) return
  if (
    apply &&
    (!plan.value || !confirm((zh.value ? '确认向用户退回 $' : 'Credit $') + plan.value.total + ' ?'))
  )
    return
  busy.value = true
  error.value = ''
  const payload = {
    ...form,
    from: new Date(form.from).toISOString(),
    to: new Date(form.to).toISOString(),
    preview: plan.value?.preview
  }
  try {
    const send = () => ops.adjust(apply, payload)
    plan.value = (await (apply ? proof.run(send) : send())).data
    if (apply) await load()
  } catch (e) {
    if (!(e instanceof StepUpCancelledError)) {
      plan.value = undefined
      error.value = (e as Error).message || (zh.value ? '请重新预览' : 'Preview again')
    }
  } finally {
    busy.value = false
  }
}
</script>
