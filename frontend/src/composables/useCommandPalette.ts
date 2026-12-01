import { ref, inject, getCurrentInstance, onMounted, onUnmounted } from 'vue';
import { routerKey, type Router } from 'vue-router';
import { useQueryClient, type QueryClient } from '@tanstack/vue-query';
import { getBoard } from '@/api/project';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';

const CHORD_TIMEOUT_MS = 1000;
const SIMULTANEOUS_WINDOW_MS = 100;
const MODIFIER_KEYS = new Set([
  'shift',
  'control',
  'meta',
  'alt',
  'capslock',
  'altgraph',
  'os',
]);

interface ShortcutRegistration {
  onKeydown: (e: KeyboardEvent) => void;
  onKeyup: (e: KeyboardEvent) => void;
}

const isOpen = ref(false);
const isHydrating = ref(false);
let pendingPrefix: 'g' | null = null;
let chordTimerId: ReturnType<typeof setTimeout> | null = null;
const pressedKeys = new Map<string, number>();

const activeRegistrations = new Set<ShortcutRegistration>();

function dispatchGlobalKeydown(e: KeyboardEvent): void {
  const active = Array.from(activeRegistrations).at(-1);
  active?.onKeydown(e);
}

function dispatchGlobalKeyup(e: KeyboardEvent): void {
  const active = Array.from(activeRegistrations).at(-1);
  active?.onKeyup(e);
}

function clearChordState(): void {
  pendingPrefix = null;
  if (chordTimerId !== null) {
    clearTimeout(chordTimerId);
    chordTimerId = null;
  }
}

function resetKeyboardTracking(): void {
  clearChordState();
  pressedKeys.clear();
}

function startChordPrefix(prefix: 'g'): void {
  clearChordState();
  pendingPrefix = prefix;
  chordTimerId = setTimeout(() => {
    pendingPrefix = null;
    chordTimerId = null;
  }, CHORD_TIMEOUT_MS);
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!target || !(target instanceof HTMLElement)) return false;
  const tag = target.tagName.toUpperCase();
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true;
  if (target.isContentEditable) return true;
  return target.closest('[contenteditable="true"], [contenteditable=""]') !== null;
}

function hasOtherOpenModal(): boolean {
  if (typeof document === 'undefined') return false;
  const modals = document.querySelectorAll('[aria-modal="true"]');
  for (const modal of modals) {
    if (!modal.closest('[data-testid="command-palette-modal"]')) {
      return true;
    }
  }
  return false;
}

export function getIssuesBoardPath(slug: string, projectId?: string | null): string {
  if (slug && projectId) return `/w/${slug}/projects/${projectId}`;
  if (slug) return `/workspaces/${slug}/board`;
  return '/board';
}

export function getCyclesPath(slug: string): string {
  return slug ? `/workspaces/${slug}/cycles` : '/cycles';
}

export function getTelemetryPath(slug: string): string {
  return slug ? `/workspaces/${slug}/telemetry` : '/telemetry';
}

export function getWorkspacesPath(): string {
  return '/workspaces';
}

export interface UseCommandPaletteOptions {
  registerGlobalShortcuts?: boolean;
  queryClient?: QueryClient | null;
  router?: Router | null;
  onNavigate?: (path: string) => void;
  onCreateIssue?: () => void;
  onCreateProject?: () => void;
  hasOpenOverlay?: () => boolean;
}

