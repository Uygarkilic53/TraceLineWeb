import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { defineComponent, ref } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import { useCommandPalette } from '@/composables/useCommandPalette';
import AppLayout from '@/layouts/AppLayout.vue';
import CreateIssueModal from '@/components/CreateIssueModal.vue';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as projectApi from '@/api/project';
import * as cycleApi from '@/api/cycle';
import * as workspaceApi from '@/api/workspace';
import type { BoardResponse } from '@/types/schema';

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    getBoard: vi.fn(),
  };
});

vi.mock('@/api/cycle', () => ({
  listCycles: vi.fn().mockResolvedValue([]),
}));

vi.mock('@/api/workspace', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/workspace')>();
  return {
    ...actual,
    getNotifications: vi.fn().mockResolvedValue({ invitations: [] }),
    getWorkspaces: vi.fn().mockResolvedValue([]),
    getWorkspace: vi.fn().mockResolvedValue({ id: 'ws-1', name: 'Acme', slug: 'acme', members: [] }),
    getWorkspaceInvitations: vi.fn().mockResolvedValue([]),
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

function makeTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/board', component: { template: '<div />' } },
      { path: '/w/:slug/projects/:projectId', component: { template: '<div />' } },
      { path: '/workspaces/:slug/board', component: { template: '<div />' } },
      { path: '/workspaces/:slug/cycles', component: { template: '<div />' } },
      { path: '/workspaces/:slug/telemetry', component: { template: '<div />' } },
      { path: '/cycles', component: { template: '<div />' } },
      { path: '/telemetry', component: { template: '<div />' } },
      { path: '/workspaces', component: { template: '<div />' } },
    ],
  });
}

