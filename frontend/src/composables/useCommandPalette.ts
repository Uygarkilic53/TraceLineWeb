import { ref, onMounted, onUnmounted } from 'vue';
import { useQueryClient, type QueryClient } from '@tanstack/vue-query';
import { getBoard } from '@/api/project';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';

const isOpen = ref(false);
const isHydrating = ref(false);
let activeShortcutListeners = 0;

function isEditableTarget(target: EventTarget | null): boolean {
  if (!target || !(target instanceof HTMLElement)) return false;
  const tag = target.tagName.toUpperCase();
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true;
  return target.isContentEditable;
}

export interface UseCommandPaletteOptions {
  registerGlobalShortcuts?: boolean;
  queryClient?: QueryClient | null;
}

export function useCommandPalette(options: UseCommandPaletteOptions = {}) {
  const boardStore = useBoardStore();
  const workspaceStore = useWorkspaceStore();

  let resolvedQueryClient: QueryClient | null = options.queryClient ?? null;
  if (resolvedQueryClient === null) {
    try {
      resolvedQueryClient = useQueryClient();
    } catch {
      resolvedQueryClient = null;
    }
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
    isOpen.value = true;
    await hydrateActiveBoardIfNeeded();
  }

  function close(): void {
    isOpen.value = false;
  }

  async function toggle(): Promise<void> {
    if (isOpen.value) {
      close();
    } else {
      await open();
    }
  }

  function handleGlobalKeydown(e: KeyboardEvent): void {
    if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      void toggle();
      return;
    }

    if (e.key === 'Escape' && isOpen.value) {
      e.preventDefault();
      close();
      return;
    }

    if (
      e.shiftKey &&
      !e.metaKey &&
      !e.ctrlKey &&
      !e.altKey &&
      e.key.toLowerCase() === 't' &&
      !isEditableTarget(e.target)
    ) {
      e.preventDefault();
      boardStore.toggleTheme();
    }
  }

  if (options.registerGlobalShortcuts) {
    let didAttach = false;
    onMounted(() => {
      if (activeShortcutListeners === 0) {
        window.addEventListener('keydown', handleGlobalKeydown);
      }
      activeShortcutListeners++;
      didAttach = true;
    });
    onUnmounted(() => {
      if (!didAttach) return;
      activeShortcutListeners = Math.max(0, activeShortcutListeners - 1);
      if (activeShortcutListeners === 0) {
        window.removeEventListener('keydown', handleGlobalKeydown);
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
  };
}
