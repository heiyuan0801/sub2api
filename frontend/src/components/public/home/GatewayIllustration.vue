<template>
  <div class="gateway-map">
    <svg class="board" viewBox="0 0 720 520" aria-hidden="true" fill="none">
      <defs>
        <pattern id="wl-lattice" width="88" height="48" patternUnits="userSpaceOnUse" x="8" y="20">
          <path d="M0 0 88 48 M0 48 88 0" stroke="currentColor" stroke-width=".7" />
          <circle cx="44" cy="24" r="1.7" fill="currentColor" />
        </pattern>
        <radialGradient id="wl-fade">
          <stop offset=".44" stop-color="white" /><stop offset="1" stop-color="white" stop-opacity="0" />
        </radialGradient>
        <mask id="wl-map-edge">
          <ellipse cx="360" cy="260" rx="430" ry="257" fill="url(#wl-fade)" />
        </mask>
        <linearGradient id="wl-edge">
          <stop stop-color="#a2c4ff" /><stop offset=".04" stop-color="#e9f8ff" />
          <stop offset=".45" stop-color="#bbd6ff" /><stop offset=".5" stop-color="#effaff" />
          <stop offset=".55" stop-color="#779fff" /><stop offset=".96" stop-color="#bcd6ff" /><stop offset="1" stop-color="#78a7ff" />
        </linearGradient>
        <linearGradient id="wl-glass" x2=".23" y2="1">
          <stop stop-color="#e7f6ff" /><stop offset=".5" stop-color="#749fff" stop-opacity=".9" />
          <stop offset="1" stop-color="#eaf8ff" stop-opacity=".9" />
        </linearGradient>
        <linearGradient id="wl-blue-edge">
          <stop stop-color="#1755ea" /><stop offset=".025" stop-color="#539fff" />
          <stop offset=".07" stop-color="#347aff" /><stop offset=".46" stop-color="#0b42eb" />
          <stop offset=".5" stop-color="#437cff" /><stop offset=".55" stop-color="#002bc2" />
          <stop offset=".92" stop-color="#0842dd" /><stop offset="1" stop-color="#6795ff" />
        </linearGradient>
        <linearGradient id="wl-blue" x1=".12" y1=".08" x2=".87" y2=".97">
          <stop stop-color="#67c7ff" /><stop offset=".32" stop-color="#3885ff" />
          <stop offset=".7" stop-color="#1554fa" /><stop offset="1" stop-color="#223ce9" />
        </linearGradient>
        <linearGradient id="wl-shine" x1="0" x2="1" y1="0" y2="1">
          <stop stop-color="#fff" /><stop offset=".42" stop-color="#fff" stop-opacity=".08" />
          <stop offset=".6" stop-color="#fff" stop-opacity=".2" /><stop offset=".9" stop-color="#a9ecff" />
        </linearGradient>
        <linearGradient id="wl-tile">
          <stop stop-color="#c9dcff" /><stop offset=".09" stop-color="#f1f8ff" />
          <stop offset=".48" stop-color="#e0ecff" /><stop offset=".51" stop-color="#f5faff" />
          <stop offset=".58" stop-color="#b8cfff" /><stop offset="1" stop-color="#deeaff" />
        </linearGradient>
        <linearGradient id="wl-porcelain" x2=".3" y2="1">
          <stop stop-color="#fff" /><stop offset=".58" stop-color="#fff" /><stop offset="1" stop-color="#eef5ff" />
        </linearGradient>
        <filter id="wl-soft-shadow" x="-50%" y="-60%" width="200%" height="240%" color-interpolation-filters="sRGB">
          <feGaussianBlur stdDeviation="14" />
        </filter>
        <filter id="wl-glow" x="-40%" y="-40%" width="180%" height="180%">
          <feGaussianBlur stdDeviation="4" />
        </filter>

        <!-- Shared isometric profile. Each level has its own rim and edge lighting. -->
        <path id="wl-face" d="M-138 -11 -22 -74 Q0 -86 22 -74 L138 -11 Q158 0 138 11 L22 74 Q0 86 -22 74 L-138 11 Q-158 0 -138 -11Z" />
        <path id="wl-rim" d="M-148 0V20Q-148 26 -138 31L-22 94Q0 106 22 94L138 31Q148 26 148 20V0Z" />
        <g id="wl-level">
          <use href="#wl-rim" fill="url(#wl-edge)" stroke="#a6ccff" stroke-width=".7" />
          <use href="#wl-face" fill="url(#wl-glass)" stroke="#fff" stroke-width="2" />
          <use href="#wl-face" transform="scale(.91)" stroke="#83dfff" stroke-width="2.5" />
          <path d="M-145 14 Q-145 20 -135 25 L-23 86 Q0 99 23 86 L135 25 Q145 20 145 14" stroke="#f6ffff" stroke-width="1.4" />
          <path d="M-126 24l26 14m6 3 6 3" stroke="white" stroke-width="3" stroke-linecap="round" />
        </g>
        <g id="wl-socket">
          <use href="#wl-face" transform="translate(0 20) scale(.427)" fill="#2763d3" opacity=".25" filter="url(#wl-soft-shadow)" />
          <use href="#wl-rim" transform="scale(.423 .56)" fill="url(#wl-tile)" stroke="#aac9ff" stroke-width="1.5" />
          <use href="#wl-face" transform="scale(.423)" fill="url(#wl-porcelain)" stroke="#fff" stroke-width="4" />
          <path d="M-61 1 Q-61 4 -57 6L-9 32 Q0 37 9 32L57 6Q61 4 61 1" stroke="#bad1ff" opacity=".82" />
        </g>
      </defs>

      <g mask="url(#wl-map-edge)">
        <path d="M-80 0H800V520H-80Z" fill="url(#wl-lattice)" class="lattice" />
        <path d="M-40 0 188 124M534 124 762 0M-78 365 83 277M638 277 802 366M-60 310 376 548M765 310 329 548" stroke="currentColor" stroke-width="1.25" />
      </g>
      <g v-for="(port, index) in ports" :key="port.path">
        <path :d="port.path" stroke="currentColor" stroke-width="6" opacity=".29" />
        <path :d="port.path" stroke="var(--trace)" stroke-width="1.5" />
        <path :d="port.path" class="pulse" pathLength="100" stroke-linecap="round" stroke-width="3" :style="{ animationDelay: (-index * 1.1) + 's' }" />
      </g>
      <g fill="var(--gateway-surface)" stroke="var(--trace)" stroke-width="2">
        <circle cx="240" cy="151" r="4" /><circle cx="480" cy="151" r="4" />
        <circle cx="157" cy="228" r="4" /><circle cx="563" cy="228" r="4" />
        <circle cx="245" cy="409" r="4" /><circle cx="475" cy="409" r="4" />
      </g>

      <g transform="translate(360 292)">
        <use href="#wl-face" transform="translate(0 34) scale(1.12)" fill="#215bfe" opacity=".28" filter="url(#wl-soft-shadow)" />
        <use href="#wl-face" transform="translate(0 22) scale(1.15)" stroke="var(--trace)" stroke-width=".8" stroke-dasharray="4 5" />
        <use href="#wl-level" />
        <use href="#wl-face" transform="translate(0 -6) scale(.91)" fill="#3579ff" filter="url(#wl-glow)" />
        <use href="#wl-face" transform="translate(0 -9) scale(.9)" stroke="#b6ffff" stroke-width="5" />
        <use href="#wl-level" transform="translate(0 -36)" />
        <use href="#wl-face" transform="translate(0 -41) scale(.91)" fill="#155bff" filter="url(#wl-glow)" />
        <use href="#wl-face" transform="translate(0 -46) scale(.9)" stroke="#b6ffff" stroke-width="6" />
        <g transform="translate(0 -81)">
          <use href="#wl-rim" fill="url(#wl-blue-edge)" transform="scale(1 1.24)" />
          <use href="#wl-face" fill="url(#wl-blue)" stroke="url(#wl-shine)" stroke-width="2.5" />
          <use href="#wl-face" transform="scale(.939)" stroke="#fff" stroke-opacity=".26" />
          <path d="M-134 -4 -24 -64 Q0 -77 24 -64" stroke="white" stroke-width="1.3" stroke-linecap="round" opacity=".8" />
          <path d="M-125 31l24 13m7 4 6 3" stroke="#9afcff" stroke-width="3" stroke-linecap="round" />
          <path d="M117 35l3 -2m-13 7 3 -2m-13 7 3 -2" stroke="#9afcff" stroke-width="3" stroke-linecap="round" />
          <g transform="matrix(1 -.54 1 .54 0 0)" stroke-width="9" stroke-linejoin="round" stroke-linecap="round">
            <path id="wl-code" d="M-23 -16 -40 0 -23 16M23 -16 40 0 23 16M8 -27 -8 27" />
            <use href="#wl-code" stroke="#133dd4" transform="translate(-3 3)" />
            <use href="#wl-code" stroke="#e6f3ff" transform="translate(-1 1)" />
            <use href="#wl-code" stroke="white" />
          </g>
        </g>
      </g>
      <use v-for="port in ports" :key="port.path" href="#wl-socket" :x="port.x" :y="port.y" />
    </svg>
    <component
      :is="port.provider ? RouterLink : 'span'"
      v-for="port in ports"
      :key="port.path"
      :to="port.provider?.path"
      :aria-label="port.provider && platformLabel(port.provider.name)"
      :aria-hidden="port.provider ? undefined : true"
      :title="port.provider && platformLabel(port.provider.name)"
      class="port"
      :data-platform="port.provider?.name"
      :style="{ left: (port.x / 720 * 100) + '%', top: (port.y / 520 * 100) + '%' }"
    >
      <PlatformIcon v-if="port.provider" :platform="(port.provider.name === 'claude' ? 'anthropic' : port.provider.name) as GroupPlatform" />
      <component :is="port.icon" v-else aria-hidden="true" />
    </component>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { Activity, Image, KeyRound, Layers3, MessageSquare, Terminal } from '@/components/icons/siteGlyphs'