export function useCommandPalette(options: UseCommandPaletteOptions = {}) {
  const boardStore = useBoardStore();
  const workspaceStore = useWorkspaceStore();

  let resolvedQueryClient: QueryClient | null = options.queryClient ?? null;
  if (resolvedQueryClient === null && getCurrentInstance()) {
    try {
      resolvedQueryClient = useQueryClient();
    } catch {
      resolvedQueryClient = null;
    }
  }

  let resolvedRouter: Router | null = options.router ?? null;
  if (resolvedRouter === null && getCurrentInstance()) {
    resolvedRouter = inject(routerKey, null);
  }

  async function hydrateActiveBoardIfNeeded(): Promise<void> {
    const slug = workspaceStore.activeSlug;
    const projectId = workspaceStore.currentProject?.id;
    if (!slug || !projectId) return;
    if (boardStore.hydratedProjectId === projectId) return;

    isHydrating.value = true;
    try {
      const board = resolvedQueryClient
        ? await resolvedQueryClient.ensureQueryData({
            queryKey: ['board', slug, projectId],
            queryFn: () => getBoard(slug, projectId),
          })
        : await getBoard(slug, projectId);
      if (board) {
        boardStore.hydrateBoard(board);
      }
    } catch {
      // Non-fatal: navigation and workspace actions remain available
    } finally {
      isHydrating.value = false;
    }
  }

  async function open(): Promise<void> {
    clearChordState();
    isOpen.value = true;
    await hydrateActiveBoardIfNeeded();
  }

  function close(): void {
    clearChordState();
    isOpen.value = false;
  }

  async function toggle(): Promise<void> {
    if (isOpen.value) {
      close();
    } else {
      await open();
    }
  }

  function navigateTo(path: string): void {
    if (isOpen.value) {
      close();
    }
    if (options.onNavigate) {
      options.onNavigate(path);
    } else if (resolvedRouter) {
      void resolvedRouter.push(path);
    }
  }

  function runNavigationShortcut(targetKey: 'i' | 'c' | 't' | 'w'): boolean {
    const slug = workspaceStore.activeSlug;
    const projectId = workspaceStore.currentProject?.id;
    switch (targetKey) {
      case 'i':
        navigateTo(getIssuesBoardPath(slug, projectId));
        return true;
      case 'c':
        navigateTo(getCyclesPath(slug));
        return true;
      case 't':
        navigateTo(getTelemetryPath(slug));
        return true;
      case 'w':
        navigateTo(getWorkspacesPath());
        return true;
    }
  }

  function handleGlobalKeyup(e: KeyboardEvent): void {
    const key = typeof e.key === 'string' ? e.key.toLowerCase() : '';
    if (!key) return;
    pressedKeys.delete(key);
  }

  function handleGlobalKeydown(e: KeyboardEvent): void {
    if (e.defaultPrevented || e.repeat) return;

    const key = typeof e.key === 'string' ? e.key.toLowerCase() : '';
    if (!key) return;

    if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && key === 'k') {
      e.preventDefault();
      clearChordState();
      void toggle();
      return;
    }

    if (key === 'escape') {
      clearChordState();
      if (isOpen.value) {
        e.preventDefault();
        close();
      }
      return;
    }

    if (MODIFIER_KEYS.has(key)) {
      return;
    }

    if (e.metaKey || e.ctrlKey || e.altKey) {
      clearChordState();
      return;
    }

    if (isEditableTarget(e.target)) {
      resetKeyboardTracking();
      return;
    }

    if (options.hasOpenOverlay?.() || hasOtherOpenModal()) {
      resetKeyboardTracking();
      return;
    }

    if (pendingPrefix === 'g') {
      clearChordState();
      if (key === 'i' || key === 'c' || key === 't' || key === 'w') {
        e.preventDefault();
        runNavigationShortcut(key);
        return;
      }
      if (key === 'g') {
        startChordPrefix('g');
      }
      return;
    }

    const now = Date.now();

    if (key === 'g') {
      const simultaneousPartner = (['i', 'c', 't', 'w'] as const).find((partner) => {
        const pressedAt = pressedKeys.get(partner);
        return pressedAt !== undefined && now - pressedAt <= SIMULTANEOUS_WINDOW_MS;
      });
      if (simultaneousPartner) {
        e.preventDefault();
        pressedKeys.delete(simultaneousPartner);
        runNavigationShortcut(simultaneousPartner);
        return;
      }
      pressedKeys.set('g', now);
      startChordPrefix('g');
      return;
    }

    if (key === 'c') {
      if (workspaceStore.canCreateIssue && workspaceStore.currentProject && options.onCreateIssue) {
        e.preventDefault();
        if (isOpen.value) close();
        void hydrateActiveBoardIfNeeded();
        options.onCreateIssue();
        return;
      }
      pressedKeys.set('c', now);
      return;
    }

    if (key === 'p') {
      if (workspaceStore.isOwnerOrAdmin && workspaceStore.activeSlug && options.onCreateProject) {
        e.preventDefault();
        if (isOpen.value) close();
        options.onCreateProject();
      }
      return;
    }

    if (e.shiftKey && key === 't') {
      e.preventDefault();
      if (isOpen.value) close();
      boardStore.toggleTheme();
      return;
    }

    if (key === 'i' || key === 'w' || (!e.shiftKey && key === 't')) {
      pressedKeys.set(key, now);
    }
  }

  if (options.registerGlobalShortcuts) {
    const registration: ShortcutRegistration = {
      onKeydown: handleGlobalKeydown,
      onKeyup: handleGlobalKeyup,
    };
    onMounted(() => {
      if (activeRegistrations.size === 0) {
        window.addEventListener('keydown', dispatchGlobalKeydown);
        window.addEventListener('keyup', dispatchGlobalKeyup);
        window.addEventListener('blur', resetKeyboardTracking);
      }
      activeRegistrations.add(registration);
    });
    onUnmounted(() => {
      activeRegistrations.delete(registration);
      if (activeRegistrations.size === 0) {
        window.removeEventListener('keydown', dispatchGlobalKeydown);
        window.removeEventListener('keyup', dispatchGlobalKeyup);
        window.removeEventListener('blur', resetKeyboardTracking);
        resetKeyboardTracking();
      }
    });
  }

  return {
    isOpen,
    isHydrating,
    open,
    close,
    toggle,
    handleGlobalKeydown,
    handleGlobalKeyup,
  };
}
