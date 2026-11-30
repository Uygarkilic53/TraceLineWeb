# AGENTS.md — Frontend Guidelines

## 1. Stack & Invariants
- Vue 3 (`<script setup lang="ts">`), TypeScript (strict mode, zero `any`), Pinia, Tailwind CSS.
- Normalized Pinia board store (`issuesById`, `columnsById`). Never nest issues inside column objects.
- Multi-Tenancy: Always scope routes and API requests by `workspace_id` or `:slug`.

## 2. Toast Notification Rules
Toasts are for transient, non-blocking asynchronous feedback. Prevent user fatigue by keeping them minimal.

### When to Use Toasts:
- **Failed optimistic mutations / rollbacks:** When a card move or edit fails (network error, 409 conflict, 422), revert the store state immediately and show an error toast (e.g. `"Failed to move ENG-42. Changes reverted."`) with a `Retry` action.
- **Explicit user actions:** Discrete async tasks (e.g. `"Issue created"`, `"Workspace settings saved"`, `"Invite sent"`).
- **Transient / reversible actions:** Clipboard copies (`"Link copied"`) or actions with an undo option (`"Issue archived [Undo]"`).
- **Live connection alerts:** WebSocket disconnect / reconnect notices.

### When NOT to Use Toasts (Prohibited):
- **Never on routine Kanban drag-and-drop:** Do not fire toasts on successful card moves or autosaves. Visual card movement is the confirmation.
- **Never for inline form validation:** Render errors directly under the relevant input field.
- **Never dump raw error objects:** Never display `[object Object]`, raw Axios errors, or stack traces. Extract `error.message` from the backend `StandardErrorEnvelope`.
- **Never for blocking errors:** Use route guards, empty states, or modals for 401/403/404 errors.

### Variants & Timings:
- `success` / `info`: 3–4s (auto-dismiss).
- `warning`: 5s.
- `error`: 8–10s or persistent until dismissed (include action buttons like `Retry` or `Reload`).
- **Cap:** Maximum 3 visible toasts. Deduplicate repeated identical messages.

## 3. Loading & Async Waiting Rules (Mandatory)
All loading, waiting, asynchronous network requests, and pending operations MUST use the unified `<LoadingSpinner />` component (`@/components/LoadingSpinner.vue`).

### Design Standard (Locked):
- **Tracing Variant:** Vector path trace with leading laser spark, gradient phosphor trail, blueprint guide track, and telemetry reticles.
- **Secondary Color Palette:** Styled with `var(--secondary)` (adapts automatically across light `#4B5563` and dark `#c0c3f2`).
- **Fast Speed Profile:** High-velocity $0.7\text{s}$ animation cycle.
- **No Extraneous Props:** Do not pass variant, color, or speed options. The component is standardized.

### Rules & Guidelines:
- **Mandatory Usage:** Always render `<LoadingSpinner />` whenever the user is waiting for an asynchronous operation (data queries, mutation in-flight, board/cycle syncing, button actions, modal transitions).
- **Prohibited:** NEVER invent ad-hoc rotating text/icons (e.g., `<span class="animate-spin material-symbols-outlined">sync</span>`), unstyled text indicators, raw browser spinners, or custom CSS spinner hacks. Always use `<LoadingSpinner />`.
- **Size Standards:**
  - `size="xs"` (16px): Inline inside buttons or beside compact text labels.
  - `size="sm"` (24px): Sub-panels, list items, input field adornments.
  - `size="md"` (36px, default): Default for cards, widgets, and section containers.
  - `size="lg"` (48px): Modal dialog contents and slide-over panels.
  - `size="xl"` (64px): Fullscreen route guards and workspace bootstrap states.
- **Overlays:**
  - Use `overlay` (`overlay: true`) for container-blocking loading. It automatically applies `absolute inset-0 bg-surface/75 backdrop-blur-sm` and centers the spinner.
- **Usage Example:**
  ```vue
  <!-- Button inline -->
  <button :disabled="isLoading">
    <LoadingSpinner v-if="isLoading" size="xs" />
    <span>Save Changes</span>
  </button>

  <!-- Container / Card overlay -->
  <div class="relative">
    <IssueCard :issue="issue" />
    <LoadingSpinner v-if="isCardLoading" overlay label="Tracing live card..." />
  </div>
  ```
- **Verification & Preview:**
  - Preview at route `/test/spinner` (rendered by `@/components/LoadingSpinner.test.vue`).

## 4. Iconography Standards (lucide-vue-next)
All frontend iconography must use `lucide-vue-next`. Do not use raw Google Material Symbols web font spans, ad-hoc inline SVGs, or emoji placeholders.

### Why lucide-vue-next Makes the UI Better:
1. **Zero FOUT (Flash of Unstyled Text):** Web font icons (like Material Symbols) render raw text names (e.g. `search`, `lock`, `close`) until web fonts download. Lucide compiles down to inline SVGs that render instantly on first paint.
2. **Harmonious Visual Weight:** Every Lucide icon is designed on a 24x24 pixel grid with uniform 2px stroke geometry, eliminating visual dissonance between disparate button and nav sizes.
3. **Tree-Shakable & Ultra-Lightweight:** Vite treeshakes unused icons during production builds, keeping chunk sizes tiny and sub-second load times intact.
4. **Theme Reactivity:** Because Lucide SVGs inherit `currentColor`, styling them with Tailwind semantic tokens (`text-primary`, `text-on-surface`, `text-outline`) ensures perfect instant contrast across dark and light themes without manual recoloring.

### Sizing & Layout Conventions:
- **`w-3.5 h-3.5` (14px):** Micro tags, secondary metadata badges, and inline status labels.
- **`w-4 h-4` (16px, Standard):** Primary navigation links, button icons, form input adornments, table/list row indicators.
- **`w-5 h-5` (20px):** Modal dialog headers, card category badges, and prominent section callouts.
- **`w-6 h-6` (24px+):** Hero section features and empty state illustrations.
- **Flex Safety:** Always add `shrink-0` to icons placed inside flex containers with text (e.g. `class="w-4 h-4 shrink-0 text-on-surface-variant"`) to prevent flex-box compression when text truncates.

### Color & Token Integration:
- Never hardcode hexadecimal colors on icons.
- Use design system semantic tokens so icons automatically adapt across dark and light themes:
  - Primary actions / highlights: `text-primary`
  - Body & standard headings: `text-on-surface`
  - Subtle / secondary labels: `text-on-surface-variant` or `text-outline`
  - Critical / destructive states: `text-error`
  - Success / live status: `text-emerald-400`
  - Warning / in-progress: `text-amber-400`

### Usage Example:
```vue
<script setup lang="ts">
import { CircleDot, RotateCw, ShieldCheck, ArrowRight } from 'lucide-vue-next';
</script>

<template>
  <button class="flex items-center gap-2 text-xs text-on-surface">
    <CircleDot class="w-4 h-4 shrink-0 text-primary" />
    <span>View Issue</span>
    <ArrowRight class="w-3.5 h-3.5 shrink-0 text-outline ml-auto" />
  </button>
</template>
```

### Accessibility Rules:
- **Icon + Label:** When accompanied by visible text, icons act as visual accelerators.
- **Icon-Only Buttons:** If an icon button has no visible label (e.g. theme toggle, modal close, more options), you MUST include both `title="Action description"` and `:aria-label="'Action description'"` for screen readers.

## 5. Verification
Run scoped check before declaring completion:
```bash
npm test # runs tsc --noEmit
```
