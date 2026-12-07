import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { nextTick } from 'vue';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { VueQueryPlugin } from '@tanstack/vue-query';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import IssueDetailDrawer from '@/components/IssueDetailDrawer.vue';
import * as issueApi from '@/api/issue';
import type { BoardResponse, Column, IssueDetail, WebSocketEventEnvelope } from '@/types/schema';

vi.mock('@/api/issue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/issue')>();
  return {
    ...actual,
    getIssue: vi.fn(),
    updateIssue: vi.fn(),
  };
});

vi.mock('@/api/cycle', () => ({
  listCycles: vi.fn().mockResolvedValue([]),
}));

describe('useBoardStore', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  const mockColumns: Column[] = [
    {
      id: 'col-done',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      name: 'Done',
      category: 'completed',
      position: 4000.0,
      wipLimit: 0,
      createdAt: '2026-11-24T12:00:00Z',
      updatedAt: '2026-11-24T12:00:00Z',
    },
    {
      id: 'col-backlog',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      name: 'Backlog',
      category: 'backlog',
      position: 1000.0,
      wipLimit: 0,
      createdAt: '2026-11-24T12:00:00Z',
      updatedAt: '2026-11-24T12:00:00Z',
    },
    {
      id: 'col-todo',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      name: 'Todo',
      category: 'unstarted',
      position: 2000.0,
      wipLimit: 10,
      createdAt: '2026-11-24T12:00:00Z',
      updatedAt: '2026-11-24T12:00:00Z',
    },
    {
      id: 'col-in-progress',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      name: 'In Progress',
      category: 'started',
      position: 3000.0,
      wipLimit: 5,
      createdAt: '2026-11-24T12:00:00Z',
      updatedAt: '2026-11-24T12:00:00Z',
    },
  ];

  const mockIssues: IssueDetail[] = [
    {
      id: 'iss-1',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-todo',
      number: 1,
      key: 'ENG-1',
      title: 'Setup PostgreSQL connection pooling',
      description: 'Implement pgxpool with max connections limit',
      priority: 'high',
      assigneeId: 'user-alice',
      reporterId: 'user-root',
      position: 2000.0,
      version: 1,
      labels: [],
    },
    {
      id: 'iss-2',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-todo',
      number: 2,
      key: 'ENG-2',
      title: 'Fix Redis PubSub reconnection backoff',
      description: 'Add exponential jitter',
      priority: 'urgent',
      assigneeId: 'user-bob',
      reporterId: 'user-root',
      position: 1000.0,
      version: 1,
      labels: [],
    },
    {
      id: 'iss-3',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-todo',
      number: 3,
      key: 'ENG-3',
      title: 'Build normalized Pinia store',
      description: 'Zero nested issues in column models',
      priority: 'medium',
      assigneeId: 'user-alice',
      reporterId: 'user-root',
      position: 3000.0,
      version: 1,
      labels: [],
    },
    {
      id: 'iss-4',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-in-progress',
      number: 4,
      key: 'ENG-4',
      title: 'Add JWT authentication guard',
      description: 'Verify token header in Echo',
      priority: 'urgent',
      assigneeId: 'user-alice',
      reporterId: 'user-root',
      position: 1000.0,
      version: 2,
      labels: [],
    },
  ];

  const mockBoardPayload: BoardResponse = {
    project: {
      id: 'proj-1',
      workspaceId: 'ws-1',
      name: 'Core Engine',
      key: 'ENG',
      description: 'Consensus engine',
      issueSeq: 4,
      accentColor: '#001F47',
      createdAt: '2026-11-24T12:00:00Z',
      updatedAt: '2026-11-24T12:00:00Z',
    },
    columns: mockColumns,
    issues: mockIssues,
    labels: [],
  };

  it('correctly normalizes board payload into columnsById, columnOrder, and issuesById', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    // Verify columnsById contains all columns
    expect(Object.keys(store.columnsById)).toHaveLength(4);
    expect(store.columnsById['col-backlog']).toBeDefined();
    expect(store.columnsById['col-backlog'].name).toBe('Backlog');

    // Verify columnOrder is sorted strictly by position ASC
    expect(store.columnOrder).toEqual([
      'col-backlog',
      'col-todo',
      'col-in-progress',
      'col-done',
    ]);

    // Verify issuesById contains all issues normalized
    expect(Object.keys(store.issuesById)).toHaveLength(4);
    expect(store.issuesById['iss-1'].title).toBe('Setup PostgreSQL connection pooling');

    // Verify columns do NOT contain nested issues array
    const colAny = store.columnsById['col-todo'] as unknown as Record<string, unknown>;
    expect(colAny['issues']).toBeUndefined();
  });

  it('performs O(1) upsertIssue to add and update issues in place', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    // Add new issue
    const newIssue: IssueDetail = {
      id: 'iss-5',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-backlog',
      number: 5,
      key: 'ENG-5',
      title: 'Optimize Tailwind bundle size',
      description: 'Remove unused fonts',
      priority: 'low',
      assigneeId: null,
      reporterId: 'user-root',
      position: 1000.0,
      version: 1,
      labels: [],
    };

    store.upsertIssue(newIssue);
    expect(store.issuesById['iss-5']).toBeDefined();
    expect(store.issuesById['iss-5'].title).toBe('Optimize Tailwind bundle size');
    expect(Object.keys(store.issuesById)).toHaveLength(5);

    // Update existing issue
    store.upsertIssue({
      ...newIssue,
      title: 'Optimize Tailwind and PostCSS chunks',
      version: 2,
    });

    expect(store.issuesById['iss-5'].title).toBe('Optimize Tailwind and PostCSS chunks');
    expect(store.issuesById['iss-5'].version).toBe(2);
    expect(Object.keys(store.issuesById)).toHaveLength(5);
  });

  it('sorts issues in getIssuesByColumn by position ASC', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    // col-todo has iss-1 (2000), iss-2 (1000), iss-3 (3000)
    const todoIssues = store.getIssuesByColumn('col-todo');

    expect(todoIssues).toHaveLength(3);
    expect(todoIssues[0].id).toBe('iss-2'); // position 1000.0
    expect(todoIssues[0].position).toBe(1000.0);
    expect(todoIssues[1].id).toBe('iss-1'); // position 2000.0
    expect(todoIssues[1].position).toBe(2000.0);
    expect(todoIssues[2].id).toBe('iss-3'); // position 3000.0
    expect(todoIssues[2].position).toBe(3000.0);
  });

  it('filters issues using activeFilters: search query, priority, and assigneeId combinations', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    // 1. Search Query filtering (case-insensitive title match)
    store.setFilter({ searchQuery: 'redis' });
    let results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(1);
    expect(results[0].key).toBe('ENG-2');

    // Search by key
    store.setFilter({ searchQuery: 'ENG-1' });
    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(1);
    expect(results[0].id).toBe('iss-1');

    // 2. Priority filtering
    store.setFilter({ searchQuery: '', priority: 'urgent' });
    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(1);
    expect(results[0].id).toBe('iss-2');

    // 3. Assignee filtering
    store.setFilter({ priority: null, assigneeId: 'user-alice' });
    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(2);
    expect(results.map((i) => i.id)).toEqual(['iss-1', 'iss-3']);

    // 4. Combined filters: assignee = user-alice AND priority = high
    store.setFilter({ priority: 'high', assigneeId: 'user-alice' });
    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(1);
    expect(results[0].id).toBe('iss-1');

    // Combined filters with no match
    store.setFilter({ priority: 'urgent', assigneeId: 'user-alice' });
    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(0);

    // 5. Reset filters restores all column items
    store.resetFilters();
    expect(store.activeFilters.searchQuery).toBe('');
    expect(store.activeFilters.priority).toBeNull();
    expect(store.activeFilters.assigneeId).toBeNull();

    results = store.getIssuesByColumn('col-todo');
    expect(results).toHaveLength(3);
  });

  it('optimisticMoveIssue updates columnId and position in O(1) and returns rollback snapshot', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    const snapshot = store.optimisticMoveIssue('iss-1', 'col-in-progress', 2000.0);
    expect(snapshot).toEqual({
      issueId: 'iss-1',
      previousColumnId: 'col-todo',
      previousPosition: 2000.0,
      previousVersion: 1,
      previousColumnName: undefined,
      previousColumnCategory: undefined,
    });

    expect(store.issuesById['iss-1'].columnId).toBe('col-in-progress');
    expect(store.issuesById['iss-1'].column_id).toBe('col-in-progress');
    expect(store.issuesById['iss-1'].position).toBe(2000.0);
    expect(store.issuesById['iss-1'].columnName).toBe('In Progress');
    expect(store.getIssuesByColumn('col-in-progress').map((i) => i.id)).toEqual(['iss-4', 'iss-1']);
    expect(store.getIssuesByColumn('col-todo').map((i) => i.id)).toEqual(['iss-2', 'iss-3']);
  });

  it('commitMoveIssue applies rebalanced column_positions in O(1)', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    store.optimisticMoveIssue('iss-1', 'col-todo', 1000.00001);
    store.commitMoveIssue({
      issue: {
        ...mockIssues[0],
        position: 1000.0,
        version: 2,
      },
      rebalanced: true,
      column_positions: [
        { issue_id: 'iss-2', position: 1000.0, version: 2 },
        { issue_id: 'iss-1', position: 2000.0, version: 2 },
        { issue_id: 'iss-3', position: 3000.0, version: 2 },
      ],
    });

    expect(store.issuesById['iss-2'].position).toBe(1000.0);
    expect(store.issuesById['iss-2'].version).toBe(2);
    expect(store.issuesById['iss-1'].position).toBe(2000.0);
    expect(store.issuesById['iss-1'].version).toBe(2);
    expect(store.issuesById['iss-3'].position).toBe(3000.0);
    expect(store.issuesById['iss-3'].version).toBe(2);
  });

  it('rollbackMoveIssue restores exact previous state on 422/409/network failure', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    const snapshot = store.optimisticMoveIssue('iss-4', 'col-done', 1000.0);
    expect(snapshot).not.toBeNull();
    expect(store.issuesById['iss-4'].columnId).toBe('col-done');

    store.rollbackMoveIssue(snapshot!);
    expect(store.issuesById['iss-4'].columnId).toBe('col-in-progress');
    expect(store.issuesById['iss-4'].column_id).toBe('col-in-progress');
    expect(store.issuesById['iss-4'].position).toBe(1000.0);
    expect(store.issuesById['iss-4'].version).toBe(2);
  });

  it('handles ISSUE_CREATED, ISSUE_MOVED, ISSUE_UPDATED, and BOARD_REBALANCED in O(1)', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    const createdIssue: IssueDetail = {
      id: 'iss-5',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      column_id: 'col-backlog',
      columnId: 'col-backlog',
      number: 5,
      key: 'ENG-5',
      title: 'Realtime issue from teammate',
      description: 'Created over WS',
      priority: 'high',
      assignee_id: null,
      assigneeId: null,
      position: 500.0,
      version: 1,
      labels: [],
    };

    const createdEvent: WebSocketEventEnvelope<'ISSUE_CREATED', { issue: IssueDetail }> = {
      event: 'ISSUE_CREATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-bob',
      client_mutation_id: 'mut-remote-1',
      timestamp: '2026-11-25T16:45:00Z',
      data: { issue: createdIssue },
    };
    store.handleRealtimeEvent(createdEvent);
    expect(store.issuesById['iss-5']).toBeDefined();
    expect(store.issuesById['iss-5'].title).toBe('Realtime issue from teammate');
    expect(store.issuesById['iss-5'].columnName).toBe('Backlog');

    const movedEvent: WebSocketEventEnvelope<
      'ISSUE_MOVED',
      { issue: IssueDetail; issue_id: string; column_id: string; position: number; version: number }
    > = {
      event: 'ISSUE_MOVED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-bob',
      client_mutation_id: 'mut-remote-2',
      timestamp: '2026-11-25T16:45:01Z',
      data: {
        issue: {
          ...createdIssue,
          column_id: 'col-in-progress',
          columnId: 'col-in-progress',
          position: 1500.0,
          version: 2,
        },
        issue_id: 'iss-5',
        column_id: 'col-in-progress',
        position: 1500.0,
        version: 2,
      },
    };
    store.handleRealtimeEvent(movedEvent);
    expect(store.issuesById['iss-5'].columnId).toBe('col-in-progress');
    expect(store.issuesById['iss-5'].columnName).toBe('In Progress');
    expect(store.issuesById['iss-5'].position).toBe(1500.0);
    expect(store.issuesById['iss-5'].version).toBe(2);

    const updatedEvent: WebSocketEventEnvelope<
      'ISSUE_UPDATED',
      { issue: IssueDetail; changed_fields: string[] }
    > = {
      event: 'ISSUE_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-bob',
      client_mutation_id: 'mut-remote-3',
      timestamp: '2026-11-25T16:45:02Z',
      data: {
        issue: {
          ...createdIssue,
          column_id: 'col-in-progress',
          columnId: 'col-in-progress',
          title: 'Updated remotely via WS',
          priority: 'urgent',
          position: 1500.0,
          version: 3,
        },
        changed_fields: ['title', 'priority'],
      },
    };
    store.handleRealtimeEvent(updatedEvent);
    expect(store.issuesById['iss-5'].title).toBe('Updated remotely via WS');
    expect(store.issuesById['iss-5'].priority).toBe('urgent');
    expect(store.issuesById['iss-5'].version).toBe(3);

    const rebalancedEvent: WebSocketEventEnvelope<
      'BOARD_REBALANCED',
      {
        column_id: string;
        positions: Array<{ issue_id: string; position: number; version: number }>;
      }
    > = {
      event: 'BOARD_REBALANCED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-bob',
      client_mutation_id: null,
      timestamp: '2026-11-25T16:45:03Z',
      data: {
        column_id: 'col-todo',
        positions: [
          { issue_id: 'iss-2', position: 1000.0, version: 4 },
          { issue_id: 'iss-1', position: 2000.0, version: 4 },
          { issue_id: 'iss-3', position: 3000.0, version: 4 },
        ],
      },
    };
    store.handleRealtimeEvent(rebalancedEvent);
    expect(store.issuesById['iss-2'].position).toBe(1000.0);
    expect(store.issuesById['iss-2'].version).toBe(4);
    expect(store.issuesById['iss-1'].version).toBe(4);
    expect(store.issuesById['iss-3'].version).toBe(4);
  });

  it('deduplicates local echo via pendingMutations without triggering lastRemoteIssueUpdate and auto-expires leaked IDs', () => {
    vi.useFakeTimers();
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);
    store.setActiveIssue('iss-1');

    store.trackMutation('mut-local-1');
    expect(store.pendingMutations.has('mut-local-1')).toBe(true);

    store.handleRealtimeEvent({
      event: 'ISSUE_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-alice',
      client_mutation_id: 'mut-local-1',
      timestamp: '2026-11-25T16:46:00Z',
      data: {
        issue: {
          ...mockIssues[0],
          title: 'Local optimistic echo',
          version: 9,
        },
        changed_fields: ['title'],
      },
    });

    expect(store.pendingMutations.has('mut-local-1')).toBe(false);
    expect(store.issuesById['iss-1'].version).toBe(9);
    expect(store.lastRemoteIssueUpdate).toBeNull();

    // Verify 30s auto-expiry prevents Set leaks
    store.trackMutation('mut-never-acked');
    expect(store.pendingMutations.has('mut-never-acked')).toBe(true);
    vi.advanceTimersByTime(30_000);
    expect(store.pendingMutations.has('mut-never-acked')).toBe(false);
  });

  it('emits lastRemoteIssueUpdate for activeIssueId on remote update and preserves dirty draft in IssueDetailDrawer', async () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);
    store.setActiveIssue('iss-1');

    const workspaceStore = useWorkspaceStore();
    workspaceStore.setCurrentWorkspace({
      id: 'ws-1',
      name: 'Alpha',
      slug: 'alpha',
      role: 'member',
    });

    const initialIssue = mockIssues[0];
    const remoteUpdatedIssue: IssueDetail = {
      ...initialIssue,
      title: 'Teammate remote title',
      description: 'Teammate remote description',
      version: 5,
    };

    vi.mocked(issueApi.getIssue)
      .mockResolvedValueOnce({
        issue: initialIssue,
        activity_logs: [],
      })
      .mockResolvedValueOnce({
        issue: remoteUpdatedIssue,
        activity_logs: [
          {
            id: 'log-1',
            action_type: 'ISSUE_UPDATED',
            created_at: '2026-11-25T16:47:00Z',
            metadata: { updated_fields: ['title'] },
          },
        ],
      })
      .mockResolvedValueOnce({
        issue: remoteUpdatedIssue,
        activity_logs: [
          {
            id: 'log-1',
            action_type: 'ISSUE_UPDATED',
            created_at: '2026-11-25T16:47:00Z',
            metadata: { updated_fields: ['title'] },
          },
        ],
      });

    const wrapper = mount(IssueDetailDrawer, {
      props: { issueId: 'iss-1' },
      global: { plugins: [VueQueryPlugin] },
    });

    await flushPromises();
    await nextTick();

    // User edits title locally so drawer is dirty
    const titleInput = wrapper.find('#issue-drawer-title');
    expect(titleInput.exists()).toBe(true);
    await titleInput.setValue('My unsaved draft title');

    // Teammate updates the active issue remotely
    store.handleRealtimeEvent({
      event: 'ISSUE_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-bob',
      client_mutation_id: 'mut-teammate-99',
      timestamp: '2026-11-25T16:47:00Z',
      data: {
        issue: remoteUpdatedIssue,
        changed_fields: ['title'],
      },
    });

    await nextTick();
    await flushPromises();

    // Store emits lastRemoteIssueUpdate
    expect(store.lastRemoteIssueUpdate?.issueId).toBe('iss-1');
    expect(store.lastRemoteIssueUpdate?.issue.version).toBe(5);

    // Dirty draft must NOT be overwritten, and teammate reload banner must appear
    expect((titleInput.element as HTMLInputElement).value).toBe('My unsaved draft title');
    expect(wrapper.text()).toContain('Updated just now by a teammate — Reload');

    // Clicking Reload loads latest version and syncs form fields
    const reloadBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Reload');
    expect(reloadBtn).toBeDefined();
    await reloadBtn!.trigger('click');
    await flushPromises();

    expect((wrapper.find('#issue-drawer-title').element as HTMLInputElement).value).toBe(
      'Teammate remote title'
    );
    expect(wrapper.text()).not.toContain('Updated just now by a teammate — Reload');
  });

  it('tracks hydratedProjectId, viewMode, cycleId filter, filteredIssues, and explicit null cycleId unassignment', () => {
    const store = useBoardStore();
    expect(store.hydratedProjectId).toBeNull();
    expect(store.viewMode).toBe('board');

    store.hydrateBoard({
      project: {
        id: 'proj-42',
        workspaceId: 'ws-1',
        name: 'Core',
        key: 'ENG',
        description: '',
        createdAt: '',
        updatedAt: '',
      },
      columns: mockColumns,
      issues: [
        { ...mockIssues[0], cycleId: 'cyc-1', cycle_id: 'cyc-1' },
        { ...mockIssues[1], cycleId: 'cyc-2', cycle_id: 'cyc-2' },
        { ...mockIssues[2], cycleId: null, cycle_id: null },
      ],
      labels: [],
    });

    expect(store.hydratedProjectId).toBe('proj-42');
    expect(store.filteredIssues.map((i) => i.id)).toEqual(['iss-2', 'iss-1', 'iss-3']);

    store.setCycleFilter('cyc-1');
    expect(store.filteredIssues.map((i) => i.id)).toEqual(['iss-1']);
    expect(store.getIssuesByColumn('col-todo').map((i) => i.id)).toEqual(['iss-1']);

    store.setViewMode('list');
    expect(store.viewMode).toBe('list');

    // Explicit null cycle_id clears both camelCase and snake_case cycle fields
    store.upsertIssue({ ...mockIssues[0], cycle_id: null, cycleId: undefined });
    expect(store.issuesById['iss-1'].cycleId).toBeNull();
    expect(store.issuesById['iss-1'].cycle_id).toBeNull();

    store.resetFilters();
    expect(store.activeFilters.cycleId).toBeNull();
  });

  it('handles COMMENT_CREATED, COMMENT_UPDATED, and COMMENT_DELETED WS envelopes', () => {
    const store = useBoardStore();
    store.trackMutation('mut-local-1');

    store.handleRealtimeEvent({
      event: 'COMMENT_CREATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-2',
      client_mutation_id: 'mut-remote-1',
      timestamp: '2026-11-27T12:00:00Z',
      data: {
        issue_id: 'iss-1',
        comment: { id: 'cmt-1', issue_id: 'iss-1', body: 'Remote comment' },
      },
    });
    expect(store.lastCommentEvent?.type).toBe('COMMENT_CREATED');
    expect(store.lastCommentEvent?.issueId).toBe('iss-1');
    expect(store.lastCommentEvent?.comment?.id).toBe('cmt-1');
    expect(store.lastCommentEvent?.isLocalEcho).toBe(false);

    store.handleRealtimeEvent({
      event: 'COMMENT_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-1',
      client_mutation_id: 'mut-local-1',
      timestamp: '2026-11-27T12:01:00Z',
      data: {
        issue_id: 'iss-1',
        comment: { id: 'cmt-1', issue_id: 'iss-1', body: 'Updated comment' },
      },
    });
    expect(store.lastCommentEvent?.type).toBe('COMMENT_UPDATED');
    expect(store.lastCommentEvent?.isLocalEcho).toBe(true);

    store.handleRealtimeEvent({
      event: 'COMMENT_DELETED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-2',
      client_mutation_id: null,
      timestamp: '2026-11-27T12:02:00Z',
      data: {
        issue_id: 'iss-1',
        comment_id: 'cmt-1',
      },
    });
    expect(store.lastCommentEvent?.type).toBe('COMMENT_DELETED');
    expect(store.lastCommentEvent?.commentId).toBe('cmt-1');
  });

  it('updates columnsById[id].wipLimit via updateColumn and COLUMN_UPDATED WS event including 0 reset', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    expect(store.columnsById['col-todo'].wipLimit).toBe(10);
    expect(store.columnsById['col-in-progress'].wipLimit).toBe(5);

    store.updateColumn({
      ...mockColumns[2],
      wipLimit: 4,
      wip_limit: 4,
    });
    expect(store.columnsById['col-todo'].wipLimit).toBe(4);
    expect(store.columnsById['col-todo'].wip_limit).toBe(4);

    // Remote COLUMN_UPDATED event updates wipLimit in place
    store.handleRealtimeEvent({
      event: 'COLUMN_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: 'mut-col-1',
      timestamp: '2026-11-30T10:00:00Z',
      data: {
        column: {
          ...mockColumns[3],
          wipLimit: 2,
          wip_limit: 2,
        },
      },
    });
    expect(store.columnsById['col-in-progress'].wipLimit).toBe(2);

    // Simulate backend JSON where wipLimit is omitted due to Go omitempty when wip_limit === 0
    store.handleRealtimeEvent({
      event: 'COLUMN_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: 'mut-col-2',
      timestamp: '2026-11-30T10:01:00Z',
      data: {
        column: {
          id: 'col-in-progress',
          workspace_id: 'ws-1',
          project_id: 'proj-1',
          name: 'In Progress',
          category: 'started',
          position: 3000.0,
          wip_limit: 0,
        },
      },
    });
    expect(store.columnsById['col-in-progress'].wipLimit).toBe(0);
    expect(store.columnsById['col-in-progress'].wip_limit).toBe(0);
  });

  it('removes issues on ISSUE_ARCHIVED and ISSUE_DELETED and restores on ISSUE_RESTORED', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);
    store.setActiveIssue('iss-1');

    store.handleRealtimeEvent({
      event: 'ISSUE_ARCHIVED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: 'mut-arch',
      timestamp: '2026-12-07T12:00:00Z',
      data: { issue_id: 'iss-1' },
    });
    expect(store.issuesById['iss-1']).toBeUndefined();
    expect(store.activeIssueId).toBeNull();

    store.handleRealtimeEvent({
      event: 'ISSUE_RESTORED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: 'mut-rest',
      timestamp: '2026-12-07T12:01:00Z',
      data: {
        issue: {
          ...mockIssues[0],
          version: 2,
          archivedAt: null,
        },
      },
    });
    expect(store.issuesById['iss-1']).toBeDefined();
    expect(store.issuesById['iss-1'].version).toBe(2);

    store.handleRealtimeEvent({
      event: 'ISSUE_DELETED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: 'mut-del',
      timestamp: '2026-12-07T12:02:00Z',
      data: { issue_id: 'iss-1' },
    });
    expect(store.issuesById['iss-1']).toBeUndefined();
  });

  it('hydrates workspace labels and filters issues by labelIds', () => {
    const store = useBoardStore();
    store.hydrateBoard({
      ...mockBoardPayload,
      labels: [
        { id: 'lbl-2', workspaceId: 'ws-1', name: 'Frontend', color_hex: '#3b82f6' },
        { id: 'lbl-1', workspaceId: 'ws-1', name: 'Backend', colorHex: '#ef4444' },
      ],
      issues: [
        {
          ...mockIssues[0],
          labels: [{ id: 'lbl-1', name: 'Backend', colorHex: '#ef4444' }],
        },
        {
          ...mockIssues[1],
          labels: [{ id: 'lbl-2', name: 'Frontend', color_hex: '#3b82f6' }],
        },
      ],
    });

    // Sorted alphabetically by name
    expect(store.labels.map((l) => l.name)).toEqual(['Backend', 'Frontend']);

    store.setLabelFilter(['lbl-2']);
    expect(store.filteredIssues.map((i) => i.id)).toEqual(['iss-2']);
    expect(store.getIssuesByColumn('col-todo').map((i) => i.id)).toEqual(['iss-2']);
    expect(store.getIssuesByColumn('col-in-progress')).toEqual([]);

    store.upsertLabel({ id: 'lbl-3', workspaceId: 'ws-1', name: 'API', colorHex: '#10b981' });
    expect(store.labelsById['lbl-3']).toBeDefined();

    store.removeLabel('lbl-2');
    expect(store.labelsById['lbl-2']).toBeUndefined();
    expect(store.activeFilters.labelIds).toEqual([]);
  });

  it('re-sorts columnOrder on updateColumn position change and removes columns on COLUMN_DELETED', () => {
    const store = useBoardStore();
    store.hydrateBoard(mockBoardPayload);

    // Initially: col-backlog (1000), col-todo (2000), col-in-progress (3000), col-done (4000)
    expect(store.columnOrder).toEqual(['col-backlog', 'col-todo', 'col-in-progress', 'col-done']);

    // Move col-done ahead of col-todo via COLUMN_UPDATED
    store.handleRealtimeEvent({
      event: 'COLUMN_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: null,
      timestamp: '2026-12-07T14:00:00Z',
      data: {
        column: {
          ...mockColumns[0],
          position: 1500,
        },
      },
    });
    expect(store.columnOrder).toEqual(['col-backlog', 'col-done', 'col-todo', 'col-in-progress']);

    // Remove col-done via COLUMN_DELETED
    store.handleRealtimeEvent({
      event: 'COLUMN_DELETED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'user-owner',
      client_mutation_id: null,
      timestamp: '2026-12-07T14:05:00Z',
      data: { column_id: 'col-done' },
    });
    expect(store.columnsById['col-done']).toBeUndefined();
    expect(store.columnOrder).toEqual(['col-backlog', 'col-todo', 'col-in-progress']);
  });
});
