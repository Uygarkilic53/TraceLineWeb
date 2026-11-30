<script setup lang="ts">
/**
 * Traceline Project Icon
 * Designed via Stitch brand identity specification:
 * Laser trace lines, dynamic forward vector glyph, and momentum sparks.
 */

interface Props {
  size?: number | string;
  badge?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  size: 32,
  badge: false,
});

// Module-scoped counter ensuring unique SVG def IDs per instance across the application
let instanceCount = 0;
function getNextId() {
  if (typeof window !== 'undefined') {
    return `tl-${Math.random().toString(36).substring(2, 8)}`;
  }
  return `tl-${++instanceCount}`;
}

const uid = getNextId();
const bgId = `${uid}-bg`;
const rimId = `${uid}-rim`;
const laserPrimaryId = `${uid}-laser-primary`;
const cyanStreamId = `${uid}-cyan-stream`;
const neonStemId = `${uid}-neon-stem`;
const coreSparkId = `${uid}-core-spark`;
const glowId = `${uid}-glow`;
const sparkleId = `${uid}-sparkle`;
</script>

<template>
  <svg
    xmlns="http://www.w3.org/2000/svg"
    viewBox="0 0 512 512"
    :width="props.size"
    :height="props.size"
    class="shrink-0 select-none"
    aria-hidden="true"
  >
    <defs>
      <!-- Background Radial Gradient -->
      <radialGradient :id="bgId" cx="50%" cy="40%" r="70%">
        <stop offset="0%" stop-color="#16182B" />
        <stop offset="55%" stop-color="#0B0D17" />
        <stop offset="100%" stop-color="#05060A" />
      </radialGradient>

      <!-- Primary Laser Gradient (Cyan -> Blue -> Navy) -->
      <linearGradient :id="laserPrimaryId" x1="0%" y1="0%" x2="100%" y2="100%">
        <stop offset="0%" stop-color="#38BDF8" />
        <stop offset="35%" stop-color="#2563EB" />
        <stop offset="70%" stop-color="#003882" />
        <stop offset="100%" stop-color="#001F47" />
      </linearGradient>

      <!-- Cyan Ingress Trace Stream -->
      <linearGradient :id="cyanStreamId" x1="0%" y1="50%" x2="100%" y2="50%">
        <stop offset="0%" stop-color="#38BDF8" stop-opacity="0" />
        <stop offset="40%" stop-color="#38BDF8" stop-opacity="0.8" />
        <stop offset="100%" stop-color="#60A5FA" />
      </linearGradient>

      <!-- Neon Kinetic Stem -->
      <linearGradient :id="neonStemId" x1="20%" y1="0%" x2="80%" y2="100%">
        <stop offset="0%" stop-color="#60A5FA" />
        <stop offset="50%" stop-color="#2563EB" />
        <stop offset="100%" stop-color="#06B6D4" />
      </linearGradient>

      <!-- Badge Rim Gradient -->
      <linearGradient :id="rimId" x1="0%" y1="0%" x2="100%" y2="100%">
        <stop offset="0%" stop-color="#2563EB" stop-opacity="0.7" />
        <stop offset="40%" stop-color="#38BDF8" stop-opacity="0.2" />
        <stop offset="100%" stop-color="#001F47" stop-opacity="0.6" />
      </linearGradient>

      <!-- Hot-Core Trace Conduit -->
      <linearGradient :id="coreSparkId" x1="0%" y1="0%" x2="100%" y2="0%">
        <stop offset="0%" stop-color="#FFFFFF" />
        <stop offset="60%" stop-color="#E0E7FF" />
        <stop offset="100%" stop-color="#38BDF8" />
      </linearGradient>

      <!-- Soft Gaussian Glow Filter -->
      <filter :id="glowId" x="-30%" y="-30%" width="160%" height="160%">
        <feGaussianBlur stdDeviation="6" result="b1" />
        <feMerge>
          <feMergeNode in="b1" />
          <feMergeNode in="SourceGraphic" />
        </feMerge>
      </filter>

      <!-- Precision Spark Filter -->
      <filter :id="sparkleId" x="-40%" y="-40%" width="180%" height="180%">
        <feGaussianBlur stdDeviation="2.5" result="b" />
        <feMerge>
          <feMergeNode in="b" />
          <feMergeNode in="SourceGraphic" />
        </feMerge>
      </filter>
    </defs>

    <!-- Optional App Icon Squircle Container -->
    <rect
      v-if="props.badge"
      x="20"
      y="20"
      width="472"
      height="472"
      rx="112"
      :fill="'url(#' + bgId + ')'"
      :stroke="'url(#' + rimId + ')'"
      stroke-width="2.5"
    />

    <!-- Ambient Core Energy Glow -->
    <circle cx="260" cy="235" r="125" fill="#003882" opacity="0.25" :filter="'url(#' + glowId + ')'" />
    <circle cx="340" cy="205" r="70" fill="#38BDF8" opacity="0.12" :filter="'url(#' + glowId + ')'" />

    <!-- Ingress Laser Trace Streams -->
    <g opacity="0.85">
      <path d="M 88 174 L 192 174" :stroke="'url(#' + cyanStreamId + ')'" stroke-width="3" stroke-linecap="round" />
      <circle cx="88" cy="174" r="2.5" fill="#38BDF8" opacity="0.7" />

      <path d="M 112 222 L 230 222" :stroke="'url(#' + cyanStreamId + ')'" stroke-width="4.5" stroke-linecap="round" />
      <circle cx="112" cy="222" r="3.5" fill="#38BDF8" />

      <path d="M 136 270 L 210 270" :stroke="'url(#' + cyanStreamId + ')'" stroke-width="2.5" stroke-linecap="round" opacity="0.6" />
    </g>

    <!-- Central Kinetic 'T' Crossbar and Chevron Wings -->
    <g :filter="'url(#' + glowId + ')'">
      <!-- Upper Cantilever Bar -->
      <path
        d="M 160 174 L 344 174 C 358 174 368 182 366 195 L 360 219 C 358 226 351 230 344 230 L 194 230 C 182 230 172 220 175 208 L 179 187 C 180 180 186 174 193 174 Z"
        :fill="'url(#' + laserPrimaryId + ')'"
      />

      <!-- Speed Accents & Chevron Bevels -->
      <polygon points="334,174 388,174 358,230 304,230" fill="#003882" opacity="0.88" />
      <polygon points="364,174 416,174 386,230 334,230" fill="#38BDF8" />

      <!-- Vertical Momentum Stem -->
      <path
        d="M 234 242 L 280 242 L 264 364 C 262 378 248 388 234 384 L 218 380 C 208 376 202 365 204 354 L 224 254 C 226 246 232 242 239 242 Z"
        :fill="'url(#' + neonStemId + ')'"
      />

      <!-- Secondary Forward Momentum Fin -->
      <path
        d="M 286 254 L 328 254 L 294 346 C 290 356 280 362 270 360 L 254 356 L 286 254 Z"
        :fill="'url(#' + laserPrimaryId + ')'"
        opacity="0.94"
      />
    </g>

    <!-- Precision Hot-Core Trace Vector & Quantum Junction Spark -->
    <g :filter="'url(#' + sparkleId + ')'">
      <path
        d="M 110 222 L 254 222 L 246 368"
        :stroke="'url(#' + coreSparkId + ')'"
        stroke-width="3"
        stroke-linecap="round"
        stroke-linejoin="round"
        fill="none"
      />
      <circle cx="254" cy="222" r="5" fill="#FFFFFF" />
      <circle cx="254" cy="222" r="11" fill="#38BDF8" opacity="0.5" />
      <circle cx="246" cy="368" r="3.5" fill="#38BDF8" />
    </g>

    <!-- Trailing Momentum Photon Sparks -->
    <g fill="#38BDF8" opacity="0.9">
      <circle cx="418" cy="202" r="3.5" />
      <circle cx="440" cy="202" r="2" opacity="0.5" />
      <circle cx="344" cy="340" r="3" fill="#D946EF" />
      <circle cx="364" cy="328" r="2" fill="#818CF8" opacity="0.7" />
    </g>
  </svg>
</template>
