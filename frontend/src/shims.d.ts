/// <reference types="vite/client" />

/**
 * Ambient type definitions for Vue 3 Single File Components (.vue).
 */

declare module '*.vue' {
  import type { DefineComponent } from 'vue';
  const component: DefineComponent<{}, {}, Record<string, unknown>>;
  export default component;
}
