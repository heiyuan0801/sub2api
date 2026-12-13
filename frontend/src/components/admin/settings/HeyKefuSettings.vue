<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'

const { t } = useI18n()
defineProps<{
  secretConfigured: boolean
  encryptionReady: boolean
  error: string
}>()
const enabled = defineModel<boolean>('enabled', { required: true })
const widgetKey = defineModel<string>('widgetKey', { required: true })
const identifyEnabled = defineModel<boolean>('identifyEnabled', { required: true })
const secret = defineModel<string>('secret', { required: true })
const clearSecret = defineModel<boolean>('clearSecret', { required: true })

// Parse text only. Never create DOM nodes for pasted HTML or accept a custom script URL.
function extractWidgetKey(input: string): string | undefined {
  const script = /^<script(\s+[^<>]+)>\s*<\/script>$/i.exec(input)
  if (!script) return
  const attributes = new Map<string, string>()
  let rest = script[1].trim()
  while (rest) {
    const attr = /^(src|data-key|async)(?:\s*=\s*(["'])([^"'<>]*)\2)?(?:\s+|$)/i.exec(rest)
    if (!attr) return
    const name = attr[1].toLowerCase()
    const value = attr[3] || ''
    if (attributes.has(name) || (name === 'async' && value && value !== 'async')) return
    attributes.set(name, value)
    rest = rest.slice(attr[0].length)
  }
  if (attributes.get('src') !== 'https://heykefu.com/widget/v1.js') return
  const key = attributes.get('data-key')
  if (key && /^wk_[a-zA-Z0-9_-]{8,96}$/.test(key)) return key
}

function onWidgetInput(event: Event) {
  const field = event.target as HTMLTextAreaElement
  const key = extractWidgetKey(field.value.trim())
  if (key) field.value = key
  widgetKey.value = field.value
}

function onClearSecret(event: Event) {
  const checked = (event.target as HTMLInputElement).checked
  clearSecret.value = checked
  if (checked) {
    identifyEnabled.value = false
    secret.value = ''
  }
}
</script>

<template>
  <section class="card" aria-labelledby="heykefu-title" data-testid="heykefu-card">
    <div class="flex items-center justify-between gap-4 border-b border-gray-100 px-6 py-4 dark:border-dark-700">
      <div>
        <h2 id="heykefu-title" class="text-lg font-semibold text-gray-900 dark:text-white">
          {{ t('admin.settings.heykefu.title') }}
        </h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.heykefu.description') }}
        </p>
      </div>
      <Toggle v-model="enabled" aria-labelledby="heykefu-title" data-testid="heykefu-enabled" />
    </div>
    <div class="space-y-5 p-6">
      <div>
        <label for="heykefu-widget" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.settings.heykefu.widgetKey') }}
        </label>
        <textarea
          id="heykefu-widget" :value="widgetKey" rows="2" class="input font-mono text-sm"
          spellcheck="false" autocomplete="off" autocapitalize="none" aria-describedby="heykefu-hint"
          :placeholder="t('admin.settings.heykefu.placeholder')" @input="onWidgetInput"
        ></textarea>
        <p id="heykefu-hint" class="mt-1.5 break-words text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.settings.heykefu.widgetHint') }}
        </p>
      </div>
      <div class="flex items-center justify-between gap-4 border-t border-gray-100 pt-5 dark:border-dark-700">
        <div>
          <h3 id="heykefu-identify" class="text-sm font-medium text-gray-900 dark:text-white">
            {{ t('admin.settings.heykefu.identify') }}
          </h3>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.heykefu.privacy') }}
          </p>
          <p v-if="!encryptionReady" class="mt-2 break-words text-xs text-amber-600 dark:text-amber-400">
            {{ t('admin.settings.heykefu.encryptionRequired') }}
          </p>
        </div>
        <Toggle
          v-model="identifyEnabled" aria-labelledby="heykefu-identify" data-testid="heykefu-identify"
          :disabled="clearSecret || (!encryptionReady && !identifyEnabled)"
        />
      </div>
      <div v-if="identifyEnabled || secretConfigured || secret">
        <label for="heykefu-secret" class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
          {{ t('admin.settings.heykefu.secret') }}
        </label>
        <input
          id="heykefu-secret" v-model="secret" type="password" autocomplete="new-password"
          class="input font-mono text-sm" :disabled="clearSecret || !encryptionReady"
          :placeholder="secretConfigured ? t('admin.settings.heykefu.keepSecret') : t('admin.settings.heykefu.enterSecret')"
        />
        <label v-if="secretConfigured" class="mt-3 flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input id="heykefu-clear" type="checkbox" :checked="clearSecret" @change="onClearSecret" />
          {{ t('admin.settings.heykefu.clearSecret') }}
        </label>
      </div>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">
        {{ error }}
      </p>
    </div>
  </section>
</template>
