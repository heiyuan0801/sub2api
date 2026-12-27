<template>
  <section
    id="api-example"
    class="mx-auto w-full min-w-0 scroll-mt-24 text-left"
    :aria-label="copy.title"
  >
    <Tabs
      v-model="activeTab"
      class="gap-0 overflow-clip rounded-2xl border border-[#253756] bg-[#0d172a] text-zinc-100 shadow-[0_18px_48px_-22px_rgba(11,42,100,0.4)]"
    >
      <!-- macOS Window Chrome & Interactive Tabs -->
      <div class="flex items-center justify-between gap-2 border-b border-[#253756] bg-[#121f36] px-2 py-3 sm:px-4">
        <div class="flex min-w-0 items-center gap-3.5">
          <span class="hidden shrink-0 items-center gap-1.5 sm:flex" aria-hidden="true">
            <span class="h-2.5 w-2.5 rounded-full bg-[#ff5f56]/90" />
            <span class="h-2.5 w-2.5 rounded-full bg-[#ffbd2e]/90" />
            <span class="h-2.5 w-2.5 rounded-full bg-[#27c93f]/90" />
          </span>

          <TabsList :aria-label="copy.title" class="h-auto min-w-0 justify-start gap-1 overflow-x-auto rounded-none bg-transparent p-0 ring-0">
            <TabsTrigger
              v-for="tab in tabs"
              :key="tab.id"
              :value="tab.id"
              class="shrink-0 rounded-md px-1.5 py-2 text-xs ring-0 focus-visible:-outline-offset-2 focus-visible:outline-white sm:px-2.5"
              :class="activeTab === tab.id ? 'bg-white/10 text-white' : 'text-slate-300 hover:bg-white/5 hover:text-white'"
            >
              {{ tab.label }}
            </TabsTrigger>
          </TabsList>
        </div>

        <div class="flex shrink-0 items-center gap-2">
          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-md border border-white/10 bg-white/[0.04] px-2 text-[11px] font-medium text-zinc-300 transition-colors hover:border-white/20 hover:bg-white/10 hover:text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            :aria-label="copied ? copy.copied : copy.copySnippet"
            @click="copyToClipboard(currentTab.code)"
          >
            <UIcon v-if="copied" name="i-kubai-check" class="size-3 text-emerald-400" aria-hidden="true" />
            <UIcon v-else name="i-kubai-copy" class="size-3" aria-hidden="true" />
            <span class="hidden sm:inline">{{ copied ? copy.copied : copy.copySnippet }}</span>
          </button>
        </div>
      </div>

      <!-- Syntax-Colored Code Area -->
      <TabsContent
        v-for="tab in tabs"
        :key="tab.id"
        :value="tab.id"
        class="min-h-[215px] min-w-0 bg-[#0d172a] px-3 py-5 sm:px-6 sm:py-6"
      >
        <pre
          class="m-0 font-mono text-[12.5px] leading-[1.75] text-zinc-200 sm:text-[13px]"
          :aria-label="currentTab.filename"
        ><code><span
          v-for="(line, index) in currentLines"
          :key="`${activeTab}-${index}`"
          class="flex gap-3 sm:gap-5"
        ><span class="w-5 shrink-0 select-none text-right text-slate-400" aria-hidden="true">{{ index + 1 }}</span><span class="min-w-0 whitespace-pre-wrap [overflow-wrap:anywhere]" :class="lineClass(line)">{{ line || ' ' }}</span></span></code></pre>
      </TabsContent>

      <!-- Live Gateway Metrics Footer Strip -->
      <div class="flex min-h-[54px] flex-col justify-between gap-4 border-t border-[#253756] bg-[#121f36] px-4 py-3.5 sm:flex-row sm:items-center sm:px-6 sm:flex-wrap">
        <dl
          v-if="stats && stats.length"
          class="grid min-h-[24px] grid-cols-2 gap-x-6 gap-y-2 sm:flex sm:flex-wrap sm:items-center sm:gap-x-5"
        >
          <div
            v-for="stat in stats"
            :key="stat.label"
            class="flex items-baseline gap-2"
          >
            <dd class="font-mono text-sm font-semibold tabular-nums text-white">
              {{ stat.value.toLocaleString(locale) }}
            </dd>
            <dt class="text-[11px] font-medium text-zinc-300">
              {{ stat.label }}
            </dt>
          </div>
        </dl>

        <div v-else class="flex min-h-[24px] flex-wrap items-center gap-2 font-mono text-[11px] text-zinc-300">
          <span class="inline-flex items-center gap-1.5 text-emerald-400">
            <span class="h-1.5 w-1.5 rounded-full bg-emerald-400" aria-hidden="true" />
            {{ copy.liveCatalog }}
          </span>
          <span class="text-zinc-500" aria-hidden="true">·</span>
          <span>{{ copy.protocolsReady }}</span>
        </div>

        <div class="flex shrink-0 flex-wrap items-center gap-3 text-xs font-medium">
          <RouterLink
            v-if="showModelPlaza"
            :to="localizedPublicPath('/model-plaza', locale)"
            class="inline-flex items-center gap-1 text-zinc-300 transition-colors hover:text-white"
          >
            <span>{{ copy.exploreCatalog }}</span>
            <UIcon name="i-kubai-arrow-right" class="size-3.5" aria-hidden="true" />
          </RouterLink>
          <RouterLink
            to="/playground"
            class="inline-flex items-center gap-1 rounded-full border border-white/12 bg-white/[0.04] px-3 py-1 text-zinc-200 transition-colors hover:border-white/24 hover:bg-white/10 hover:text-white"
          >
            <UIcon name="i-kubai-terminal" class="size-3" aria-hidden="true" />
            <span>{{ copy.openPlayground }}</span>
          </RouterLink>
        </div>
      </div>
    </Tabs>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useClipboard } from '@/composables/useClipboard'
