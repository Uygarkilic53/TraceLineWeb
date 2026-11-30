import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import TelemetryPage from '@/pages/telemetry/TelemetryPage.vue';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as telemetryApi from '@/api/telemetry';

vi.mock('@/api/telemetry', () => ({
  getProjectTelemetry: vi.fn(),
  getWorkspaceActivity: vi.fn(),
}));

describe('TelemetryPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it('renders aggregated project telemetry KPIs and paginated/filterable audit log', async () => {
    vi.mocked(telemetryApi.getProjectTelemetry).mockResolvedValue({
      project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
      total_issues: 12,
      total_points: 34,
      by_category: [
        { category: 'completed', count: 6, points: 20 },
        { category: 'started', count: 6, points: 14 },
      ],
      by_priority: [{ priority: 'urgent', count: 3 }],
      wip_utilization: [
        { column_id: 'col-1', name: 'In Progress', category: 'started', issue_count: 6, wip_limit: 8, utilization_pct: 75 },
      ],
      recent_cycles: [],
    });

    vi.mocked(telemetryApi.getWorkspaceActivity).mockResolvedValue({
      items: [
        {
          id: 'log-1',
          entity_type: 'issue',
          action_type: 'ISSUE_CREATED',
          body: 'Created ENG-1',
          created_at: '2026-11-27T10:00:00Z',
          actor: { id: 'u1', full_name: 'Alice Dev', email: 'alice@acme.dev' },
        },
      ],
      total: 30,
      limit: 25,
      offset: 0,
      has_more: true,
    });

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/workspaces/:slug/telemetry', name: 'TelemetryBySlug', component: TelemetryPage },
        { path: '/telemetry', name: 'Telemetry', component: TelemetryPage },
        { path: '/workspaces', name: 'WorkspaceSwitch', component: { template: '<div />' } },
        { path: '/cycles', name: 'Cycles', component: { template: '<div />' } },
        { path: '/board', name: 'Board', component: { template: '<div />' } },
      ],
    });
    await router.push('/workspaces/acme/telemetry');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setWorkspaces([{ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' }]);
    workspaceStore.setCurrentWorkspace(workspaceStore.workspaces[0]);
    workspaceStore.setProjects([{ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null }]);
    workspaceStore.setCurrentProject(workspaceStore.projects[0]);

    const queryClient = new QueryClient();
    const wrapper = mount(TelemetryPage, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    expect(wrapper.text()).toContain('12');
    expect(wrapper.text()).toContain('34 pts');
    expect(wrapper.text()).toContain('50%');
    expect(wrapper.find('[data-testid="audit-log-table"]').text()).toContain('ISSUE_CREATED');
    expect(wrapper.find('[data-testid="audit-log-table"]').text()).toContain('Alice Dev');

    // Pagination Next updates offset to 25
    await wrapper.find('[data-testid="audit-next-btn"]').trigger('click');
    await flushPromises();
    expect(telemetryApi.getWorkspaceActivity).toHaveBeenLastCalledWith(
      'acme',
      expect.objectContaining({ offset: 25, limit: 25 })
    );

    // Search resets offset to 0 and passes q
    await wrapper.find('[data-testid="audit-search-input"]').setValue('ENG-1');
    await flushPromises();
    expect(telemetryApi.getWorkspaceActivity).toHaveBeenLastCalledWith(
      'acme',
      expect.objectContaining({ offset: 0, q: 'ENG-1' })
    );

    // Action filter includes COLUMN_WIP_UPDATED
    const actionSelect = wrapper.find('select[aria-label="Filter by action type"]');
    expect(actionSelect.find('option[value="COLUMN_WIP_UPDATED"]').exists()).toBe(true);
    await actionSelect.setValue('COLUMN_WIP_UPDATED');
    await flushPromises();
    expect(telemetryApi.getWorkspaceActivity).toHaveBeenLastCalledWith(
      'acme',
      expect.objectContaining({ offset: 0, action_type: 'COLUMN_WIP_UPDATED' })
    );
  });
});
