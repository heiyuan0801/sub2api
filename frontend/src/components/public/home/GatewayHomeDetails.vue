<template>
  <section v-if="showModels || showMonitor" class="network-band gateway-band">
    <div class="detail-shell">
      <div class="network-grid">
        <div v-if="showModels" id="routing" class="network-item">
          <Network :size="25" aria-hidden="true" />
          <h2>{{ copy.routingTitle }}</h2>
          <p>{{ copy.routingDescription }}</p>
          <dl v-if="providers.length" class="routing-stats">
            <div><dt>{{ t('publicSite.market.availableModels') }}</dt><dd>{{ n(modelCount) }}</dd></div>
            <div><dt>{{ t('publicSite.market.providers') }}</dt><dd>{{ n(providers.length) }}</dd></div>
            <div><dt>{{ t('publicSite.market.groups') }}</dt><dd>{{ n(groupCount) }}</dd></div>
          </dl>
          <RouterLink :to="marketPath" class="inline-link">{{ t('publicSite.market.explore') }} <ArrowRight :size="15" aria-hidden="true" /></RouterLink>
        </div>
        <div v-if="showMonitor" id="reliability" class="network-item">
          <Activity :size="25" aria-hidden="true" />
          <h2>{{ copy.reliabilityTitle }}</h2>
          <p>{{ copy.reliabilityDescription }}</p>
          <p>{{ copy.failoverDescription }}</p>
          <RouterLink to="/monitor" class="inline-link">{{ t('nav.channelStatus') }} <ArrowRight :size="15" aria-hidden="true" /></RouterLink>
        </div>
      </div>
      <ul v-if="showModels && providers.length" id="providers" class="provider-tiles" :aria-label="t('publicSite.market.providers')">
        <li v-for="provider in providers" :key="provider.name">
          <RouterLink :to="provider.path">
            <PlatformIcon :platform="(provider.name === 'claude' ? 'anthropic' : provider.name) as GroupPlatform" size="lg" aria-hidden="true" />
            {{ platformLabel(provider.name) }}
            <span>{{ t('publicSite.models.modelCount', { count: provider.count }) }}</span>
          </RouterLink>
        </li>
      </ul>
    </div>
  </section>

  <details class="detail-shell gateway-sdk gateway-band">
    <summary>
      <CodeXml :size="21" aria-hidden="true" />
      {{ t('publicHome.examples.protocolsLabel') }}
      <ChevronDown :size="18" aria-hidden="true" />
    </summary>
    <div class="sdk-layout">
      <div class="sdk-intro">
        <h2 id="gateway-sdk-title">{{ copy.sdkTitle }} <span>{{ copy.sdkSubtitle }}</span></h2>
        <p>{{ t('publicHome.quickstart.description') }}</p>
        <ul class="sdk-endpoints" :aria-label="t('publicHome.quickstart.apiEndpoint')">
          <li v-for="endpoint in apiEndpoints" :key="endpoint"><b>POST</b> <code>{{ endpoint }}</code></li>
        </ul>
        <dl class="sdk-summary">
          <div v-for="item in integrationNotes" :key="item.key">
            <div><dt>{{ t(item.title) }}</dt><dd>{{ t(item.description) }}</dd></div>
            <component :is="item.icon" :size="18" aria-hidden="true" />
          </div>
        </dl>
        <div class="detail-actions">
          <RouterLink to="/keys" class="detail-button detail-button-primary">
            {{ t('publicHome.quickstart.createKey.title') }} <ArrowRight :size="15" aria-hidden="true" />
          </RouterLink>
          <RouterLink v-if="showModels" :to="marketPath" class="detail-button">{{ t('publicSite.market.heading') }}</RouterLink>
        </div>
      </div>

      <Tabs id="protocol-examples" v-model="sdkTab" class="sdk-panel">
        <TabsList class="sdk-categories" :aria-label="t('publicHome.examples.protocolsLabel')">
          <TabsTrigger value="api"><CodeXml :size="14" aria-hidden="true" /> API</TabsTrigger>
          <TabsTrigger value="agents"><Terminal :size="14" aria-hidden="true" /> {{ copy.agents }}</TabsTrigger>
          <TabsTrigger value="endpoint"><Link2 :size="14" aria-hidden="true" /> {{ t('publicHome.quickstart.apiEndpoint') }}</TabsTrigger>
        </TabsList>
        <TabsContent value="api" class="sdk-category-panel">
          <Tabs v-model="selectedExample">
            <TabsList class="code-tabs" :aria-label="t('publicHome.examples.protocolsLabel')">
              <TabsTrigger v-for="example in examples" :key="example.id" :value="example.id">
                {{ example.label }}
              </TabsTrigger>
            </TabsList>
            <TabsContent v-for="example in examples" :key="example.id" :value="example.id">
              <div class="code-frame">
                <div class="code-file"><span class="file-dots" aria-hidden="true"><i></i><i></i><i></i></span><span>{{ example.file }}</span></div>
                <pre :aria-label="t('publicHome.examples.requestLabel')" tabindex="0"><code><span v-for="(line, index) in example.code.split('\n')" :key="index" class="source-line"><span class="line-number" aria-hidden="true">{{ index + 1 }}</span><span class="source-text" :class="lineColor(line)">{{ line || ' ' }}</span></span></code></pre>
              </div>
            </TabsContent>
          </Tabs>
        </TabsContent>
        <TabsContent value="agents" class="sdk-category-panel">
          <div class="sdk-instructions">
            <h3>{{ copy.agents }}</h3>
            <p>{{ copy.agentsDescription }}</p>
            <dl>
              <div><dt>{{ t('publicHome.quickstart.apiEndpoint') }}</dt><dd><code>{{ gatewayRoot }}/v1</code></dd></div>
              <div><dt>API Key</dt><dd><code>YOUR_API_KEY</code></dd></div>
              <div><dt>{{ t('publicSite.modelDetail.modelId') }}</dt><dd><code>MODEL_ID</code></dd></div>
            </dl>
          </div>
        </TabsContent>
        <TabsContent value="endpoint" class="sdk-category-panel">
          <div class="sdk-instructions">
            <h3>{{ t('publicHome.quickstart.apiEndpoint') }}</h3>
            <p>{{ t('publicHome.quickstart.connectApp.description') }}</p>
            <dl>
              <div><dt>OpenAI</dt><dd><code>{{ gatewayRoot }}/v1</code></dd></div>
              <div><dt>Claude / Anthropic</dt><dd><code>{{ gatewayRoot }}</code></dd></div>
              <div><dt>Gemini</dt><dd><code>{{ gatewayRoot }}/v1beta</code></dd></div>
            </dl>
          </div>
        </TabsContent>
        <div class="code-actions">
          <button
            type="button"
            class="detail-button compact-button"
            :aria-label="sdkTab === 'api' ? t('publicHome.examples.copyRequest') : t('publicHome.quickstart.copyEndpoint')"
            @click="copyToClipboard(copyValue)"
          >
            <Check v-if="copied" :size="15" aria-hidden="true" /><Copy v-else :size="15" aria-hidden="true" />
            {{ t(copied ? 'publicHome.examples.copied' : 'publicHome.examples.copy') }}
          </button>
          <RouterLink :to="docsPath" class="detail-button compact-button">{{ t('publicSite.nav.apiDocs') }} <ArrowUpRight :size="15" aria-hidden="true" /></RouterLink>
        </div>
      </Tabs>
    </div>

  </details>

  <section id="faq" class="gateway-faq gateway-band" aria-labelledby="gateway-faq-title">
    <div class="detail-shell faq-layout">
      <div class="faq-intro">
        <h2 id="gateway-faq-title">{{ copy.faqTitle }}</h2>
        <p>{{ copy.faqDescription }}</p>
        <RouterLink :to="localizedPublicPath('/docs', locale)" class="inline-link">{{ t('docs.title') }} <ArrowUpRight :size="15" aria-hidden="true" /></RouterLink>
      </div>
      <div class="faq-rows">
        <details v-for="(item, index) in faqItems" :key="item.question" name="gateway-home-faq" :open="index === 0">
          <summary>{{ item.question }} <ChevronDown :size="18" aria-hidden="true" /></summary>
          <p>{{ item.answer }}</p>
          <RouterLink :to="item.path" class="inline-link">{{ item.link }} <ArrowUpRight :size="14" aria-hidden="true" /></RouterLink>
        </details>
      </div>
    </div>
  </section>

  <section id="get-started" class="gateway-start gateway-band" aria-labelledby="gateway-start-title">
    <div class="detail-shell start-layout">
      <div>
        <h2 id="gateway-start-title">{{ t('publicHome.getStarted.title', { siteName }) }}</h2>
        <p>{{ t('publicHome.getStarted.description') }}</p>
      </div>
      <div class="detail-actions">
        <RouterLink :to="startPath" class="detail-button detail-button-primary">
          {{ t(isAuthenticated ? 'publicHome.actions.dashboard' : 'publicHome.actions.getStarted') }} <ArrowRight :size="16" aria-hidden="true" />
        </RouterLink>
        <RouterLink :to="localizedPublicPath('/quickstart', locale)" class="detail-button">
          {{ t('publicSite.nav.quickStart') }}
        </RouterLink>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Activity, ArrowRight, ArrowUpRight, Check, ChevronDown, CircleDollarSign,
  CodeXml, Copy, KeyRound, Link2, Network, Terminal
} from '@/components/icons/siteGlyphs'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useClipboard } from '@/composables/useClipboard'
import { isLocaleCode, localizedPublicPath } from '@/i18n/localeConfig'
import type { GroupPlatform } from '@/types'
import { platformLabel } from '@/utils/platformColors'
import { gatewayDetailsCopy } from './gatewayDetailsCopy'

