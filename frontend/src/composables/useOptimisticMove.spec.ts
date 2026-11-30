import { describe, it, expect, beforeEach, vi } from 'vitest';
import { setActivePinia, createPinia } from 'pinia';
import { calculateMovePosition, useOptimisticMove } from '@/composables/useOptimisticMove';
import { useBoardStore } from '@/stores/boardStore';
import { useToast } from '@/composables/useToast';
import { ApiError } from '@/api/client';
import * as issueApi from '@/api/issue';
import type { BoardResponse, Issue, IssueDetail } from '@/types/schema';

vi.mock('@/api/issue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/issue')>();
  return {
    ...actual,
    moveIssue: vi.fn(),
  };
});

describe('calculateMovePosition', () => {
  const makeIssue = (id: string, position: number, columnId = 'col-todo'): Issue => ({
    id,
    workspaceId: 'ws-1',
    projectId: 'proj-1',
    columnId,
    number: 1,
    key: `ENG-${id}`,
    title: `Issue ${id}`,
    description: null,
    priority: 'medium',
    assigneeId: null,
    position,
    version: 1,
  });

  it('returns 1000.0 for an empty column', () => {
    expect(calculateMovePosition([], 0)).toBe(1000.0);
  });

  it('returns 1000.0 when the only issue in the column is the moving issue itself', () => {
    const issues = [makeIssue('iss-1', 2000.0)];
    expect(calculateMovePosition(issues, 0, 'iss-1')).toBe(1000.0);
  });

  it('returns first.position / 2.0 when inserting at the top of a column', () => {
    const issues = [makeIssue('iss-1', 1000.0), makeIssue('iss-2', 2000.0)];
    expect(calculateMovePosition(issues, 0)).toBe(500.0);
  });

  it('returns last.position + 1000.0 when inserting at the bottom of a column', () => {
    const issues = [makeIssue('iss-1', 1000.0), makeIssue('iss-2', 2000.0)];
    expect(calculateMovePosition(issues, 2)).toBe(3000.0);
  });

  it('returns (prev.position + next.position) / 2.0 when inserting between two cards', () => {
    const issues = [
      makeIssue('iss-1', 1000.0),
      makeIssue('iss-2', 2000.0),
      makeIssue('iss-3', 3000.0),
    ];
    expect(calculateMovePosition(issues, 1)).toBe(1500.0);
    expect(calculateMovePosition(issues, 2)).toBe(2500.0);
  });

  it('excludes movingIssueId before computing neighbor positions on same-column reorder', () => {
    const issues = [
      makeIssue('iss-1', 1000.0),
      makeIssue('iss-2', 2000.0),
      makeIssue('iss-3', 3000.0),
    ];
    // Moving iss-1 to index 1 in remaining [iss-2(2000), iss-3(3000)] -> between 2000 and 3000 = 2500
    expect(calculateMovePosition(issues, 1, 'iss-1')).toBe(2500.0);
    // Moving iss-3 to index 0 in remaining [iss-1(1000), iss-2(2000)] -> 1000 / 2 = 500
    expect(calculateMovePosition(issues, 0, 'iss-3')).toBe(500.0);
  });
});

