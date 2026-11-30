import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import CycleSprintPage from '@/pages/cycle/CycleSprintPage.vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as cycleApi from '@/api/cycle';
import * as issueApi from '@/api/issue';
import type { CycleWithStats } from '@/types/schema';

vi.mock('@/api/cycle', () => ({
  listCycles: vi.fn(),
  createCycle: vi.fn(),
  getCycle: vi.fn(),
  updateCycle: vi.fn(),
  deleteCycle: vi.fn(),
}));

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    getBoard: vi.fn().mockResolvedValue({
      project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
      columns: [],
      issues: [],
      labels: [],
    }),
  };
});

vi.mock('@/api/issue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/issue')>();
  return {
    ...actual,
    updateIssue: vi.fn(),
  };
});

const upcomingCycle: CycleWithStats = {
  id: 'cyc-1',
  name: 'Sprint 25',
  status: 'upcoming',
  stats: {
    total_issues: 1,
    completed_issues: 0,
    started_issues: 1,
    unstarted_issues: 0,
    backlog_issues: 0,
    canceled_issues: 0,
    total_points: 5,
    completed_points: 0,
    completion_rate: 0,
  },
};

describe('CycleSprintPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it('renders cycles from API, starts an upcoming cycle, and unassigns an issue', async () => {
    vi.mocked(cycleApi.listCycles).mockResolvedValue([upcomingCycle]);
    vi.mocked(cycleApi.getCycle).mockResolvedValue({
      cycle: upcomingCycle,
      issues: [
        {
          id: 'iss-1',
          columnId: 'col-1',
          cycleId: 'cyc-1',
          number: 1,
          key: 'ENG-1',
          title: 'Sprint issue 1',
          description: null,
          priority: 'high',
          assigneeId: null,
          position: 1000,
          version: 1,
          columnName: 'In Progress',
        },
      ],
    });
    vi.mocked(cycleApi.updateCycle).mockResolvedValue({
      ...upcomingCycle,
      status: 'active',
    });
    vi.mocked(issueApi.updateIssue).mockResolvedValue({
      id: 'iss-1',
      columnId: 'col-1',
      cycleId: null,
      number: 1,
      key: 'ENG-1',
      title: 'Sprint issue 1',
      description: null,
      priority: 'high',
      assigneeId: null,
      position: 1000,
      version: 2,
    });

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/workspaces/:slug/cycles', name: 'CyclesBySlug', component: CycleSprintPage },
        { path: '/cycles', name: 'Cycles', component: CycleSprintPage },
        { path: '/workspaces', name: 'WorkspaceSwitch', component: { template: '<div />' } },
        { path: '/telemetry', name: 'Telemetry', component: { template: '<div />' } },
        { path: '/board', name: 'Board', component: { template: '<div />' } },
      ],
    });
    await router.push('/workspaces/acme/cycles');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setWorkspaces([{ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' }]);
    workspaceStore.setCurrentWorkspace(workspaceStore.workspaces[0]);
    workspaceStore.setProjects([{ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null }]);
    workspaceStore.setCurrentProject(workspaceStore.projects[0]);

    const queryClient = new QueryClient();
    const wrapper = mount(CycleSprintPage, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    expect(wrapper.text()).toContain('Sprint 25');
    expect(wrapper.text()).toContain('ENG-1');

    // Start cycle (upcoming -> active)
    await wrapper.find('[data-testid="start-cycle-btn"]').trigger('click');
    await flushPromises();
    expect(cycleApi.updateCycle).toHaveBeenCalledWith('acme', 'cyc-1', { status: 'active' });

    // Unassign issue from cycle
    const unassignBtn = wrapper.find('button[title="Remove from cycle"]');
    await unassignBtn.trigger('click');
    await flushPromises();
    expect(issueApi.updateIssue).toHaveBeenCalledWith(
      'acme',
      'iss-1',
      expect.objectContaining({ cycle_id: null, version: 1 })
    );
  });
});