describe('useCommandPalette', () => {
  const mountedWrappers: Array<{ unmount: () => void }> = [];

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(projectApi.getBoard).mockResolvedValue(mockBoard);
    vi.mocked(cycleApi.listCycles).mockResolvedValue([]);
    vi.mocked(workspaceApi.getNotifications).mockResolvedValue({ invitations: [] });
    vi.mocked(workspaceApi.getWorkspaces).mockResolvedValue([]);
    vi.mocked(workspaceApi.getWorkspace).mockResolvedValue({
      id: 'ws-1',
      name: 'Acme',
      slug: 'acme',
      members: [],
    });
    vi.mocked(workspaceApi.getWorkspaceInvitations).mockResolvedValue([]);
    setActivePinia(createPinia());
    const { close } = useCommandPalette({ queryClient: null });
    close();
  });

  afterEach(() => {
    while (mountedWrappers.length > 0) {
      mountedWrappers.pop()?.unmount();
    }
    vi.useRealTimers();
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
    mountedWrappers.push(wrapper);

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

    // Plain lowercase t does NOT toggle theme
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', cancelable: true }));
    expect(boardStore.currentTheme).toBe('dark');

    // Shift+T outside inputs toggles theme
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'T', shiftKey: true, cancelable: true }));
    expect(boardStore.currentTheme).toBe('light');

    wrapper.unmount();
  });

  it('supports all navigation chord shortcuts (G I, G C, G T, G W) in lowercase, uppercase, separated intervals, and simultaneous presses', async () => {
    vi.useFakeTimers();
    const queryClient = new QueryClient();
    const router = makeTestRouter();
    await router.push('/workspaces');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();
    boardStore.setTheme('dark');
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' });
    workspaceStore.setCurrentProject(mockBoard.project);

    const Host = defineComponent({
      setup() {
        const palette = useCommandPalette({ registerGlobalShortcuts: true, queryClient, router });
        return { palette };
      },
      template: '<div><input data-testid="text-input" /></div>',
    });

    const wrapper = mount(Host, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
      attachTo: document.body,
    });
    mountedWrappers.push(wrapper);

    // 1. Lowercase g -> small interval (350ms) -> i goes to Issues Board
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    vi.advanceTimersByTime(350);
    const iEvt = new KeyboardEvent('keydown', { key: 'i', cancelable: true });
    window.dispatchEvent(iEvt);
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'i' }));
    await flushPromises();
    expect(iEvt.defaultPrevented).toBe(true);
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');

    // 2. Lowercase g -> c goes to Cycles & Sprints
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    vi.advanceTimersByTime(200);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'c' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/cycles');

    // 3. Uppercase G -> T (with Shift) goes to Telemetry and does NOT toggle theme
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Shift', shiftKey: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'G', shiftKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'T', shiftKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'G' }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'T' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/telemetry');
    expect(boardStore.currentTheme).toBe('dark');

    // 4. Simultaneous rollover gw (g down, w down before g up) goes to Workspaces
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'w', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'w' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces');

    // 5. Simultaneous press in reverse scan order (i down 20ms before g down while i is still held) goes to Issues Board
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', cancelable: true }));
    vi.advanceTimersByTime(20);
    const gSimEvt = new KeyboardEvent('keydown', { key: 'g', cancelable: true });
    window.dispatchEvent(gSimEvt);
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'i' }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    await flushPromises();
    expect(gSimEvt.defaultPrevented).toBe(true);
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');

    // 6. Released i before g does NOT trigger G I
    await router.push('/workspaces');
    await flushPromises();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'i' }));
    vi.advanceTimersByTime(20);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces');

    // Clear pending g from step 6 by advancing past chord timeout
    vi.advanceTimersByTime(1100);

    // 7. Expired chord (g -> >1000ms -> t) does NOT navigate to telemetry
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    vi.advanceTimersByTime(1100);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 't' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces');

    // 8. Typing g outside then i inside an input clears pending chord and does NOT navigate
    const inputEl = wrapper.find('[data-testid="text-input"]').element as HTMLInputElement;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    inputEl.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', bubbles: true, cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces');

    // 9. When palette is open and focus is not in an input, shortcut executes and closes palette
    await wrapper.vm.palette.open();
    expect(wrapper.vm.palette.isOpen.value).toBe(true);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    await flushPromises();
    expect(wrapper.vm.palette.isOpen.value).toBe(false);
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/cycles');

    // 10. Fallback paths when no project / no slug
    workspaceStore.setCurrentProject(null);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/board');

    workspaceStore.setCurrentWorkspace(null);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/board');

    wrapper.unmount();
  });

  it('supports C and P action shortcuts with RBAC, modifier exclusions, and overlay guards', async () => {
    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' });
    workspaceStore.setCurrentProject(mockBoard.project);

    const onCreateIssue = vi.fn();
    const onCreateProject = vi.fn();
    let overlayOpen = false;

    const Host = defineComponent({
      setup() {
        const palette = useCommandPalette({
          registerGlobalShortcuts: true,
          queryClient,
          onCreateIssue,
          onCreateProject,
          hasOpenOverlay: () => overlayOpen,
        });
        return { palette };
      },
      template: '<div><textarea data-testid="notes"></textarea></div>',
    });

    const wrapper = mount(Host, {
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
      attachTo: document.body,
    });
    mountedWrappers.push(wrapper);

    // Lowercase c triggers Create Issue
    const cEvt = new KeyboardEvent('keydown', { key: 'c', cancelable: true });
    window.dispatchEvent(cEvt);
    expect(cEvt.defaultPrevented).toBe(true);
    expect(onCreateIssue).toHaveBeenCalledTimes(1);

    // Uppercase P triggers Create Project for owner
    const pEvt = new KeyboardEvent('keydown', { key: 'P', shiftKey: true, cancelable: true });
    window.dispatchEvent(pEvt);
    expect(pEvt.defaultPrevented).toBe(true);
    expect(onCreateProject).toHaveBeenCalledTimes(1);

    // Ctrl+C / Cmd+C / Ctrl+P / repeat do NOT trigger shortcuts
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', ctrlKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', metaKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', repeat: true, cancelable: true }));
    expect(onCreateIssue).toHaveBeenCalledTimes(1);
    expect(onCreateProject).toHaveBeenCalledTimes(1);

    // Inside textarea does NOT trigger shortcuts
    const textarea = wrapper.find('[data-testid="notes"]').element as HTMLTextAreaElement;
    textarea.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true, cancelable: true }));
    textarea.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', bubbles: true, cancelable: true }));
    expect(onCreateIssue).toHaveBeenCalledTimes(1);
    expect(onCreateProject).toHaveBeenCalledTimes(1);

    // Overlay open blocks shortcuts
    overlayOpen = true;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', cancelable: true }));
    expect(onCreateIssue).toHaveBeenCalledTimes(1);
    expect(onCreateProject).toHaveBeenCalledTimes(1);
    overlayOpen = false;

    // RBAC: member can create issue, cannot create project
    workspaceStore.setCurrentRole('member');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', cancelable: true }));
    expect(onCreateIssue).toHaveBeenCalledTimes(2);
    expect(onCreateProject).toHaveBeenCalledTimes(1);

    // RBAC: viewer cannot create issue or project
    workspaceStore.setCurrentRole('viewer');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', cancelable: true }));
    expect(onCreateIssue).toHaveBeenCalledTimes(2);
    expect(onCreateProject).toHaveBeenCalledTimes(1);

    wrapper.unmount();
  });

  it('supports reverse simultaneous C+G when C is unavailable and Shift+I/W + Shift+G', async () => {
    vi.useFakeTimers();
    const queryClient = new QueryClient();
    const router = makeTestRouter();
    await router.push('/workspaces');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'viewer' });
    workspaceStore.setCurrentProject(mockBoard.project);

    const Host = defineComponent({
      setup() {
        return useCommandPalette({
          registerGlobalShortcuts: true,
          queryClient,
          router,
          onCreateIssue: vi.fn(),
        });
      },
      template: '<div />',
    });

    const wrapper = mount(Host, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
      attachTo: document.body,
    });
    mountedWrappers.push(wrapper);

    // Viewer cannot create issue, so simultaneous c + g in reverse order navigates to Cycles
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    vi.advanceTimersByTime(20);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'c' }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'g' }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/cycles');

    // Shift+I followed within 100ms by Shift+G navigates to Issues Board
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'I', shiftKey: true, cancelable: true }));
    vi.advanceTimersByTime(20);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'G', shiftKey: true, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'I', shiftKey: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'G', shiftKey: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');

    // Shift+W followed within 100ms by Shift+G navigates to Workspaces
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'W', shiftKey: true, cancelable: true }));
    vi.advanceTimersByTime(20);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'G', shiftKey: true, cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces');

    wrapper.unmount();
  });

  it('wires all global shortcuts end-to-end in mounted AppLayout and suppresses them behind page-local modals', async () => {
    const queryClient = new QueryClient();
    const router = makeTestRouter();
    await router.push('/workspaces');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();
    boardStore.setTheme('dark');
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' });
    workspaceStore.setProjects([mockBoard.project]);
    workspaceStore.setCurrentProject(mockBoard.project);

    const localModalOpen = ref(false);
    const Host = defineComponent({
      components: { AppLayout, CreateIssueModal },
      setup() {
        return { localModalOpen };
      },
      template: `
        <AppLayout>
          <div>Page content</div>
          <CreateIssueModal :is-open="localModalOpen" @close="localModalOpen = false" />
        </AppLayout>
      `,
    });

    const wrapper = mount(Host, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
      attachTo: document.body,
    });
    mountedWrappers.push(wrapper);
    await flushPromises();

    // g -> i navigates to Issues Board
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'i', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');

    // g -> t navigates to Telemetry
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/telemetry');

    // Shift+T toggles theme
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'T', shiftKey: true, cancelable: true }));
    await flushPromises();
    expect(boardStore.currentTheme).toBe('light');

    // c opens AppLayout's CreateIssueModal and hydrates columns into default columnId
    expect(boardStore.columns.length).toBe(0);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', cancelable: true }));
    await flushPromises();
    const dialogs = wrapper.findAll('[role="dialog"][aria-modal="true"]');
    const newIssueDialog = dialogs.find((d) => d.attributes('aria-label') === 'New Issue');
    expect(newIssueDialog).toBeDefined();
    expect(boardStore.columns.length).toBe(1);
    const columnSelect = newIssueDialog!.find('select').element as HTMLSelectElement;
    expect(columnSelect.value).toBe('col-1');

    // While AppLayout's CreateIssueModal is open, shortcuts are suppressed
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'w', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/telemetry');

    // Close CreateIssueModal via Cancel button
    const cancelBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Cancel');
    await cancelBtn!.trigger('click');
    await flushPromises();

    // p opens AppLayout's CreateProjectModal
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', cancelable: true }));
    await flushPromises();
    expect(
      wrapper.findAll('[role="dialog"][aria-modal="true"]').some((d) => d.attributes('aria-label') === 'Create Project')
    ).toBe(true);

    // Close CreateProjectModal
    const cancelProjBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Cancel');
    await cancelProjBtn!.trigger('click');
    await flushPromises();

    // Page-local CreateIssueModal (with aria-modal="true") also blocks global shortcuts
    localModalOpen.value = true;
    await flushPromises();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g', cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'w', cancelable: true }));
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/workspaces/acme/telemetry');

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