import { platformLabel } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'

const props = defineProps<{ providers: { name: string; path: string }[] }>()

// Ports stay in place while the catalog loads. Only available providers get a link.
const sockets = [
  { x: 185, y: 92, icon: MessageSquare, path: 'M185 121 274 169 Q286 175 286 188V208L360 248' },
  { x: 535, y: 92, icon: Image, path: 'M535 121 446 169 Q434 175 434 188V208L360 248' },
  { x: 82, y: 242, icon: Terminal, path: 'M82 265 143 232 Q157 224 171 232L258 279' },
  { x: 638, y: 242, icon: Layers3, path: 'M638 265 577 232 Q563 224 549 232L462 279' },
  { x: 185, y: 405, icon: KeyRound, path: 'M185 442 271 395 Q283 389 283 376V363L331 337' },
  { x: 535, y: 405, icon: Activity, path: 'M535 442 449 395 Q437 389 437 376V363L389 337' },
]
const ports = computed(() => sockets.map((socket, index) => ({ ...socket, provider: props.providers[index] })))
</script>

<style scoped>
.gateway-map {
  position: relative;
  aspect-ratio: 720 / 520;
  isolation: isolate;
  color: #bed5fd;
  --trace: #82adff;
  --signal: #2167ff;
}
.gateway-map::before {
  content: '';
  position: absolute;
  inset: -6% 0;
  z-index: -1;
  background: radial-gradient(ellipse closest-side, #bcd9ff94, #dfedff66 70%, transparent);
}
.dark .gateway-map {
  color: #264782;
  --trace: #437cde;
  --signal: #83e8ff;
}
.dark .gateway-map::before {
  background: radial-gradient(ellipse closest-side, #154dbc63, #10358530 70%, transparent);
}
.board { display: block; inline-size: 100%; }
.lattice { opacity: .52; }
.pulse { stroke: var(--signal); stroke-dasharray: 9 91; }
@media (prefers-reduced-motion: no-preference) {
  .pulse { animation: route-pulse 4.8s linear infinite; }
  @keyframes route-pulse { to { stroke-dashoffset: -100; } }
}
.port {
  position: absolute;
  display: grid;
  place-items: center;
  transform: translate(-50%, -50%);
  width: 14%;
  aspect-ratio: 1.55;
  border-radius: 45%;
  color: #295edc;
}
.port:focus-visible { outline: 3px solid var(--signal); outline-offset: 3px; }
.port[data-platform="openai"], .port[data-platform="kimi"], .port[data-platform="grok"] { color: #151a25; }
.port[data-platform="anthropic"], .port[data-platform="claude"] { color: #d96b42; }
.port[data-platform="gemini"] { color: #4e73ff; }
.port[data-platform="deepseek"] { color: #415dff; }
.port[data-platform="qwen"] { color: #7455ed; }
.port :deep(svg) {
  width: 47%;
  height: auto;
  transform: scaleY(.81) translateY(-4%);
  transition: transform .22s;
}
.port[data-platform="deepseek"] :deep(svg) { width: 57%; }
.port:not([data-platform]) :deep(svg) { width: 41%; }
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  a.port:hover :deep(svg) { transform: translateY(-10%) scale(1.1, .92); }
}
</style>
