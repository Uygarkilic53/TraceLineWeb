import { describe, it, expect, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import CommandPaletteModal from '@/components/CommandPaletteModal.vue';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';

function makeTestRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/board', component: { template: '<div />' } },
      { path: '/w/:slug/projects/:projectId', component: { template: '<div />' } },
      { path: '/workspaces/:slug/cycles', component: { template: '<div />' } },
      { path: '/workspaces/:slug/telemetry', component: { template: '<div />' } },
      { path: '/workspaces', component: { template: '<div />' } },
    ],
  });
}

describe('CommandPaletteModal', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('filters issues/projects/navigation/actions, navigates with ArrowUp/ArrowDown + Enter, and enforces RBAC visibility', async () => {
    const router = makeTestRouter();
    await router.push('/workspaces/acme/cycles');
    await router.isReady();

    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();

    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' });
    workspaceStore.setProjects([
      { id: 'proj-1', workspaceId: 'ws-1', name: 'Core API', key: 'ENG', description: null },
      { id: 'proj-2', workspaceId: 'ws-1', name: 'Web App', key: 'WEB', description: null },
    ]);
    workspaceStore.setCurrentProject(workspaceStore.projects[0]);

    boardStore.hydrateBoard({
      project: workspaceStore.projects[0],
      columns: [{ id: 'col-1', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 1000 }],
      issues: [
        {
          id: 'iss-1',
          columnId: 'col-1',
          number: 1,
          key: 'ENG-1',
          title: 'Fix cycle endpoint',
          description: null,
          priority: 'high',
          assigneeId: null,
          position: 1000,
          version: 1,
        },
        {
          id: 'iss-2',
          columnId: 'col-1',
          number: 2,
          key: 'ENG-2',
          title: 'Add audit log',
          description: null,
          priority: 'medium',
          assigneeId: null,
          position: 2000,
          version: 1,
        },
      ],
      labels: [],
    });

    const wrapper = mount(CommandPaletteModal, {
      props: { isOpen: true },
      global: {
        plugins: [router, [VueQueryPlugin, { queryClient }]],
      },
    });
    await flushPromises();

    // Member can see Create Issue, but NOT Create Project (admin/owner only)
    expect(wrapper.text()).toContain('Create Issue');
    expect(wrapper.text()).not.toContain('Create Project');

    // Viewer cannot see Create Issue or Create Project
    workspaceStore.setCurrentRole('viewer');
    await flushPromises();
    expect(wrapper.text()).not.toContain('Create Issue');

    // Owner sees Create Project
    workspaceStore.setCurrentRole('owner');
    await flushPromises();
    expect(wrapper.text()).toContain('Create Project');

    // Filter by issue key/title and select via ArrowDown + Enter
    const input = wrapper.find('[data-testid="command-palette-input"]');
    await input.setValue('audit log');
    await flushPromises();

    expect(wrapper.text()).toContain('ENG-2');
    expect(wrapper.text()).not.toContain('ENG-1');

    const root = wrapper.find('[data-testid="command-palette-modal"]');
    await root.trigger('keydown', { key: 'ArrowDown' });
    await root.trigger('keydown', { key: 'ArrowUp' });
    await root.trigger('keydown', { key: 'Enter' });
    await flushPromises();

    expect(boardStore.activeIssueId).toBe('iss-2');
    expect(wrapper.emitted('close')).toBeTruthy();
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');
    expect(router.currentRoute.value.query.issue).toBe('iss-2');
  });

  it('matches navigation and action items when searching by shortcut text (e.g. gi, g i, gc, gt, gw)', async () => {
    const router = makeTestRouter();
    await router.push('/workspaces/acme/cycles');
    await router.isReady();

    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();

    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' });
    workspaceStore.setProjects([
      { id: 'proj-1', workspaceId: 'ws-1', name: 'Core API', key: 'ENG', description: null },
    ]);
    workspaceStore.setCurrentProject(workspaceStore.projects[0]);

    const wrapper = mount(CommandPaletteModal, {
      props: { isOpen: true },
      global: {
        plugins: [router, [VueQueryPlugin, { queryClient }]],
      },
    });
    await flushPromises();

    const input = wrapper.find('[data-testid="command-palette-input"]');
    const root = wrapper.find('[data-testid="command-palette-modal"]');

    await input.setValue('gi');
    await flushPromises();
    expect(wrapper.text()).toContain('Go to Issues Board');

    await input.setValue('gc');
    await flushPromises();
    expect(wrapper.text()).toContain('Go to Cycles & Sprints');

    await input.setValue('gt');
    await flushPromises();
    expect(wrapper.text()).toContain('Go to Telemetry & Audit Log');

    await input.setValue('gw');
    await flushPromises();
    expect(wrapper.text()).toContain('Go to Workspaces');

    await input.setValue('shift+t');
    await flushPromises();
    expect(wrapper.text()).toContain('Toggle Theme (Dark / Light)');

    await input.setValue('g i');
    await flushPromises();
    expect(wrapper.text()).toContain('Go to Issues Board');

    await root.trigger('keydown', { key: 'Enter' });
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/w/acme/projects/proj-1');
  });
});
