import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { setActivePinia, createPinia } from 'pinia';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import IssueDetailDrawer from '@/components/IssueDetailDrawer.vue';
import { useAuthStore } from '@/stores/authStore';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as issueApi from '@/api/issue';
import * as cycleApi from '@/api/cycle';
import type { CycleWithStats, IssueDetail } from '@/types/schema';

vi.mock('@/api/issue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/issue')>();
  return {
    ...actual,
    getIssue: vi.fn(),
    updateIssue: vi.fn(),
    archiveIssue: vi.fn(),
    restoreIssue: vi.fn(),
    deleteIssue: vi.fn(),
    createComment: vi.fn(),
    updateComment: vi.fn(),
    deleteComment: vi.fn(),
  };
});

vi.mock('@/api/cycle', () => ({
  listCycles: vi.fn(),
}));

const baseStats = {
  total_issues: 0,
  completed_issues: 0,
  started_issues: 0,
  unstarted_issues: 0,
  backlog_issues: 0,
  canceled_issues: 0,
  total_points: 0,
  completed_points: 0,
  completion_rate: 0,
};

const mockCycles: CycleWithStats[] = [
  { id: 'cyc-active', name: 'Sprint 10', status: 'active', stats: baseStats },
  { id: 'cyc-completed', name: 'Sprint 9', status: 'completed', stats: baseStats },
];

const mockIssue: IssueDetail = {
  id: 'iss-1',
  workspaceId: 'ws-1',
  projectId: 'proj-1',
  columnId: 'col-1',
  cycleId: null,
  number: 1,
  key: 'ENG-1',
  title: 'Cycle assignment test',
  description: 'Testing cycle dropdown',
  priority: 'high',
  assigneeId: null,
  position: 1000,
  version: 2,
  labels: [],
};