const props = defineProps<{
  siteName: string
  providers: readonly { name: string; count: number; path: string }[]
  modelCount: number
  groupCount: number
  showModels: boolean
  showMonitor: boolean
  gatewayRoot: string
  startPath: string
  isAuthenticated: boolean
  protocols: readonly { id: string; label: string }[]
  requestExamples: Readonly<Record<string, string>>
}>()

const { t, n, locale } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const copy = computed(() => gatewayDetailsCopy[isLocaleCode(locale.value) ? locale.value : 'en'])
const marketPath = computed(() => localizedPublicPath('/model-plaza', locale.value))
const docsPath = computed(() => localizedPublicPath('/docs/api', locale.value))

const apiEndpoints = ['/v1/chat/completions', '/v1/responses', '/v1/messages', '/v1/images/generations']
const integrationNotes = [
  { key: 'api', icon: CodeXml, title: 'publicHome.services.unifiedApi.title', description: 'publicHome.services.unifiedApi.description' },
  { key: 'pricing', icon: CircleDollarSign, title: 'publicHome.services.costs.title', description: 'publicHome.services.costs.description' },
  { key: 'key', icon: KeyRound, title: 'publicHome.services.keys.title', description: 'publicHome.services.keys.description' },
]
const sdkTab = ref('api')
const selectedExample = ref('sdk')
const sdkExample = computed(() => [
  'import OpenAI from "openai";',
  '',
  'const client = new OpenAI({',
  `  baseURL: ${JSON.stringify(props.gatewayRoot + '/v1')},`,
  '  apiKey: process.env.SUB2API_API_KEY,',
  '});',
  '',
  'const response = await client.chat.completions.create({',
  '  model: "MODEL_ID",',
  `  messages: [{ role: "user", content: ${JSON.stringify(t('publicHome.examples.prompt'))} }],`,
  '});',
  '',
  'console.log(response.choices[0]?.message.content);'
].join('\n'))
const examples = computed(() => [
  { id: 'sdk', label: 'OpenAI SDK', file: 'app.ts', code: sdkExample.value },
  ...props.protocols.map(protocol => ({
    ...protocol, file: `${protocol.id}.sh`, code: props.requestExamples[protocol.id] ?? '',
  }))
])
const copyValue = computed(() => sdkTab.value === 'api'
  ? examples.value.find(example => example.id === selectedExample.value)?.code ?? ''
  : `${props.gatewayRoot}/v1`
)