import { isLocaleCode, localizedPublicPath } from '@/i18n/localeConfig'
import { gatewayTerminalCopy } from './gatewayTerminalCopy'

interface StatItem {
  label: string
  value: number
}

const props = withDefaults(defineProps<{
  gatewayRoot?: string
  featuredModel?: string
  claudeModel?: string
  showModelPlaza?: boolean
  stats?: readonly StatItem[]
}>(), {
  gatewayRoot: '',
  featuredModel: '',
  showModelPlaza: true,
  stats: () => [],
})

const { locale } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const copy = computed(() => gatewayTerminalCopy[isLocaleCode(locale.value) ? locale.value : 'en'])

const resolvedRoot = computed(() => {
  const raw = props.gatewayRoot?.trim() || (typeof window !== 'undefined' ? window.location.origin : 'https://api.example.com')
  try {
    const url = new URL(raw)
    if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password || !/^[a-zA-Z0-9_./:-]+$/.test(raw)) return window.location.origin
  } catch {
    return window.location.origin
  }
  return raw.replace(/\/+$/, '').replace(/\/v1$/, '')
})

// Keep pasted snippets literal even when a provider supplies a custom model ID.
const sampleModel = computed(() => {
  const model = props.featuredModel?.trim()
  return model && /^[a-zA-Z0-9_./:-]+$/.test(model) ? model : 'MODEL_ID'
})

type TabId = 'claude-code' | 'curl' | 'python' | 'typescript'
const activeTab = ref<TabId>('curl')
const sampleClaude = computed(() => {
  const model = props.claudeModel?.trim()
  return model && /^claude-[A-Za-z0-9_./:-]+$/i.test(model) ? model : 'CLAUDE_MODEL_ID'
})

const tabs = computed(() => [
  {
    id: 'curl' as const,
    label: 'cURL',
    filename: 'request.sh',
    code: [
      `curl ${resolvedRoot.value}/v1/chat/completions \\`,
      `  -H "Authorization: Bearer sk-your-api-key" \\`,
      `  -H "Content-Type: application/json" \\`,
      `  -d '{`,
      `    "model": "${sampleModel.value}",`,
      `    "messages": [`,
      `      { "role": "user", "content": "Hello" }`,
      `    ]`,
      `  }'`,
    ].join('\n'),
  },
  {
    id: 'python' as const,
    label: 'Python',
    filename: 'app.py',
    code: [
      `from openai import OpenAI`,
      '',
      `client = OpenAI(`,
      `    base_url="${resolvedRoot.value}/v1",`,
      `    api_key="sk-your-api-key",`,
      `)`,
      '',
      `response = client.chat.completions.create(`,
      `    model="${sampleModel.value}",`,
      `    messages=[{"role": "user", "content": "Hello"}],`,
      `)`,
      `print(response.choices[0].message.content)`,
    ].join('\n'),
  },
  {
    id: 'typescript' as const,
    label: 'TypeScript',
    filename: 'app.ts',
    code: [
      `import OpenAI from "openai";`,
      '',
      `const client = new OpenAI({`,
      `  baseURL: "${resolvedRoot.value}/v1",`,
      `  apiKey: process.env.SUB2API_API_KEY,`,
      `});`,
      '',
      `const response = await client.chat.completions.create({`,
      `  model: "${sampleModel.value}",`,
      `  messages: [{ role: "user", content: "Hello" }],`,
      `});`,
      `console.log(response.choices[0]?.message.content);`,
    ].join('\n'),
  },
  {
    id: 'claude-code' as const,
    label: 'Claude Code',
    filename: 'claude-code.sh',
    code: [
      `export ANTHROPIC_BASE_URL="${resolvedRoot.value}"`,
      `export ANTHROPIC_AUTH_TOKEN="sk-your-api-key"`,
      '',
      `claude --model ${sampleClaude.value}`,
    ].join('\n'),
  },
])

const currentTab = computed(() => tabs.value.find(tab => tab.id === activeTab.value) ?? tabs.value[0])
const currentLines = computed(() => currentTab.value.code.split('\n'))

function lineClass(line: string): string {
  const trimmed = line.trimStart()
  if (trimmed.startsWith('#')) return 'text-slate-300'
  if (/^(export|import|from|const|curl|claude)\b/.test(trimmed)) return 'text-sky-300'
  if (trimmed.includes('http://') || trimmed.includes('https://')) return 'text-emerald-300'
  if (trimmed.includes('"') || trimmed.includes("'")) return 'text-amber-200/90'
  return 'text-zinc-200'
}
</script>