describe('useOptimisticMove', () => {
  const boardPayload: BoardResponse = {
    project: {
      id: 'proj-1',
      workspaceId: 'ws-1',
      name: 'Core',
      key: 'ENG',
      description: null,
      issueSeq: 2,
    },
    columns: [
      { id: 'col-todo', name: 'Todo', category: 'unstarted', position: 1000.0, wipLimit: 5 },
      { id: 'col-in-progress', name: 'In Progress', category: 'started', position: 2000.0, wipLimit: 1 },
    ],
    issues: [
      {
        id: 'iss-1',
        workspaceId: 'ws-1',
        projectId: 'proj-1',
        columnId: 'col-todo',
        column_id: 'col-todo',
        number: 1,
        key: 'ENG-1',
        title: 'Task 1',
        description: null,
        priority: 'high',
        assigneeId: null,
        position: 1000.0,
        version: 1,
      },
      {
        id: 'iss-2',
        workspaceId: 'ws-1',
        projectId: 'proj-1',
        columnId: 'col-in-progress',
        column_id: 'col-in-progress',
        number: 2,
        key: 'ENG-2',
        title: 'Task 2',
        description: null,
        priority: 'medium',
        assigneeId: null,
        position: 1000.0,
        version: 3,
      },
    ],
    labels: [],
  };

  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
    useToast().clearAll();
  });

  it('updates boardStore optimistically and commits server version without firing a toast', async () => {
    const store = useBoardStore();
    store.hydrateBoard(boardPayload);
    const toast = useToast();

    const updatedIssue: IssueDetail = {
      ...boardPayload.issues[0],
      columnId: 'col-in-progress',
      column_id: 'col-in-progress',
      position: 2000.0,
      version: 2,
    };

    vi.mocked(issueApi.moveIssue).mockResolvedValueOnce({
      issue: updatedIssue,
      rebalanced: false,
      column_positions: [],
    });

    const { moveIssue } = useOptimisticMove();
    const promise = moveIssue('acme', 'iss-1', 'col-in-progress', 2000.0);

    // Immediately updated optimistically before promise resolves
    expect(store.issuesById['iss-1'].columnId).toBe('col-in-progress');
    expect(store.issuesById['iss-1'].position).toBe(2000.0);

    const ok = await promise;
    expect(ok).toBe(true);
    expect(store.issuesById['iss-1'].version).toBe(2);
    expect(toast.getToasts()).toHaveLength(0);
  });

  it('rolls back immediately and shows error toast on 422 WIP_LIMIT_EXCEEDED', async () => {
    const store = useBoardStore();
    store.hydrateBoard(boardPayload);
    const toast = useToast();

    vi.mocked(issueApi.moveIssue).mockRejectedValueOnce(
      new ApiError("Column 'In Progress' has reached its WIP limit of 1", 'WIP_LIMIT_EXCEEDED', 'req-1', {}, 422)
    );

    const { moveIssue } = useOptimisticMove();
    const ok = await moveIssue('acme', 'iss-1', 'col-in-progress', 2000.0);

    expect(ok).toBe(false);
    expect(store.issuesById['iss-1'].columnId).toBe('col-todo');
    expect(store.issuesById['iss-1'].column_id).toBe('col-todo');
    expect(store.issuesById['iss-1'].position).toBe(1000.0);
    expect(store.issuesById['iss-1'].version).toBe(1);

    const toasts = toast.getToasts();
    expect(toasts).toHaveLength(1);
    expect(toasts[0].type).toBe('error');
    expect(toasts[0].message).toContain('WIP limit of 1');
  });

  it('hydrates current_issue on 409 VERSION_CONFLICT and shows error toast', async () => {
    const store = useBoardStore();
    store.hydrateBoard(boardPayload);
    const toast = useToast();

    const serverIssue: IssueDetail = {
      ...boardPayload.issues[0],
      title: 'Updated remotely',
      columnId: 'col-todo',
      column_id: 'col-todo',
      position: 500.0,
      version: 5,
    };

    vi.mocked(issueApi.moveIssue).mockRejectedValueOnce(
      new ApiError('Version conflict', 'VERSION_CONFLICT', 'req-2', { current_issue: serverIssue }, 409)
    );

    const { moveIssue } = useOptimisticMove();
    const ok = await moveIssue('acme', 'iss-1', 'col-in-progress', 2000.0);

    expect(ok).toBe(false);
    expect(store.issuesById['iss-1'].title).toBe('Updated remotely');
    expect(store.issuesById['iss-1'].position).toBe(500.0);
    expect(store.issuesById['iss-1'].version).toBe(5);
    expect(store.issuesById['iss-1'].columnId).toBe('col-todo');

    const toasts = toast.getToasts();
    expect(toasts).toHaveLength(1);
    expect(toasts[0].type).toBe('error');
  });
});