function lineColor(line: string) {
  const text = line.trimStart()
  if (text.startsWith('import') || text.startsWith('const') || text.startsWith('curl')) return 'code-keyword'
  if (text.includes('"')) return 'code-string'
  return ''
}

const faqItems = computed(() => [
  {
    question: copy.value.faqStart, answer: copy.value.answerStart,
    path: localizedPublicPath('/home#quick-start', locale.value), link: t('publicSite.nav.quickStart')
  },
  {
    question: copy.value.faqModels, answer: copy.value.answerModels,
    path: props.showModels ? marketPath.value : docsPath.value,
    link: t(props.showModels ? 'publicSite.market.heading' : 'publicSite.nav.apiDocs')
  },
  {
    question: copy.value.faqCosts, answer: copy.value.answerCosts,
    path: props.showModels ? marketPath.value : '/usage',
    link: t(props.showModels ? 'publicSite.market.heading' : 'publicHome.services.usage.title')
  },
  {
    question: copy.value.faqStatus, answer: copy.value.answerStatus,
    path: props.showMonitor ? '/monitor' : docsPath.value,
    link: t(props.showMonitor ? 'nav.channelStatus' : 'publicSite.nav.apiDocs')
  }
])
</script>

<style scoped>
.gateway-band {
  color: var(--gateway-ink);
  scroll-margin-top: 96px;
}
.gateway-band :is(a, button, summary, pre):focus-visible {
  outline: 2px solid var(--gateway-accent);
  outline-offset: 4px;
}
.detail-shell {
  width: min(calc(100% - 2 * var(--gateway-gutter, 32px)), var(--gateway-width, 1232px));
  margin-inline: auto;
}
.gateway-band h2 {
  font-family: var(--gateway-display, inherit);
  font-size: clamp(28px, 3.25vw, 44px);
  font-weight: 700;
  letter-spacing: -.045em;
  line-height: 1.1;
  text-wrap: balance;
}
.gateway-band h2 span { color: var(--gateway-muted); }
.sdk-intro > p, .gateway-start p, .faq-intro > p {
  max-width: 590px;
  margin-top: 18px;
  color: var(--gateway-muted);
  font-size: 16px;
  line-height: 1.65;
}
.detail-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}
.detail-button {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 8px;
  min-height: 40px;
  max-width: 100%;
  padding: 9px 16px;
  border: 1px solid var(--gateway-line);
  border-radius: 8px;
  background: var(--gateway-surface);
  color: var(--gateway-ink);
  font-size: 14px;
  font-weight: 600;
  line-height: 1.3;
  transition: background .16s ease, box-shadow .16s ease, color .16s ease;
}
.detail-button:hover { background: var(--gateway-soft); }
.detail-button svg { flex-shrink: 0; }
.detail-button-primary {
  border-color: transparent;
  border-radius: 9px;
  background: #195ff5;
  color: white;
  box-shadow: 0 6px 18px rgb(25 95 245 / 25%);
  padding-inline: 20px;
}
.detail-button-primary:hover { background: #104bd4; box-shadow: 0 8px 22px rgb(25 95 245 / 34%); }
.inline-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--gateway-ink);
  font-size: 14px;
  font-weight: 600;
  text-decoration: underline;
  text-decoration-color: transparent;
  text-underline-offset: 4px;
  transition: text-decoration-color .16s ease;
}
.inline-link:hover { text-decoration-color: currentColor; }