describe('IssueDetailDrawer (Phase 4A & 4B)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  it('disables completed cycles in selector and calls updateIssue with OCC version when assigning cycle', async () => {
    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();

    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' });
    workspaceStore.setCurrentProject({ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null });
    boardStore.hydrateBoard({
      project: workspaceStore.currentProject!,
      columns: [{ id: 'col-1', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 1000 }],
      issues: [mockIssue],
      labels: [],
    });

    vi.mocked(cycleApi.listCycles).mockResolvedValue(mockCycles);
    vi.mocked(issueApi.getIssue).mockResolvedValue({
      issue: mockIssue,
      comments: [],
      activity_logs: [],
    });
    vi.mocked(issueApi.updateIssue).mockResolvedValue({
      ...mockIssue,
      cycleId: 'cyc-active',
      cycle_id: 'cyc-active',
      version: 3,
    });

    const wrapper = mount(IssueDetailDrawer, {
      props: { issueId: 'iss-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });

    await flushPromises();

    const cycleSelect = wrapper.find('#issue-drawer-cycle');
    expect(cycleSelect.exists()).toBe(true);

    const options = cycleSelect.findAll('option');
    const completedOption = options.find((o) => o.element.value === 'cyc-completed');
    const activeOption = options.find((o) => o.element.value === 'cyc-active');
    expect(completedOption?.attributes('disabled')).toBeDefined();
    expect(activeOption?.attributes('disabled')).toBeUndefined();

    await cycleSelect.setValue('cyc-active');
    await flushPromises();

    expect(issueApi.updateIssue).toHaveBeenCalledWith(
      'acme',
      'iss-1',
      expect.objectContaining({
        cycle_id: 'cyc-active',
        version: 2,
      })
    );
  });

  it('merges comments & activity chronologically, posts comments, and enforces author/admin/viewer permissions', async () => {
    const queryClient = new QueryClient();
    const authStore = useAuthStore();
    const workspaceStore = useWorkspaceStore();

    authStore.setSession('jwt', {
      id: 'usr-me',
      email: 'me@acme.dev',
      fullName: 'Me User',
      avatarUrl: null,
      createdAt: '',
      updatedAt: '',
    });
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' });
    workspaceStore.setCurrentProject({ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null });

    vi.mocked(cycleApi.listCycles).mockResolvedValue([]);
    vi.mocked(issueApi.getIssue).mockResolvedValue({
      issue: mockIssue,
      comments: [
        {
          id: 'cmt-mine',
          issue_id: 'iss-1',
          author_id: 'usr-me',
          body: 'My comment',
          created_at: '2026-11-27T10:05:00Z',
          updated_at: '2026-11-27T10:05:00Z',
          author: { id: 'usr-me', full_name: 'Me User', email: 'me@acme.dev' },
        },
        {
          id: 'cmt-other',
          issue_id: 'iss-1',
          author_id: 'usr-other',
          body: 'Teammate comment',
          created_at: '2026-11-27T10:02:00Z',
          updated_at: '2026-11-27T10:02:00Z',
          author: { id: 'usr-other', full_name: 'Other User', email: 'other@acme.dev' },
        },
      ],
      activity_logs: [
        {
          id: 'log-1',
          action_type: 'ISSUE_CREATED',
          created_at: '2026-11-27T10:00:00Z',
          metadata: { column_name: 'Todo' },
        },
      ],
    });
    vi.mocked(issueApi.createComment).mockResolvedValue({
      id: 'cmt-new',
      issue_id: 'iss-1',
      author_id: 'usr-me',
      body: 'New note',
      created_at: '2026-11-27T10:10:00Z',
      updated_at: '2026-11-27T10:10:00Z',
      author: { id: 'usr-me', full_name: 'Me User', email: 'me@acme.dev' },
    });

    const wrapper = mount(IssueDetailDrawer, {
      props: { issueId: 'iss-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    // Chronological order: log-1 (10:00) -> cmt-other (10:02) -> cmt-mine (10:05)
    const commentCards = wrapper.findAll('[data-testid="timeline-comment-item"]');
    expect(commentCards).toHaveLength(2);
    expect(commentCards[0].text()).toContain('Teammate comment');
    expect(commentCards[1].text()).toContain('My comment');

    // Member sees edit/delete ONLY on own comment, not teammate's comment
    expect(commentCards[0].find('[data-testid="edit-comment-btn"]').exists()).toBe(false);
    expect(commentCards[0].find('[data-testid="delete-comment-btn"]').exists()).toBe(false);
    expect(commentCards[1].find('[data-testid="edit-comment-btn"]').exists()).toBe(true);
    expect(commentCards[1].find('[data-testid="delete-comment-btn"]').exists()).toBe(true);

    // Admin sees delete on teammate's comment, still no edit
    workspaceStore.setCurrentRole('admin');
    await flushPromises();
    expect(commentCards[0].find('[data-testid="edit-comment-btn"]').exists()).toBe(false);
    expect(commentCards[0].find('[data-testid="delete-comment-btn"]').exists()).toBe(true);

    // Post a new comment
    await wrapper.find('[data-testid="comment-composer-input"]').setValue('New note');
    await wrapper.find('[data-testid="post-comment-btn"]').trigger('click');
    await flushPromises();
    expect(issueApi.createComment).toHaveBeenCalledWith(
      'acme',
      'iss-1',
      expect.objectContaining({ body: 'New note' })
    );

    // Viewer mode hides composer & edit/delete actions
    workspaceStore.setCurrentRole('viewer');
    await flushPromises();
    expect(wrapper.find('[data-testid="comment-composer-input"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="edit-comment-btn"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="delete-comment-btn"]').exists()).toBe(false);
  });

  it('supports archiving with Undo toast, restoring archived issues, and RBAC-gated permanent delete', async () => {
    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();

    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' });
    workspaceStore.setCurrentProject({ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null });
    boardStore.hydrateBoard({
      project: workspaceStore.currentProject!,
      columns: [{ id: 'col-1', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 1000 }],
      issues: [mockIssue],
      labels: [],
    });

    vi.mocked(cycleApi.listCycles).mockResolvedValue([]);
    vi.mocked(issueApi.getIssue).mockResolvedValue({
      issue: mockIssue,
      comments: [],
      activity_logs: [],
    });
    vi.mocked(issueApi.archiveIssue).mockResolvedValue({
      ...mockIssue,
      version: 3,
      archivedAt: '2026-12-07T12:00:00Z',
    });
    vi.mocked(issueApi.deleteIssue).mockResolvedValue({
      message: 'Issue permanently deleted.',
      issue_id: 'iss-1',
    });

    const wrapper = mount(IssueDetailDrawer, {
      props: { issueId: 'iss-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    // Member sees Archive, does NOT see Delete Permanently
    expect(wrapper.find('[data-testid="drawer-archive-issue-btn"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="drawer-delete-issue-btn"]').exists()).toBe(false);

    await wrapper.find('[data-testid="drawer-archive-issue-btn"]').trigger('click');
    await flushPromises();

    expect(issueApi.archiveIssue).toHaveBeenCalledWith(
      'acme',
      'iss-1',
      expect.objectContaining({ version: 2 })
    );
    expect(boardStore.issuesById['iss-1']).toBeUndefined();
    expect(wrapper.emitted('close')).toBeTruthy();

    // Owner sees Delete Permanently and can confirm deletion
    workspaceStore.setCurrentRole('owner');
    await flushPromises();
    expect(wrapper.find('[data-testid="drawer-delete-issue-btn"]').exists()).toBe(true);

    await wrapper.find('[data-testid="drawer-delete-issue-btn"]').trigger('click');
    expect(wrapper.find('[data-testid="drawer-delete-confirm-modal"]').text()).toContain('ENG-1');

    await wrapper.find('[data-testid="drawer-confirm-delete-btn"]').trigger('click');
    await flushPromises();
    expect(issueApi.deleteIssue).toHaveBeenCalledWith('acme', 'iss-1', expect.any(String));
  });

  it('updates story points, due date, and label assignments with OCC version', async () => {
    const queryClient = new QueryClient();
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();

    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role: 'member' });
    workspaceStore.setCurrentProject({ id: 'proj-1', workspaceId: 'ws-1', name: 'Core', key: 'ENG', description: null });
    boardStore.hydrateBoard({
      project: workspaceStore.currentProject!,
      columns: [{ id: 'col-1', projectId: 'proj-1', name: 'Todo', category: 'unstarted', position: 1000 }],
      issues: [mockIssue],
      labels: [
        { id: 'lbl-1', workspaceId: 'ws-1', name: 'Bug', colorHex: '#ef4444' },
        { id: 'lbl-2', workspaceId: 'ws-1', name: 'UI', colorHex: '#3b82f6' },
      ],
    });

    vi.mocked(cycleApi.listCycles).mockResolvedValue([]);
    vi.mocked(issueApi.getIssue)
      .mockResolvedValueOnce({
        issue: mockIssue,
        comments: [],
        activity_logs: [],
      })
      .mockResolvedValueOnce({
        issue: {
          ...mockIssue,
          estimatePoints: 5,
          estimate_points: 5,
          version: 3,
        },
        comments: [],
        activity_logs: [],
      })
      .mockResolvedValueOnce({
        issue: {
          ...mockIssue,
          estimatePoints: 5,
          dueDate: '2026-12-20',
          due_date: '2026-12-20',
          version: 4,
        },
        comments: [],
        activity_logs: [],
      })
      .mockResolvedValueOnce({
        issue: {
          ...mockIssue,
          estimatePoints: 5,
          dueDate: '2026-12-20',
          labels: [{ id: 'lbl-1', name: 'Bug', colorHex: '#ef4444' }],
          version: 5,
        },
        comments: [],
        activity_logs: [],
      });
    vi.mocked(issueApi.updateIssue)
      .mockResolvedValueOnce({
        ...mockIssue,
        estimatePoints: 5,
        estimate_points: 5,
        version: 3,
      })
      .mockResolvedValueOnce({
        ...mockIssue,
        estimatePoints: 5,
        dueDate: '2026-12-20',
        due_date: '2026-12-20',
        version: 4,
      })
      .mockResolvedValueOnce({
        ...mockIssue,
        estimatePoints: 5,
        dueDate: '2026-12-20',
        labels: [{ id: 'lbl-1', name: 'Bug', colorHex: '#ef4444' }],
        version: 5,
      });

    const wrapper = mount(IssueDetailDrawer, {
      props: { issueId: 'iss-1' },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });
    await flushPromises();

    const pointsSelect = wrapper.find('#issue-drawer-points');
    await pointsSelect.setValue('5');
    await flushPromises();
    expect(issueApi.updateIssue).toHaveBeenNthCalledWith(
      1,
      'acme',
      'iss-1',
      expect.objectContaining({
        version: 2,
        estimate_points: 5,
      })
    );

    const dueInput = wrapper.find('#issue-drawer-due-date');
    await dueInput.setValue('2026-12-20');
    await flushPromises();
    expect(issueApi.updateIssue).toHaveBeenNthCalledWith(
      2,
      'acme',
      'iss-1',
      expect.objectContaining({
        version: 3,
        due_date: '2026-12-20',
      })
    );

    const bugBtn = wrapper.findAll('button').find((b) => b.text().trim() === 'Bug');
    expect(bugBtn).toBeDefined();
    await bugBtn!.trigger('click');
    await flushPromises();
    expect(issueApi.updateIssue).toHaveBeenNthCalledWith(
      3,
      'acme',
      'iss-1',
      expect.objectContaining({
        version: 4,
        label_ids: ['lbl-1'],
      })
    );
  });
});
