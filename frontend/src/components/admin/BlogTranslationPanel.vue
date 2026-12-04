<template>
  <section class="space-y-3 rounded-xl border border-[var(--app-border-subtle)] p-3.5" aria-labelledby="blog-translation-title">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h3 id="blog-translation-title" class="text-sm font-semibold text-[var(--app-text-primary)]">
          {{ t('blog.translation.title') }}
        </h3>
        <p class="mt-1 max-w-3xl text-xs leading-relaxed text-[var(--app-text-muted)]">
          {{ t('blog.translation.hint') }}
        </p>
      </div>
      <AButton
        html-type="button"
        type="primary"
        size="small"
        :loading="queueing"
        :disabled="disabled || targets.length === 0"
        data-testid="blog-queue-translations"
        @click="$emit('queue', targets)"
      >
        {{ t('blog.translation.queue') }}
      </AButton>
    </div>

    <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
      <label for="blog-source-language" class="text-xs font-medium text-[var(--app-text-secondary)]">
        {{ t('blog.translation.source') }}
      </label>
      <ASelect
        id="blog-source-language"
        :model-value="sourceLocale"
        :options="sourceOptions"
        :disabled="disabled"
        class="!w-40"
        size="small"
        @update:model-value="setSource"
      />
      <AButton html-type="button" type="text" size="mini" :disabled="disabled" @click="toggleAll">
        {{ t(allSelected ? 'blog.translation.selectNone' : 'blog.translation.selectAll') }}
      </AButton>
    </div>

    <div class="grid gap-2 sm:grid-cols-2 xl:grid-cols-4" aria-live="polite">
      <div
        v-for="language in languages"
        :key="language.code"
        class="min-w-0 rounded-md bg-[var(--app-surface-subtle)] px-2.5 py-1.5"
        :data-testid="'blog-translation-' + language.code"
      >
        <div class="flex flex-wrap items-center justify-between gap-x-1 gap-y-0.5">
          <ACheckbox
            :model-value="selected.includes(language.code)"
            :disabled="disabled"
            @change="toggleTarget(language.code)"
          >
            <span :lang="language.tag" class="text-xs">{{ language.name }}</span>
          </ACheckbox>
          <span
            class="text-[11px] text-[var(--app-text-muted)]"
            :class="{'!text-red-600 dark:!text-red-400': statuses.get(language.code)?.state === 'failed'}"
          >
            {{ statusLabel(language.code) }}
          </span>
        </div>
        <RouterLink
          v-if="statuses.get(language.code)?.published_slug"
          :to="localizedPublicPath('/blog/' + statuses.get(language.code)?.published_slug, language.code)"
          target="_blank"
          class="block w-fit max-w-full truncate text-xs font-medium text-[rgb(var(--primary-6))] hover:underline"
        >
          {{ t('blog.translation.open') }}
        </RouterLink>
        <p
          v-else-if="statuses.get(language.code)?.state === 'ready'"
          class="truncate font-mono text-[11px] text-[var(--app-text-muted)]"
          :title="statuses.get(language.code)?.title"
        >
          /blog/{{ statuses.get(language.code)?.slug }}
        </p>
      </div>
    </div>

    <p v-if="loadFailed" class="text-xs text-red-600 dark:text-red-400">
      {{ t('blog.translation.statusFailed') }}
      <AButton html-type="button" type="text" size="mini" @click="refresh++">{{ t('blog.retry') }}</AButton>
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AButton from '@arco-design/web-vue/es/button'
import ACheckbox from '@arco-design/web-vue/es/checkbox'
import '@arco-design/web-vue/es/checkbox/style/css.js'
import ASelect from '@arco-design/web-vue/es/select'
import '@arco-design/web-vue/es/select/style/css.js'
import { blogAPI, type BlogTranslation } from '@/api/blog'
import { availableLocales, isLocaleCode, localizedPublicPath, type LocaleCode } from '@/i18n/localeConfig'

const props = defineProps<{
  postId: number
  revision: number
  sourceLocale: LocaleCode
  refreshKey: number
  queueing: boolean
  disabled: boolean
}>()
const emit = defineEmits<{
  'update:sourceLocale': [locale: LocaleCode]
  queue: [locales: LocaleCode[]]
}>()

const { t } = useI18n()
const sourceOptions = availableLocales.map(language => ({ label: language.name, value: language.code }))
const languages = computed(() => availableLocales.filter(language => language.code !== props.sourceLocale))
const selected = ref<LocaleCode[]>(availableLocales.map(language => language.code))
const targets = computed(() => languages.value.map(language => language.code).filter(code => selected.value.includes(code)))
const allSelected = computed(() => targets.value.length === languages.value.length)

const items = ref<BlogTranslation[]>([])
const statuses = computed(() => new Map(items.value.map(job => [job.locale, job])))
const refresh = ref(0)
const loadFailed = ref(false)

function setSource(value: unknown) {
  if (isLocaleCode(value)) emit('update:sourceLocale', value)
}

function toggleAll() {
  selected.value = allSelected.value ? [] : availableLocales.map(language => language.code)
}

function toggleTarget(code: LocaleCode) {
  selected.value = selected.value.includes(code)
    ? selected.value.filter(value => value !== code)
    : [...selected.value, code]
}

function statusLabel(code: LocaleCode) {
  const entry = statuses.value.get(code)
  if (!entry) return t('blog.translation.missing')
  if (entry.state === 'queued' && entry.last_error) return t('blog.translation.retrying')
  if (entry.state === 'ready' && entry.current_is_live) return t('blog.translation.live')
  return t('blog.translation.' + entry.state)
}

watch(
  [() => props.postId, () => props.revision, () => props.refreshKey, refresh],
  ([id], previous, cleanup) => {
    if (id !== previous?.[0]) items.value = []
    loadFailed.value = false
    if (id <= 0) return

    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })

    async function load() {
      try {
        const latest = await blogAPI.translations(id, controller.signal)
        if (controller.signal.aborted) return
        items.value = latest
        loadFailed.value = false
      } catch {
        if (controller.signal.aborted) return
        loadFailed.value = true
      }
      if (items.value.some(job => job.state === 'queued' || job.state === 'running')) {
        timer = setTimeout(load, 4000)
      }
    }

    void load()
  },
  { immediate: true },
)
</script>
