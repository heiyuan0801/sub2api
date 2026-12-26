<template>
  <details class="rounded-xl border bg-card text-sm">
    <summary class="cursor-pointer px-4 py-3 font-medium">
      {{ zh ? '接入向导 · 客户端与 API 示例' : 'Connect a client · API examples' }}
    </summary>
    <div class="space-y-3 border-t p-4">
      <div class="flex flex-wrap items-end gap-3">
        <label
          >{{ zh ? '选择当前页的 Key' : 'Key on this page'
          }}<select v-model="id" class="input mt-1 block max-w-60">
            <option :value="0" disabled>{{ zh ? '请选择' : 'Select' }}</option>
            <option v-for="k in available" :key="k.id" :value="k.id">{{ k.name }} · #{{ k.id }}</option>
          </select></label
        >
        <button class="btn btn-secondary" :disabled="!key" @click="key && emit('magpie', key)">Magpie</button>
        <button
          v-if="!settings?.hide_ccs_import_button"
          class="btn btn-secondary"
          :disabled="!key"
          @click="key && emit('cc', key)"
        >
          CC Switch
        </button>
        <button class="btn btn-secondary" :disabled="!key" @click="key && emit('use', key)">
          {{ zh ? '其他客户端' : 'Other clients' }}
        </button>
      </div>
      <div class="flex flex-wrap items-end gap-3">
        <label
          >{{ zh ? '模型名称' : 'Model ID'
          }}<input class="input mt-1 block" v-model="model" placeholder="MODEL_ID"
        /></label>
        <select class="input w-auto" aria-label="API" v-model="api">
          <option value="chat/completions">Chat Completions</option>
          <option value="responses">Responses</option>
          <option value="messages">Claude Messages</option>
        </select>
        <button class="btn btn-secondary" @click="copyToClipboard(base)">Base URL</button>
        <button class="btn btn-primary" @click="copyToClipboard(example)">
          {{ zh ? '复制示例' : 'Copy example' }}
        </button>
      </div>
      <pre class="overflow-auto rounded-lg bg-muted p-3 text-xs leading-5">{{ example }}</pre>
      <p class="text-xs text-muted-foreground">
        {{
          zh
            ? '在终端预先设置 SUB2API_KEY。示例中不会包含你的密钥，请使用所选分组支持的模型和协议。'
            : 'Set SUB2API_KEY locally. Examples omit your secret. Choose a supported model and protocol.'
        }}
      </p>
    </div>
  </details>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import type { ApiKey, PublicSettings } from '@/types'
const props = defineProps<{ keys: ApiKey[]; settings: PublicSettings | null }>()
const emit = defineEmits<{ magpie: [key: ApiKey]; cc: [key: ApiKey]; use: [key: ApiKey] }>()
const { locale } = useI18n(),
  zh = computed(() => locale?.value?.startsWith('zh') ?? true)
const { copyToClipboard } = useClipboard()
const available = computed(() => props.keys.filter((k) => k.status === 'active'))
const id = ref(0),
  api = ref('chat/completions'),
  model = ref('')
const key = computed(() => available.value.find((k) => k.id === id.value))
const base = computed(
  () => (props.settings?.api_base_url || location.origin).replace(/\/+$/, '').replace(/\/v1$/, '') + '/v1'
)
function quote(s: string) {
  return "'" + s.replace(/'/g, "'\"'\"'") + "'"
}
const example = computed(() => {
  const payload = {
    model: model.value.trim() || 'MODEL_ID',
    ...(api.value === 'responses'
      ? { input: 'Hello' }
      : { messages: [{ role: 'user', content: 'Hello' }], max_tokens: 64 })
  }
  return [
    'curl ' + quote(base.value + '/' + api.value),
    '-H "Authorization: Bearer $SUB2API_KEY"',
    "-H 'Content-Type: application/json'",
    ...(api.value === 'messages' ? ["-H 'anthropic-version: 2023-06-01'"] : []),
    '-d ' + quote(JSON.stringify(payload))
  ].join(' ' + String.fromCharCode(92, 10) + '  ')
})
</script>
