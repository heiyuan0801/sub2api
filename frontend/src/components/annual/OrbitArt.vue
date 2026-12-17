<template>
  <svg viewBox="0 0 740 740" fill="none" aria-hidden="true" class="orbit">
    <defs>
      <radialGradient id="planet" cx=".27" cy=".19" r=".78">
        <stop stop-color="#fff6d1" />
        <stop offset=".19" stop-color="var(--sky)" />
        <stop offset=".51" stop-color="var(--sea)" />
        <stop offset=".83" stop-color="var(--deep)" />
        <stop offset="1" stop-color="#070b20" />
      </radialGradient>
      <radialGradient id="halo">
        <stop offset=".48" stop-color="var(--sea)" stop-opacity=".63" />
        <stop offset="1" stop-color="var(--sea)" stop-opacity="0" />
      </radialGradient>
      <linearGradient id="ring" x1="0" y1="1" x2=".98" y2=".04">
        <stop stop-color="#f2fbff" />
        <stop offset=".28" stop-color="var(--sky)" />
        <stop offset=".53" stop-color="#a1bbff" stop-opacity=".1" />
        <stop offset=".92" stop-color="var(--gold)" />
        <stop offset="1" stop-color="#fff1c9" />
      </linearGradient>
      <clipPath id="globe"><circle r="223" /></clipPath>
      <path id="spark" d="M0 -29 Q2 -2 23 0 Q2 2 0 29 Q-2 2 -23 0 Q-2 -2 0 -29Z" />
      <filter id="grain">
        <feTurbulence type="fractalNoise" baseFrequency=".72" numOctaves="3" stitchTiles="stitch" />
      </filter>
    </defs>
    <g transform="translate(370 370)">
      <circle r="362" fill="url(#halo)" />
      <g stroke="var(--sky)" opacity=".32" class="spin">
        <circle r="305" stroke-dasharray="1 8" stroke-width="3" />
        <circle r="306" stroke-dasharray="41 780 123 1208" />
        <circle r="268" stroke-dasharray="460 61 200 700" stroke-width=".6" />
        <circle cx="306" r="4" fill="white" />
        <circle cy="-268" r="6" fill="var(--gold)" />
      </g>
      <g transform="rotate(-26)" stroke="url(#ring)">
        <ellipse
          v-for="n in 13"
          :key="n"
          :rx="314 + n * 6"
          :ry="71 + n * 3"
          :opacity="n === 6 ? 1 : 0.26"
          :stroke-width="n === 6 ? 2 : 0.65"
        />
      </g>
      <circle r="223" fill="url(#planet)" stroke="url(#ring)" stroke-width="1.8" />
      <g clip-path="url(#globe)" transform="rotate(28)">
        <g stroke="#d0eaff" stroke-width=".72" opacity=".48">
          <ellipse v-for="n in 28" :key="n" :rx="n * 8" ry="223" />
          <ellipse
            v-for="n in 37"
            :key="n"
            :cy="n * 11 - 216"
            :rx="Math.sqrt(223 ** 2 - (n * 11 - 216) ** 2)"
            :ry="45 * Math.sqrt(1 - ((n * 11 - 216) / 223) ** 2)"
          />
        </g>
        <rect x="-225" y="-225" width="450" height="450" filter="url(#grain)" opacity=".18" />
      </g>
      <g transform="rotate(-26)" stroke="url(#ring)">
        <path
          v-for="n in 13"
          :key="n"
          :d="`M -${314 + n * 6} 0 a ${314 + n * 6} ${71 + n * 3} 0 0 0 ${628 + n * 12} 0`"
          :opacity="n === 6 ? 1 : 0.32"
          :stroke-width="n === 6 ? 2 : 0.8"
        />
        <circle cx="278" cy="52" r="9" fill="#fff3d7" />
      </g>
      <g class="glints">
        <use href="#spark" fill="var(--gold)" x="-181" y="-163" />
        <use href="#spark" fill="white" transform="translate(203 -216) scale(.5)" />
        <use href="#spark" fill="white" transform="translate(-94 128) scale(.54)" />
        <use href="#spark" fill="var(--gold)" transform="translate(176 194) scale(.84)" />
      </g>
    </g>
  </svg>
</template>
<style scoped>
.orbit {
  width: 100%;
  overflow: visible;
  pointer-events: none;
}
.spin {
  transform-origin: 0 0;
  animation: orbit 100s linear infinite;
}
.glints {
  animation: pulse 5s ease-in-out infinite alternate;
}
@keyframes orbit {
  to {
    transform: rotate(360deg);
  }
}
@keyframes pulse {
  from {
    opacity: 0.54;
  }
  to {
    opacity: 1;
  }
}
@media (prefers-reduced-motion: reduce) {
  .spin,
  .glints {
    animation: none;
  }
}
</style>
