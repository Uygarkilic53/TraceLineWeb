import { describe, it, expect, beforeEach, vi } from 'vitest';
import { defineComponent } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import { useCommandPalette } from '@/composables/useCommandPalette';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as projectApi from '@/api/project';
import type { BoardResponse } from '@/types/schema';

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    getBoard: vi.fn(),
  };
});

const mockBoard: BoardResponse = {
  project: {
    id: 'proj-1',
    workspaceId: 'ws-1',
    name: 'Engine',
    key: 'ENG',
    description: null,
    createdAt: '',
    updatedAt: '',
  },
  columns: [
    {
      id: 'col-1',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      name: 'Todo',
      category: 'unstarted',
      position: 1000,
    },
  ],
  issues: [
    {
      id: 'iss-1',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-1',
      number: 1,
      key: 'ENG-1',
      title: 'Hydrated issue',
      description: null,
      priority: 'high',
      assigneeId: null,
      position: 1000,
      version: 1,
    },
  ],
  labels: [],
};

describe('useCommandPalette', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
    const { close } = useCommandPalette({ queryClient: null });
    close();
  });

  it('toggles on Cmd/Ctrl+K with preventDefault, closes on Escape, and handles Shift+T ignoring inputs', async () => {
    const queryClient = new QueryClient();
    const boardStore = useBoardStore();
    boardStore.setTheme('dark');

    const Host = defineComponent({
      setup() {
        const palette = useCommandPalette({ registerGlobalShortcuts: true, queryClient });
        return { palette };
      },
      template: '<div><input data-testid="text-input" /></div>',
    });

    const wrapper = mount(Host, {
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
      attachTo: document.body,
    });

    const cmdK = new KeyboardEvent('keydown', { key: 'k', metaKey: true, cancelable: true });
    window.dispatchEvent(cmdK);
    await flushPromises();
    expect(cmdK.defaultPrevented).toBe(true);
    expect(wrapper.vm.palette.isOpen.value).toBe(true);

    const esc = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true });
    window.dispatchEvent(esc);
    expect(wrapper.vm.palette.isOpen.value).toBe(false);

    // Shift+T inside an input does NOT toggle theme
    const inputEl = wrapper.find('[data-testid="text-input"]').element as HTMLInputElement;
    inputEl.dispatchEvent(new KeyboardEvent('keydown', { key: 'T', shiftKey: true, bubbles: true }));
    expect(boardStore.currentTheme).toBe('dark');

    // Shift+T outside inputs toggles theme
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'T', shiftKey: true, cancelable: true }));
    expect(boardStore.currentTheme).toBe('light');

    wrapper.unmount();
  });

  it('lazily hydrates board data when opened on a non-board route and skips refetch when already hydrated', async () => {
    vi.mocked(projectApi.getBoard).mockResolvedValue(mockBoard);

    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' });
    workspaceStore.setCurrentProject(mockBoard.project);

    const palette = useCommandPalette({ queryClient });
    expect(boardStore.hydratedProjectId).toBeNull();

    await palette.open();
    expect(projectApi.getBoard).toHaveBeenCalledTimes(1);
    expect(projectApi.getBoard).toHaveBeenCalledWith('acme', 'proj-1');
    expect(boardStore.hydratedProjectId).toBe('proj-1');
    expect(boardStore.issuesById['iss-1']?.title).toBe('Hydrated issue');

    palette.close();
    await palette.open();
    expect(projectApi.getBoard).toHaveBeenCalledTimes(1);
  });
});
