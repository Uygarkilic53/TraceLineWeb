import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import BoardPage from '@/pages/board/BoardPage.vue';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as projectApi from '@/api/project';
import * as cycleApi from '@/api/cycle';
import * as issueApi from '@/api/issue';
import type { BoardResponse, Column, IssueDetail, WorkspaceRole } from '@/types/schema';

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    getBoard: vi.fn(),
    updateColumnWipLimit: vi.fn(),
  };
});

vi.mock('@/api/issue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/issue')>();
  return {
    ...actual,
    moveIssue: vi.fn(),
  };
});

vi.mock('@/api/cycle', () => ({
  listCycles: vi.fn().mockResolvedValue([]),
}));

vi.mock('@/composables/useWebSocket', () => ({
  useWebSocket: vi.fn(),
}));

const mockBoard: BoardResponse = {
  project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
  columns: [
    { id: 'col-1', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 1000 },
  ],
  issues: [
    {
      id: 'iss-1',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-1',
      cycleId: 'cyc-1',
      number: 1,
      key: 'ENG-1',
      title: 'Alpha task',
      description: null,
      priority: 'urgent',
      assigneeId: null,
      position: 1000,
      version: 1,
    },
    {
      id: 'iss-2',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-1',
      cycleId: null,
      number: 2,
      key: 'ENG-2',
      title: 'Beta task',
      description: null,
      priority: 'low',
      assigneeId: null,
      position: 2000,
      version: 1,
    },
  ],
  labels: [],
};

describe('BoardPage View Toggle & Filters', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it('toggles between Board and List views reusing boardStore filters', async () => {
    vi.mocked(projectApi.getBoard).mockResolvedValue(mockBoard);
    vi.mocked(cycleApi.listCycles).mockResolvedValue([
      {
        id: 'cyc-1',
        name: 'Sprint 1',
        status: 'active',
        stats: {
          total_issues: 1,
          completed_issues: 0,
          started_issues: 0,
          unstarted_issues: 1,
          backlog_issues: 0,
          canceled_issues: 0,
          total_points: 0,
          completed_points: 0,
          completion_rate: 0,
        },
      },
    ]);

    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/w/:slug/projects/:projectId', component: BoardPage }],
    });
    await router.push('/w/acme/projects/proj-1');
    await router.isReady();

    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();
    workspaceStore.setWorkspaces([{ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'owner' }]);
    workspaceStore.setCurrentWorkspace(workspaceStore.workspaces[0]);
    workspaceStore.setProjects([mockBoard.project]);
    workspaceStore.setCurrentProject(mockBoard.project);

    const queryClient = new QueryClient();
    const wrapper = mount(BoardPage, {
      global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    // Initially board view
    expect(wrapper.find('[data-testid="issues-list-table"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('ENG-1');
    expect(wrapper.text()).toContain('ENG-2');

    // Switch to List view
    await wrapper.find('[data-testid="view-mode-list"]').trigger('click');
    await flushPromises();
    const table = wrapper.find('[data-testid="issues-list-table"]');
    expect(table.exists()).toBe(true);
    expect(table.text()).toContain('Alpha task');
    expect(table.text()).toContain('Beta task');

    // Apply cycle filter and verify list table updates from boardStore
    boardStore.setCycleFilter('cyc-1');
    await flushPromises();
    expect(table.text()).toContain('Alpha task');
    expect(table.text()).not.toContain('Beta task');
  });
});

function buildPaginatedIssues(columnId: string, count: number): IssueDetail[] {
  return Array.from({ length: count }, (_, idx) => {
    const num = idx + 1;
    return {
      id: `iss-${num}`,
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId,
      cycleId: null,
      number: num,
      key: `ENG-${num}`,
      title: `Task ${num}`,
      description: null,
      priority: 'medium',
      assigneeId: null,
      position: num * 1000,
      version: 1,
    };
  });
}

async function mountBoardWithRole(role: WorkspaceRole, board: BoardResponse) {
  vi.mocked(projectApi.getBoard).mockResolvedValue(board);

  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/w/:slug/projects/:projectId', component: BoardPage }],
  });
  await router.push('/w/acme/projects/proj-1');
  await router.isReady();

  const workspaceStore = useWorkspaceStore();
  workspaceStore.setWorkspaces([{ id: 'ws-1', name: 'Acme', slug: 'acme', role }]);
  workspaceStore.setCurrentWorkspace(workspaceStore.workspaces[0]);
  workspaceStore.setProjects([board.project]);
  workspaceStore.setCurrentProject(board.project);

  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidateSpy = vi.spyOn(queryClient, 'invalidateQueries');

  const wrapper = mount(BoardPage, {
    global: { plugins: [router, [VueQueryPlugin, { queryClient }]] },
  });
  await flushPromises();

  return { wrapper, router, queryClient, invalidateSpy, boardStore: useBoardStore() };
}

