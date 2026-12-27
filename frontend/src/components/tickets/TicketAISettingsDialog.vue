<template>
  <UButton color="neutral" variant="outline" class="min-w-fit flex-1" :data-testid="routing ? 'ticket-routing-settings' : 'ticket-ai-settings'" @click="open">
    <template #leading><component :is="routing ? Workflow : Bot" :size="16" aria-hidden="true" /></template>
    {{ t(routing ? 'tickets.routing.settings' : 'tickets.ai.settings') }}
  </UButton>
  <BaseDialog
    :show="visible"
    :title="t(routing ? 'tickets.routing.settings' : 'tickets.ai.settings')"
    :show-close-button="!busy"
    :close-on-escape="!busy"
    :close-on-click-outside="!busy"
    @close="close"
  >
    <div v-if="loading" class="flex justify-center p-6"><UIcon name="i-kubai-loader-circle" class="size-5 animate-spin" role="status" :aria-label="t('common.loading')" /></div>
    <UAlert variant="subtle" v-else-if="loadFailed" color="error"><template #description>{{ t('tickets.ai.loadFailed') }}</template></UAlert>
    <form v-else class="space-y-4" data-testid="ticket-ai-form" @submit.prevent="run('save')">
      <div class="rounded-lg border border-[var(--ui-border)] bg-[var(--ui-bg-muted)] p-3">
        <div class="flex items-center justify-between gap-3">
          <span id="ticket-ai-enable-label" class="font-medium">{{ t(routing ? 'tickets.routing.enabled' : 'tickets.ai.enabled') }}</span>
          <USwitch
            v-model="form.enabled"
            aria-labelledby="ticket-ai-enable-label"
            data-testid="ticket-ai-enable"
            :disabled="busy"
          />
        </div>
        <p class="mt-1.5 text-xs leading-relaxed text-muted-foreground">{{ t(routing ? 'tickets.routing.about' : 'tickets.ai.about') }}</p>
      </div>
      <div class="space-y-1.5">
        <label class="block font-medium" for="ticket-ai-url">{{ t(routing ? 'tickets.routing.baseUrl' : 'tickets.ai.baseUrl') }}</label>
        <UInput class="w-full"
          v-model="form.base_url"
          v-bind="{ id: 'ticket-ai-url' }"
          :placeholder="routing ? 'https://app.vllm-sr.ai/v1' : 'https://api.openai.com/v1'"
          :disabled="busy || routing"
        />
        <p class="text-xs text-muted-foreground">{{ t(routing ? 'tickets.routing.urlHint' : 'tickets.ai.urlHint') }}</p>
      </div>
      <div class="space-y-1.5">
        <label class="block font-medium" for="ticket-ai-model">{{ t('tickets.ai.model') }}</label>
        <UInput class="w-full"
          v-model="form.model"
          v-bind="{ id: 'ticket-ai-model' }"
          :placeholder="routing ? 'vllm-sr/mobius-1' : 'gpt-4.1-mini'"
          :disabled="busy"
        />
      </div>
      <div class="space-y-1.5">
        <div class="flex items-center justify-between gap-2">
          <label class="font-medium" for="ticket-ai-key">API Key</label>
          <UButton
            v-if="form.has_api_key"
            color="neutral" variant="ghost"
            size="xs"
            :disabled="busy"
            @click="toggleClear"
          >
            {{ t(clearKey ? 'tickets.ai.undo' : 'tickets.ai.remove') }}
          </UButton>
        </div>
        <UInput class="w-full"
          v-model="key"
          type="password"
          v-bind="{ id: 'ticket-ai-key', autocomplete: 'new-password' }"
          :placeholder="keyHint"
          :disabled="busy || clearKey"
        />
      </div>
      <UAlert variant="subtle" v-if="error" color="error" data-testid="ticket-ai-error"><template #description>{{ error }}</template></UAlert>
      <UAlert variant="subtle" v-else-if="tested" color="success" data-testid="ticket-ai-tested"><template #description>{{ testMessage }}</template></UAlert>
      <div class="flex flex-wrap items-center gap-2">
        <UButton color="neutral" variant="outline"
          class="mr-auto"
          :loading="action === 'test'"
          :disabled="busy"
          data-testid="ticket-ai-test"
          @click="run('test')"
        >{{ t('tickets.ai.test') }}</UButton>
        <UButton color="neutral" variant="outline" :disabled="busy" @click="close">{{ t('common.cancel') }}</UButton>
        <UButton
          color="primary"
          type="submit"
          :loading="action === 'save'"
          :disabled="busy"
          data-testid="ticket-ai-save"
        >{{ t('common.save') }}</UButton>
      </div>
    </form>
  </BaseDialog>