.network-band { padding-block: clamp(54px, 6vw, 84px); border-block-start: 1px solid var(--gateway-line); }
.network-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 400px), 1fr)); gap: clamp(32px, 6vw, 100px); }
.network-item { display: flex; flex-direction: column; align-items: start; scroll-margin-top: 100px; }
.network-item > svg { color: var(--gateway-accent); }
.network-item h2 { margin-block: 16px 12px; font-size: clamp(22px, 2.15vw, 32px); line-height: 1.3; }
.network-item p { font-size: 15px; color: var(--gateway-muted); line-height: 1.8; }
.network-item p + p { margin-top: 6px; }
.network-item .inline-link { margin-top: auto; padding-top: 18px; color: var(--gateway-accent); }
.routing-stats { display: flex; flex-wrap: wrap; gap: 12px 32px; margin-top: 18px; }
.routing-stats dt { font-size: 13px; color: var(--gateway-muted); }
.routing-stats dd { font-size: 23px; font-weight: 650; }
.provider-tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr)); gap: 10px; margin-block-start: 36px; }
.provider-tiles a {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 50px;
  padding: 12px;
  border: 1px solid var(--gateway-line);
  border-radius: 10px;
  font-size: 14px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.provider-tiles a:hover { color: var(--gateway-accent); border-color: currentColor; }
.provider-tiles span { margin-inline-start: auto; color: var(--gateway-muted); font-size: 12px; font-weight: 400; }
.gateway-sdk { border-block: 1px solid var(--gateway-line); }
.gateway-sdk > summary {
  display: flex;
  align-items: center;
  gap: 13px;
  padding-block: 26px;
  cursor: pointer;
  font-weight: 600;
  font-size: 18px;
}
.gateway-sdk > summary::-webkit-details-marker { display: none; }
.gateway-sdk > summary svg:first-child { color: var(--gateway-accent); }
.gateway-sdk > summary svg:last-child { margin-inline-start: auto; }
.gateway-sdk[open] > summary svg:last-child { transform: rotate(180deg); }
.gateway-sdk[open] { padding-bottom: 40px; }
.sdk-layout { display: grid; align-items: start; gap: clamp(24px, 4vw, 56px); grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); }
.sdk-intro { min-width: 0; }
.sdk-endpoints {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-block: 20px 26px;
}
.sdk-endpoints li {
  padding: 6px 8px;
  border: 1px solid var(--gateway-line);
  border-radius: 6px;
  background: var(--gateway-soft);
  font-size: 11px;
  overflow-wrap: anywhere;
}
.sdk-endpoints b { color: var(--gateway-accent); font-family: ui-monospace, monospace; font-weight: 650; }
.sdk-summary { margin-bottom: 24px; border: 1px solid var(--gateway-line); border-radius: 12px; }
.sdk-summary > div { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 13px 16px; }
.sdk-summary > div + div { border-top: 1px solid var(--gateway-line); }
.sdk-summary :is(dd, svg) { color: var(--gateway-muted); }
.sdk-summary dt { font-size: 14px; font-weight: 650; }
.sdk-summary dd { margin-top: 4px; font-size: 12px; line-height: 1.5; }
.sdk-summary svg { flex-shrink: 0; }
.sdk-panel { min-width: 0; scroll-margin-top: 96px; }
.sdk-panel :deep([role="tabpanel"]) { min-width: 0; margin: 0; }
.sdk-categories, .code-tabs { width: 100%; height: auto; justify-content: start; gap: 4px; overflow-x: auto; border: 1px solid var(--gateway-line); }
.sdk-categories { border-radius: 11px; padding: 4px; background: var(--gateway-soft); }
.sdk-categories :deep(button) { display: inline-flex; gap: 7px; min-height: 34px; max-width: none; flex-shrink: 0; color: var(--gateway-muted); font-weight: 600; }
.sdk-categories :deep(button[data-state="active"]) { color: var(--gateway-ink); background: var(--gateway-surface); }
.sdk-panel :deep(.sdk-category-panel) { margin-top: 12px; }
.code-tabs { border-radius: 10px 10px 0 0; border-bottom-width: 0; padding: 6px; background: var(--gateway-surface); }
.code-tabs :deep(button) { min-height: 31px; max-width: none; flex-shrink: 0; padding-inline: 10px; font-size: 12px; color: var(--gateway-muted); }
.code-tabs :deep(button[data-state="active"]) { color: var(--gateway-ink); background: var(--gateway-soft); box-shadow: none; }
.code-frame { border: 1px solid var(--gateway-line); border-radius: 0 0 10px 10px; overflow: hidden; background: var(--gateway-soft); }
.code-file { position: relative; display: flex; align-items: center; justify-content: center; gap: 12px; min-height: 38px; padding-inline: 70px; border-bottom: 1px solid var(--gateway-line); color: var(--gateway-muted); font: 12px ui-monospace, monospace; }
.file-dots { position: absolute; left: 14px; display: flex; gap: 6px; }
.file-dots i { display: inline-block; width: 9px; height: 9px; border-radius: 50%; background: #ff6059; }
.file-dots i:nth-child(2) { background: #f9bd2e; }
.file-dots i:nth-child(3) { background: #28c743; }
.code-frame pre {
  min-height: 302px;
  overflow: auto;
  padding-block: 14px;
  padding-inline: 12px 16px;
  color: var(--gateway-ink);
  font: 13px/1.7 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  tab-size: 2;
}
.code-frame pre:focus-visible { outline-offset: -2px; }
.source-line { display: flex; min-width: max-content; gap: 13px; }
.line-number { width: 22px; color: var(--gateway-muted); text-align: end; user-select: none; opacity: .8; }
.code-keyword { color: var(--gateway-accent); }
.code-string { color: #08734f; }
.dark .code-string { color: #80dab8; }
.code-actions { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; margin-top: 10px; }
.compact-button { min-height: 36px; font-size: 12px; }
.sdk-instructions { min-height: 360px; padding: 24px; border: 1px solid var(--gateway-line); border-radius: 10px; background: var(--gateway-soft); }
.sdk-instructions h3 { font-size: 18px; font-weight: 650; }
.sdk-instructions p { margin-top: 7px; color: var(--gateway-muted); font-size: 14px; line-height: 1.65; }
.sdk-instructions dl { display: grid; gap: 10px; margin-top: 18px; }
.sdk-instructions dl > div { display: grid; gap: 4px; padding: 10px 12px; border: 1px solid var(--gateway-line); border-radius: 7px; background: var(--gateway-surface); }
.sdk-instructions dt { color: var(--gateway-muted); font-size: 12px; }
.sdk-instructions dd { overflow-wrap: anywhere; font-size: 13px; }
.gateway-faq { padding-block: clamp(58px, 7vw, 100px); }
.faq-layout { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); align-items: start; gap: clamp(26px, 6vw, 72px); }
.faq-intro .inline-link { margin-top: 20px; }
.faq-rows details { padding-block: 18px; border-bottom: 1px solid var(--gateway-line); }
.faq-rows details:first-child { padding-top: 0; }
.faq-rows details:last-child { border-bottom: 0; }
.faq-rows summary { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding-block: 7px; font-size: 18px; font-weight: 600; cursor: pointer; list-style: none; }
.faq-rows summary::-webkit-details-marker { display: none; }
.faq-rows summary svg { color: var(--gateway-muted); flex-shrink: 0; transition: transform .18s ease; }
.faq-rows details[open] summary svg { transform: rotate(180deg); }
.faq-rows details p { margin: 7px 0; color: var(--gateway-muted); font-size: 15px; line-height: 1.65; }
.faq-rows details .inline-link { margin-top: 3px; }


.gateway-start {
  padding-block: clamp(54px, 6vw, 88px);
  border-block: 1px solid var(--gateway-line);
  background: linear-gradient(115deg, var(--gateway-soft), color-mix(in srgb, var(--gateway-accent) 10%, var(--gateway-surface)));
}
.start-layout { display: flex; align-items: center; justify-content: space-between; gap: 24px; flex-wrap: wrap; }
.start-layout h2 { font-size: clamp(26px, 2.85vw, 40px); line-height: 1.3; overflow-wrap: anywhere; }
.start-layout p { margin-top: 10px; }
.start-layout .detail-button { min-height: 46px; }

@media (max-width: 940px) {
  .sdk-layout { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 640px) {
  .provider-tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .provider-tiles a { flex-wrap: wrap; padding: 9px; font-size: 13px; gap: 6px; }
  .provider-tiles span { margin-inline-start: 0; }
  .faq-layout { grid-template-columns: minmax(0, 1fr); }
}
@media (prefers-reduced-motion: reduce) {
  .gateway-band * { transition: none !important; }
}
</style>