describe('BoardPage Owner-Only WIP Limit Editor & Column Pagination', () => {
  const baseColumns: Column[] = [
    { id: 'col-backlog', projectId: 'proj-1', name: 'Backlog', category: 'backlog', position: 1000, wipLimit: 0 },
    { id: 'col-todo', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 2000, wipLimit: 0 },
    { id: 'col-in-progress', projectId: 'proj-1', name: 'In Progress', category: 'started', position: 3000, wipLimit: 3 },
    { id: 'col-done', projectId: 'proj-1', name: 'Done', category: 'completed', position: 4000, wipLimit: 0 },
  ];

  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it('allows owner to edit and save independent WIP limits for Todo and In Progress', async () => {
    const board: BoardResponse = {
      project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
      columns: baseColumns,
      issues: [],
      labels: [],
    };

    vi.mocked(projectApi.updateColumnWipLimit)
      .mockResolvedValueOnce({ ...baseColumns[1], wipLimit: 4, wip_limit: 4 })
      .mockResolvedValueOnce({ ...baseColumns[2], wipLimit: 0, wip_limit: 0 });

    const { wrapper, boardStore, invalidateSpy } = await mountBoardWithRole('owner', board);

    const todoTrigger = wrapper.find('[data-testid="wip-limit-trigger-col-todo"]');
    const inProgTrigger = wrapper.find('[data-testid="wip-limit-trigger-col-in-progress"]');
    expect(todoTrigger.exists()).toBe(true);
    expect(inProgTrigger.exists()).toBe(true);
    expect(todoTrigger.text()).toContain('Limit');
    expect(inProgTrigger.text()).toContain('Limit: 3');

    // Open Todo WIP popover, verify validation on negative value, then save 4
    await todoTrigger.trigger('click');
    const todoInput = wrapper.find('[data-testid="wip-limit-input-col-todo"]');
    expect(todoInput.exists()).toBe(true);

    await todoInput.setValue(-1);
    await wrapper.find('[data-testid="wip-limit-save-col-todo"]').trigger('click');
    expect(projectApi.updateColumnWipLimit).not.toHaveBeenCalled();

    await todoInput.setValue(4);
    await wrapper.find('[data-testid="wip-limit-save-col-todo"]').trigger('click');
    await flushPromises();

    expect(projectApi.updateColumnWipLimit).toHaveBeenNthCalledWith(
      1,
      'acme',
      'proj-1',
      'col-todo',
      4,
      expect.any(String)
    );
    expect(boardStore.columnsById['col-todo'].wipLimit).toBe(4);
    expect(boardStore.columnsById['col-in-progress'].wipLimit).toBe(3);
    expect(wrapper.find('[data-testid="wip-limit-trigger-col-todo"]').text()).toContain('Limit: 4');
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['telemetry'] });
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ['activity'] });

    // Edit In Progress independently via Enter key to reset to 0 (unlimited)
    await inProgTrigger.trigger('click');
    const inProgInput = wrapper.find('[data-testid="wip-limit-input-col-in-progress"]');
    await inProgInput.setValue(0);
    await inProgInput.trigger('keydown.enter');
    await flushPromises();

    expect(projectApi.updateColumnWipLimit).toHaveBeenNthCalledWith(
      2,
      'acme',
      'proj-1',
      'col-in-progress',
      0,
      expect.any(String)
    );
    expect(boardStore.columnsById['col-in-progress'].wipLimit).toBe(0);
    expect(wrapper.find('[data-testid="wip-limit-trigger-col-in-progress"]').text()).toBe('Limit');

    // Escape closes open popover cleanly without saving
    await wrapper.find('[data-testid="wip-limit-trigger-col-done"]').trigger('click');
    expect(wrapper.find('[data-testid="wip-limit-popover-col-done"]').exists()).toBe(true);
    await wrapper.find('[data-testid="wip-limit-input-col-done"]').trigger('keydown.escape');
    expect(wrapper.find('[data-testid="wip-limit-popover-col-done"]').exists()).toBe(false);
  });

  it.each(['admin', 'member', 'viewer'] as WorkspaceRole[])(
    'hides WIP editor trigger for %s and shows read-only WIP badge only when wipLimit > 0',
    async (role) => {
      const board: BoardResponse = {
        project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
        columns: baseColumns,
        issues: [],
        labels: [],
      };

      const { wrapper } = await mountBoardWithRole(role, board);

      expect(wrapper.find('[data-testid="wip-limit-trigger-col-todo"]').exists()).toBe(false);
      expect(wrapper.find('[data-testid="wip-limit-trigger-col-in-progress"]').exists()).toBe(false);
      expect(wrapper.find('[data-testid="wip-limit-badge-col-todo"]').exists()).toBe(false);
      expect(wrapper.find('[data-testid="wip-limit-badge-col-in-progress"]').text()).toContain('Limit: 3');
    }
  );

  it('paginates columns at 6 issues per page, supports Next/Prev, clamps on shrink, and resets on filter or project change', async () => {
    const board: BoardResponse = {
      project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
      columns: baseColumns,
      issues: buildPaginatedIssues('col-backlog', 13),
      labels: [],
    };

    const { wrapper, router, boardStore } = await mountBoardWithRole('owner', board);

    const backlogCol = wrapper.find('[data-testid="board-column-col-backlog"]');
    expect(wrapper.find('[data-testid="column-issue-count-col-backlog"]').text()).toBe('13');
    expect(backlogCol.findAll('[data-testid^="issue-card-"]')).toHaveLength(6);
    expect(backlogCol.text()).toContain('ENG-1');
    expect(backlogCol.text()).toContain('ENG-6');
    expect(backlogCol.text()).not.toContain('ENG-7');

    expect(wrapper.find('[data-testid="column-pagination-col-backlog"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="column-pagination-col-todo"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 1 / 3');

    // Page 2
    await wrapper.find('[data-testid="col-page-next-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 2 / 3');
    expect(backlogCol.findAll('[data-testid^="issue-card-"]')).toHaveLength(6);
    expect(backlogCol.text()).toContain('ENG-7');
    expect(backlogCol.text()).toContain('ENG-12');
    expect(backlogCol.text()).not.toContain('ENG-6');

    // Page 3 (1 remaining issue)
    await wrapper.find('[data-testid="col-page-next-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 3 / 3');
    expect(backlogCol.findAll('[data-testid^="issue-card-"]')).toHaveLength(1);
    expect(backlogCol.text()).toContain('ENG-13');

    // Clamp automatically when issues shrink from 13 (3 pages) down to 7 (2 pages)
    for (let i = 8; i <= 13; i++) {
      delete boardStore.issuesById[`iss-${i}`];
    }
    await flushPromises();
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 2 / 2');
    expect(backlogCol.findAll('[data-testid^="issue-card-"]')).toHaveLength(1);
    expect(backlogCol.text()).toContain('ENG-7');

    // Prev returns to Page 1
    await wrapper.find('[data-testid="col-page-prev-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 1 / 2');

    // Advance to Page 2, then change filter -> resets to Page 1
    await wrapper.find('[data-testid="col-page-next-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 2 / 2');
    boardStore.setFilter({ searchQuery: 'Task' });
    await flushPromises();
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 1 / 2');

    // Advance to Page 2, then switch project -> resets to Page 1
    await wrapper.find('[data-testid="col-page-next-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 2 / 2');
    vi.mocked(projectApi.getBoard).mockResolvedValueOnce({
      ...board,
      project: { id: 'proj-2', workspaceId: 'ws-1', name: 'Web', key: 'WEB', description: null },
    });
    await router.push('/w/acme/projects/proj-2');
    await flushPromises();
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 1 / 3');
  });

  it('computes global fractional position when dragging and dropping on page 2 of a paginated column', async () => {
    const board: BoardResponse = {
      project: { id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null },
      columns: baseColumns,
      issues: buildPaginatedIssues('col-backlog', 8),
      labels: [],
    };

    vi.mocked(issueApi.moveIssue).mockResolvedValue({
      issue: { ...board.issues[7], position: 6500, version: 2 },
      rebalanced: false,
      column_positions: [],
    });

    const { wrapper } = await mountBoardWithRole('owner', board);

    // Navigate to Page 2 (iss-7 at global idx 6 pos 7000, iss-8 at global idx 7 pos 8000)
    await wrapper.find('[data-testid="col-page-next-col-backlog"]').trigger('click');
    expect(wrapper.find('[data-testid="col-page-indicator-col-backlog"]').text()).toBe('Page 2 / 2');

    const card8 = wrapper.find('[data-testid="issue-card-iss-8"]');
    const card7 = wrapper.find('[data-testid="issue-card-iss-7"]');
    expect(card7.exists()).toBe(true);
    expect(card8.exists()).toBe(true);

    vi.spyOn(card7.element as HTMLElement, 'getBoundingClientRect').mockReturnValue({
      top: 100,
      height: 80,
      bottom: 180,
      left: 0,
      right: 200,
      width: 200,
      x: 0,
      y: 100,
      toJSON: () => ({}),
    });

    await card8.trigger('dragstart');
    // Hover over upper half of card7 -> insert before card7 (global index 6, between iss-6@6000 and iss-7@7000)
    await card7.trigger('dragover', { clientY: 110 });
    await wrapper.find('[data-testid="board-column-col-backlog"]').trigger('drop');
    await flushPromises();

    expect(issueApi.moveIssue).toHaveBeenCalledWith(
      'acme',
      'iss-8',
      expect.objectContaining({
        target_column_id: 'col-backlog',
        new_position: 6500,
      })
    );
  });
});