</template>

<script setup lang="ts">
import BaseDialog from '@/components/common/BaseDialog.vue'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Bot, Workflow } from '@/components/icons/siteGlyphs'
import { adminTicketsAPI, type TicketAISettings, type TicketAIInput } from '@/api/supportTickets'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ routing?: boolean }>()
const { t } = useI18n()
const app = useAppStore()
const form = reactive<TicketAISettings>({ enabled: false, model: '', base_url: '', has_api_key: false })
const visible = ref(false)
const loading = ref(false)
const loadFailed = ref(false)
const key = ref('')
const clearKey = ref(false)
const savedBase = ref('')
const action = ref<'test' | 'save' | ''>('')
const busy = computed(() => !!action.value)
const error = ref('')
const tested = ref(false)
const testMessage = ref('')
let session = 0

const canKeep = computed(() => form.has_api_key && !clearKey.value &&
  form.base_url.trim().replace(/\/+$/, '') === savedBase.value)
const keyHint = computed(() => t(clearKey.value ? 'tickets.ai.removing'
  : canKeep.value ? 'tickets.ai.keep' : 'tickets.ai.enterKey'))

watch([form, key, clearKey], () => {
  tested.value = false
  error.value = ''
})

function toggleClear() {
  clearKey.value = !clearKey.value
  key.value = ''
}

function close() {
  if (busy.value) return
  session++
  visible.value = false
  key.value = ''
}

async function open() {
  const id = ++session
  visible.value = true
  loading.value = true
  loadFailed.value = clearKey.value = tested.value = false
  key.value = error.value = ''
  try {
    const settings = await (props.routing ? adminTicketsAPI.routingSettings() : adminTicketsAPI.aiSettings())
    if (id !== session) return
    Object.assign(form, settings)
    savedBase.value = settings.base_url
  } catch {
    if (id === session) loadFailed.value = true
  } finally {
    if (id === session) loading.value = false
  }
}

async function run(mode: 'test' | 'save') {
  if (busy.value || loading.value || loadFailed.value) return
  const payload: TicketAIInput = {
    enabled: form.enabled,
    base_url: form.base_url.trim(),
    model: form.model.trim(),
  }
  if (clearKey.value) payload.api_key = ''
  else if (key.value.trim()) payload.api_key = key.value.trim()
  if (!payload.model || !payload.base_url.startsWith('https://') ||
      ((mode === 'test' || form.enabled) && !payload.api_key && !canKeep.value)) {
    error.value = t('tickets.ai.invalid')
    return
  }
  action.value = mode
  tested.value = false
  error.value = ''
  try {
    if (mode === 'test') {
      if (props.routing) {
        const result = await adminTicketsAPI.testRouting(payload)
        const confidence = result.confidence == null ? '' : t('tickets.routing.confidence', {
          value: (result.confidence * 100).toFixed(2),
        })
        testMessage.value = t('tickets.routing.tested', {
          team: t('tickets.routing.' + result.choice), confidence,
        })
      } else {
        await adminTicketsAPI.testAI(payload)
        testMessage.value = t('tickets.ai.tested')
      }
      tested.value = true
    } else {
      if (props.routing) await adminTicketsAPI.saveRouting(payload)
      else await adminTicketsAPI.saveAI(payload)
      app.showSuccess(t(props.routing ? 'tickets.routing.saved' : 'tickets.ai.saved'))
      visible.value = false
      key.value = ''
    }
  } catch {
    const failure = props.routing ? 'tickets.routing.testFailed' : 'tickets.ai.testFailed'
    error.value = t(mode === 'test' ? failure : 'tickets.ai.saveFailed')
  } finally {
    action.value = ''
  }
}
</script>
