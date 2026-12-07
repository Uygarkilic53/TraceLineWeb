<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useQuery, useQueryClient } from '@tanstack/vue-query';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { useBoardStore } from '@/stores/boardStore';
import { useAuthStore } from '@/stores/authStore';
import { useToast } from '@/composables/useToast';
import { ApiError } from '@/api/client';
import {
  getIssue as apiGetIssue,
  updateIssue as apiUpdateIssue,
  archiveIssue as apiArchiveIssue,
  restoreIssue as apiRestoreIssue,
  deleteIssue as apiDeleteIssue,
  createComment as apiCreateComment,
  updateComment as apiUpdateComment,
  deleteComment as apiDeleteComment,
} from '@/api/issue';
import { listCycles } from '@/api/cycle';
import { createLabel as apiCreateLabel } from '@/api/workspace';
import { generateClientMutationId } from '@/composables/useOptimisticMove';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type {
  IssueDetail,
  ActivityLog,
  Comment,
  CycleWithStats,
  Priority,
  MemberDetail,
  UpdateIssueRequest,
} from '@/types/schema';
import {
  X,
  Copy,
  Lock,
  User as UserIcon,
  Clock,
  Calendar,
  Layers,
  AlertTriangle,
  RefreshCw,
  Save,
  RotateCcw,
  MessageSquare,
  Send,
  Pencil,
  Trash2,
  Check,
  Archive,
  ArchiveRestore,
  Tag,
} from 'lucide-vue-next';

const props = defineProps<{
  issueId: string | null;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const workspaceStore = useWorkspaceStore();
const boardStore = useBoardStore();
const authStore = useAuthStore();
const toast = useToast();
const queryClient = useQueryClient();

const isLoading = ref(false);
const isSaving = ref(false);
const isArchiving = ref(false);
const isRestoring = ref(false);
const isDeleteModalOpen = ref(false);
const isDeleting = ref(false);
const issueData = ref<IssueDetail | null>(null);
const comments = ref<Comment[]>([]);
const activityLogs = ref<ActivityLog[]>([]);
const timelineFilter = ref<'all' | 'comments' | 'activity'>('all');

// Comment composer & inline edit state
const newCommentBody = ref('');
const isPostingComment = ref(false);
const editingCommentId = ref<string | null>(null);
const editingCommentBody = ref('');
const busyCommentId = ref<string | null>(null);

// Editable form fields
const editTitle = ref('');
const editDescription = ref('');
const selectedColumnId = ref('');
const selectedPriority = ref<Priority>('none');
const selectedAssigneeId = ref('');
const selectedCycleId = ref('');
const selectedEstimatePoints = ref('');
const selectedDueDate = ref('');
const selectedLabelIds = ref<string[]>([]);
const showInlineNewLabel = ref(false);
const newLabelName = ref('');
const newLabelColor = ref('#4F46E5');
const isCreatingLabel = ref(false);
const labelError = ref<string | null>(null);
const titleValidationError = ref<string | null>(null);

const pointOptions = [1, 2, 3, 5, 8, 13, 21];
const labelColorPresets = ['#4F46E5', '#10B981', '#F59E0B', '#EF4444', '#8B5CF6', '#06B6D4'];

const activeProjectId = computed(
  () => issueData.value?.projectId || issueData.value?.project_id || workspaceStore.currentProject?.id || ''
);

const { data: projectCycles } = useQuery({
  queryKey: computed(() => ['cycles', workspaceStore.activeSlug, activeProjectId.value]),
  queryFn: () => listCycles(workspaceStore.activeSlug, activeProjectId.value),
  enabled: computed(() => !!props.issueId && !!workspaceStore.activeSlug && !!activeProjectId.value),
});

const cyclesList = computed<CycleWithStats[]>(() => projectCycles.value || []);

// OCC 409 Conflict state & non-destructive remote update banner state
const hasConflict = ref(false);
const conflictServerIssue = ref<IssueDetail | null>(null);
const hasRemoteUpdate = ref(false);

const priorityOptions: Array<{ value: Priority; label: string }> = [
  { value: 'urgent', label: 'Urgent' },
  { value: 'high', label: 'High' },
  { value: 'medium', label: 'Medium' },
  { value: 'low', label: 'Low' },
  { value: 'none', label: 'None' },
];

const isViewer = computed(() => workspaceStore.currentRole === 'viewer');
const canEdit = computed(
  () =>
    workspaceStore.currentRole === 'owner' ||
    workspaceStore.currentRole === 'admin' ||
    workspaceStore.currentRole === 'member'
);
const isArchived = computed(() => Boolean(issueData.value?.archivedAt || issueData.value?.archived_at));

const issueKey = computed(() => {
  if (issueData.value?.key) return issueData.value.key;
  if (issueData.value?.number) return `ENG-${issueData.value.number}`;
  return '';
});

const isTextDirty = computed(() => {
  if (!issueData.value) return false;
  return (
    editTitle.value !== issueData.value.title ||
    editDescription.value !== (issueData.value.description ?? '')
  );
});

const priorityColorClass = computed(() => {
  const p = issueData.value?.priority;
  switch (p) {
    case 'urgent':
      return 'text-error bg-error-container/20 border-error/30';
    case 'high':
      return 'text-amber-400 bg-amber-400/10 border-amber-400/30';
    case 'medium':
      return 'text-primary bg-primary-container/20 border-primary/30';
    case 'low':
      return 'text-secondary bg-secondary/10 border-secondary/30';
    default:
      return 'text-outline bg-surface-container border-outline/30';
  }
});

function getMemberId(member: MemberDetail): string {
  return member.user_id || member.userId || member.id;
}

function getMemberLabel(member: MemberDetail): string {
  return member.fullName || member.full_name || member.email;
}

function resolveMemberName(userId: unknown): string {
  if (typeof userId !== 'string' || !userId) return 'Unassigned';
  const match = workspaceStore.members.find((m) => getMemberId(m) === userId);
  return match ? getMemberLabel(match) : 'Teammate';
}

function toDateInputValue(raw?: string | null): string {
  if (!raw) return '';
  if (/^\d{4}-\d{2}-\d{2}/.test(raw)) return raw.slice(0, 10);
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return '';
  return d.toISOString().slice(0, 10);
}

function syncFormFields(issue: IssueDetail): void {
  editTitle.value = issue.title;
  editDescription.value = issue.description ?? '';
  selectedColumnId.value = issue.columnId || issue.column_id || '';
  selectedPriority.value = issue.priority || 'none';
  selectedAssigneeId.value = issue.assigneeId ?? issue.assignee_id ?? '';
  selectedCycleId.value = issue.cycleId ?? issue.cycle_id ?? '';
  const pts = issue.estimatePoints ?? issue.estimate_points;
  selectedEstimatePoints.value = pts !== null && pts !== undefined ? String(pts) : '';
  selectedDueDate.value = toDateInputValue(issue.dueDate ?? issue.due_date ?? null);
  selectedLabelIds.value = (issue.labels || []).map((l) => l.id);
  titleValidationError.value = null;
}

function resetDropdownFields(issue: IssueDetail): void {
  selectedColumnId.value = issue.columnId || issue.column_id || '';
  selectedPriority.value = issue.priority || 'none';
  selectedAssigneeId.value = issue.assigneeId ?? issue.assignee_id ?? '';
  selectedCycleId.value = issue.cycleId ?? issue.cycle_id ?? '';
  const pts = issue.estimatePoints ?? issue.estimate_points;
  selectedEstimatePoints.value = pts !== null && pts !== undefined ? String(pts) : '';
  selectedDueDate.value = toDateInputValue(issue.dueDate ?? issue.due_date ?? null);
  selectedLabelIds.value = (issue.labels || []).map((l) => l.id);
}

async function refreshTimeline(id: string): Promise<void> {
  const slug = workspaceStore.activeSlug;
  if (!slug) return;
  try {
    const res = await apiGetIssue(slug, id);
    issueData.value = res.issue;
    comments.value = res.comments || [];
    activityLogs.value = res.activity_logs || res.activityLogs || [];
    boardStore.upsertIssue(res.issue);
  } catch {
    // Keep existing data if background timeline refresh fails
  }
}

async function loadIssueDetails(id: string): Promise<void> {
  const slug = workspaceStore.activeSlug;
  if (!slug) return;

  hasConflict.value = false;
  conflictServerIssue.value = null;
  hasRemoteUpdate.value = false;
  titleValidationError.value = null;

  // Use cached store issue initially if available
  const cached = boardStore.issuesById[id];
  if (cached) {
    const detail: IssueDetail = {
      ...cached,
      key: cached.key || `ENG-${cached.number}`,
    };
    issueData.value = detail;
    syncFormFields(detail);
  }

  if (workspaceStore.members.length === 0) {
    workspaceStore.fetchWorkspaceDetails(slug).catch(() => {});
  }

  isLoading.value = true;
  try {
    const res = await apiGetIssue(slug, id);
    issueData.value = res.issue;
    comments.value = res.comments || [];
    activityLogs.value = res.activity_logs || res.activityLogs || [];
    syncFormFields(res.issue);
    boardStore.upsertIssue(res.issue);
  } catch (err: unknown) {
    toast.error(err instanceof Error ? err.message : 'Failed to load issue details');
  } finally {
    isLoading.value = false;
  }
}

watch(
  () => props.issueId,
  (newId) => {
    if (newId) {
      editingCommentId.value = null;
      newCommentBody.value = '';
      loadIssueDetails(newId);
    } else {
      issueData.value = null;
      comments.value = [];
      activityLogs.value = [];
      editingCommentId.value = null;
      newCommentBody.value = '';
      hasConflict.value = false;
      conflictServerIssue.value = null;
      hasRemoteUpdate.value = false;
      titleValidationError.value = null;
      isDeleteModalOpen.value = false;
      boardStore.clearRemoteIssueUpdate();
    }
  },
  { immediate: true }
);

watch(
  () => boardStore.lastCommentEvent,
  (evt) => {
    if (!evt || !props.issueId || evt.issueId !== props.issueId) return;
    if (evt.type === 'COMMENT_CREATED' && evt.comment) {
      const exists = comments.value.some((c) => c.id === evt.comment!.id);
      if (!exists) {
        comments.value = [...comments.value, evt.comment];
      }
    } else if (evt.type === 'COMMENT_UPDATED' && evt.comment) {
      comments.value = comments.value.map((c) => (c.id === evt.comment!.id ? evt.comment! : c));
    } else if (evt.type === 'COMMENT_DELETED' && evt.commentId) {
      comments.value = comments.value.filter((c) => c.id !== evt.commentId);
    }
    boardStore.clearCommentEvent(props.issueId);
  }
);

watch(
  () => boardStore.lastRemoteIssueUpdate,
  async (remoteUpdate) => {
    if (!remoteUpdate || !props.issueId || remoteUpdate.issueId !== props.issueId) {
      return;
    }

    const slug = workspaceStore.activeSlug;
    if (slug) {
      void queryClient.invalidateQueries({ queryKey: ['issue', slug, props.issueId] });
    }

    if (isTextDirty.value) {
      hasRemoteUpdate.value = true;
      if (slug) {
        try {
          const res = await apiGetIssue(slug, props.issueId);
          activityLogs.value = res.activity_logs || res.activityLogs || [];
        } catch {
          // Keep existing timeline if background refresh fails
        }
      }
      return;
    }

    hasRemoteUpdate.value = false;
    issueData.value = remoteUpdate.issue;
    syncFormFields(remoteUpdate.issue);
    boardStore.clearRemoteIssueUpdate(props.issueId);
    await refreshTimeline(props.issueId);
  }
);

async function saveUpdate(
  payload: Omit<UpdateIssueRequest, 'version'>,
  options: { syncAllFields?: boolean } = {}
): Promise<boolean> {
  const slug = workspaceStore.activeSlug;
  if (!slug || !issueData.value || !canEdit.value) return false;

  const clientMutationId = generateClientMutationId();
  boardStore.trackMutation(clientMutationId);
  isSaving.value = true;
  try {
    const updated = await apiUpdateIssue(slug, issueData.value.id, {
      ...payload,
      version: issueData.value.version,
      client_mutation_id: clientMutationId,
    });

    issueData.value = updated;
    if (options.syncAllFields) {
      syncFormFields(updated);
    } else {
      resetDropdownFields(updated);
    }
    boardStore.upsertIssue(updated);
    hasConflict.value = false;
    conflictServerIssue.value = null;
    hasRemoteUpdate.value = false;
    boardStore.clearRemoteIssueUpdate(updated.id);
    if (activeProjectId.value) {
      void queryClient.invalidateQueries({ queryKey: ['cycles', slug, activeProjectId.value] });
    }
    void queryClient.invalidateQueries({ queryKey: ['cycle', slug] });

    await refreshTimeline(updated.id);
    return true;
  } catch (err: unknown) {
    boardStore.clearMutation(clientMutationId);
    if (err instanceof ApiError && (err.status === 409 || err.code === 'VERSION_CONFLICT')) {
      hasConflict.value = true;
      const details = err.details as { current_issue?: IssueDetail } | undefined;
      conflictServerIssue.value = details?.current_issue ?? null;
      if (issueData.value) {
        resetDropdownFields(issueData.value);
      }
      return false;
    }

    if (issueData.value) {
      resetDropdownFields(issueData.value);
    }
    toast.error(err instanceof Error ? err.message : 'Failed to update issue');
    return false;
  } finally {
    isSaving.value = false;
  }
}

async function handleSaveTextChanges(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;

  const trimmedTitle = editTitle.value.trim();
  if (!trimmedTitle) {
    titleValidationError.value = 'Title cannot be empty';
    return;
  }
  if (trimmedTitle.length > 255) {
    titleValidationError.value = 'Title must be 255 characters or less';
    return;
  }

  titleValidationError.value = null;
  const trimmedDesc = editDescription.value.trim();
  await saveUpdate(
    {
      title: trimmedTitle,
      description: trimmedDesc === '' ? null : editDescription.value,
    },
    { syncAllFields: true }
  );
}

function handleDiscardTextChanges(): void {
  if (!issueData.value) return;
  editTitle.value = issueData.value.title;
  editDescription.value = issueData.value.description ?? '';
  titleValidationError.value = null;
}

async function handleColumnChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  const currentColId = issueData.value.columnId || issueData.value.column_id || '';
  if (!selectedColumnId.value || selectedColumnId.value === currentColId) return;
  await saveUpdate({ column_id: selectedColumnId.value });
}

async function handlePriorityChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  if (selectedPriority.value === issueData.value.priority) return;
  await saveUpdate({ priority: selectedPriority.value });
}

async function handleAssigneeChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  const currentAssigneeId = issueData.value.assigneeId ?? issueData.value.assignee_id ?? '';
  if (selectedAssigneeId.value === currentAssigneeId) return;
  await saveUpdate({
    assignee_id: selectedAssigneeId.value === '' ? null : selectedAssigneeId.value,
  });
}

async function handleCycleChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  const currentCycleId = issueData.value.cycleId ?? issueData.value.cycle_id ?? '';
  if (selectedCycleId.value === currentCycleId) return;
  await saveUpdate({
    cycle_id: selectedCycleId.value === '' ? null : selectedCycleId.value,
  });
}

async function handleEstimatePointsChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  const curPts = issueData.value.estimatePoints ?? issueData.value.estimate_points;
  const nextPts = selectedEstimatePoints.value === '' ? null : Number.parseInt(selectedEstimatePoints.value, 10);
  if ((curPts ?? null) === nextPts) return;
  await saveUpdate({
    estimate_points: nextPts,
  });
}

async function handleDueDateChange(): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value) return;
  const curDate = toDateInputValue(issueData.value.dueDate ?? issueData.value.due_date ?? null);
  if (selectedDueDate.value === curDate) return;
  await saveUpdate({
    due_date: selectedDueDate.value === '' ? null : selectedDueDate.value,
  });
}

async function handleToggleLabel(labelId: string): Promise<void> {
  if (!canEdit.value || !issueData.value || hasConflict.value || isSaving.value) return;
  const next = selectedLabelIds.value.includes(labelId)
    ? selectedLabelIds.value.filter((id) => id !== labelId)
    : [...selectedLabelIds.value, labelId];
  selectedLabelIds.value = next;
  await saveUpdate({
    label_ids: next,
  });
}

async function handleCreateInlineLabel(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const trimmed = newLabelName.value.trim();
  if (!slug || !trimmed || isCreatingLabel.value) {
    labelError.value = 'Label name is required.';
    return;
  }
  labelError.value = null;
  isCreatingLabel.value = true;
  try {
    const created = await apiCreateLabel(slug, {
      name: trimmed,
      color_hex: newLabelColor.value,
    });
    boardStore.upsertLabel(created);
    newLabelName.value = '';
    showInlineNewLabel.value = false;
    await handleToggleLabel(created.id);
  } catch (err: unknown) {
    labelError.value = err instanceof Error ? err.message : 'Failed to create label';
  } finally {
    isCreatingLabel.value = false;
  }
}

function resolveCycleName(cycleId: unknown): string {
  if (typeof cycleId !== 'string' || !cycleId) return 'None';
  const match = cyclesList.value.find((c) => c.id === cycleId);
  return match ? match.name : 'Cycle';
}

async function handleReloadLatestVersion(): Promise<void> {
  const id = issueData.value?.id || props.issueId;
  if (!id) return;

  if (conflictServerIssue.value) {
    const latest = conflictServerIssue.value;
    issueData.value = latest;
    syncFormFields(latest);
    boardStore.upsertIssue(latest);
    hasConflict.value = false;
    conflictServerIssue.value = null;
    hasRemoteUpdate.value = false;
    boardStore.clearRemoteIssueUpdate(latest.id);
    isLoading.value = true;
    try {
      await refreshTimeline(latest.id);
    } finally {
      isLoading.value = false;
    }
    return;
  }

  await loadIssueDetails(id);
}

async function handleReloadRemoteUpdate(): Promise<void> {
  const id = issueData.value?.id || props.issueId;
  if (!id) return;
  hasRemoteUpdate.value = false;
  boardStore.clearRemoteIssueUpdate(id);
  await loadIssueDetails(id);
}

type MergedTimelineItem =
  | { kind: 'comment'; id: string; timestamp: number; comment: Comment }
  | { kind: 'activity'; id: string; timestamp: number; log: ActivityLog };

const mergedTimeline = computed<MergedTimelineItem[]>(() => {
  const items: MergedTimelineItem[] = [];

  if (timelineFilter.value === 'all' || timelineFilter.value === 'comments') {
    for (const c of comments.value) {
      const ts = new Date(c.createdAt || c.created_at || 0).getTime();
      items.push({ kind: 'comment', id: `c-${c.id}`, timestamp: ts, comment: c });
    }
  }

  if (timelineFilter.value === 'all' || timelineFilter.value === 'activity') {
    for (const l of activityLogs.value) {
      const action = l.actionType || l.action_type;
      if (timelineFilter.value === 'all' && action === 'COMMENT_ADDED') {
        continue;
      }
      const ts = new Date(l.createdAt || l.created_at || 0).getTime();
      items.push({ kind: 'activity', id: `a-${l.id}`, timestamp: ts, log: l });
    }
  }

  return items.sort((a, b) => a.timestamp - b.timestamp);
});

function isCommentAuthor(c: Comment): boolean {
  const authorId = c.authorId ?? c.author_id;
  return Boolean(authStore.user?.id && authorId && authStore.user.id === authorId);
}

function canEditComment(c: Comment): boolean {
  return canEdit.value && isCommentAuthor(c);
}

function canDeleteComment(c: Comment): boolean {
  return canEdit.value && (isCommentAuthor(c) || workspaceStore.isOwnerOrAdmin);
}

function isCommentEdited(c: Comment): boolean {
  const created = new Date(c.createdAt || c.created_at || 0).getTime();
  const updated = new Date(c.updatedAt || c.updated_at || 0).getTime();
  return updated - created > 1000;
}

async function handleSubmitComment(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const issueId = issueData.value?.id || props.issueId;
  const body = newCommentBody.value.trim();
  if (!slug || !issueId || !body || !canEdit.value || isPostingComment.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isPostingComment.value = true;
  try {
    const created = await apiCreateComment(slug, issueId, {
      body,
      client_mutation_id: mutId,
    });
    if (!comments.value.some((c) => c.id === created.id)) {
      comments.value = [...comments.value, created];
    }
    newCommentBody.value = '';
    await refreshTimeline(issueId);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to post comment');
  } finally {
    isPostingComment.value = false;
  }
}

function startEditingComment(c: Comment): void {
  editingCommentId.value = c.id;
  editingCommentBody.value = c.body;
}

function cancelEditingComment(): void {
  editingCommentId.value = null;
  editingCommentBody.value = '';
}

async function handleSaveCommentEdit(c: Comment): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const issueId = issueData.value?.id || props.issueId;
  const body = editingCommentBody.value.trim();
  if (!slug || !issueId || !body || busyCommentId.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  busyCommentId.value = c.id;
  try {
    const updated = await apiUpdateComment(slug, issueId, c.id, {
      body,
      client_mutation_id: mutId,
    });
    comments.value = comments.value.map((item) => (item.id === updated.id ? updated : item));
    editingCommentId.value = null;
    editingCommentBody.value = '';
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to update comment');
  } finally {
    busyCommentId.value = null;
  }
}

async function handleDeleteComment(c: Comment): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const issueId = issueData.value?.id || props.issueId;
  if (!slug || !issueId || busyCommentId.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  busyCommentId.value = c.id;
  try {
    await apiDeleteComment(slug, issueId, c.id, mutId);
    comments.value = comments.value.filter((item) => item.id !== c.id);
    if (editingCommentId.value === c.id) {
      cancelEditingComment();
    }
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to delete comment');
  } finally {
    busyCommentId.value = null;
  }
}

function formatUpdatedFields(log: ActivityLog): string {
  const fields = log.metadata?.updated_fields;
  if (Array.isArray(fields) && fields.length > 0) {
    return `Updated ${fields.join(', ')}`;
  }
  return log.body || 'Updated issue details';
}

function handleClose(): void {
  isDeleteModalOpen.value = false;
  emit('close');
}

async function handleArchiveIssue(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const current = issueData.value;
  if (!slug || !current || !canEdit.value || isArchived.value || isArchiving.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isArchiving.value = true;
  const keyLabel = issueKey.value || `ENG-${current.number}`;
  const projId = current.projectId || current.project_id || activeProjectId.value;

  try {
    const archived = await apiArchiveIssue(slug, current.id, {
      version: current.version,
      client_mutation_id: mutId,
    });
    boardStore.removeIssue(current.id);
    if (projId) {
      void queryClient.invalidateQueries({ queryKey: ['archived-issues', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['board', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projId] });
    }
    emit('close');

    toast.info(`Archived ${keyLabel}`, {
      action: {
        label: 'Undo',
        onClick: async () => {
          const undoMutId = generateClientMutationId();
          boardStore.trackMutation(undoMutId);
          try {
            const restored = await apiRestoreIssue(slug, archived.id, {
              version: archived.version,
              client_mutation_id: undoMutId,
            });
            boardStore.upsertIssue(restored);
            if (projId) {
              void queryClient.invalidateQueries({ queryKey: ['archived-issues', slug, projId] });
              void queryClient.invalidateQueries({ queryKey: ['board', slug, projId] });
              void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projId] });
            }
          } catch (undoErr: unknown) {
            boardStore.clearMutation(undoMutId);
            toast.error(undoErr instanceof Error ? undoErr.message : `Failed to restore ${keyLabel}`);
          }
        },
      },
    });
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    if (err instanceof ApiError && (err.status === 409 || err.code === 'VERSION_CONFLICT')) {
      hasConflict.value = true;
      const details = err.details as { current_issue?: IssueDetail } | undefined;
      conflictServerIssue.value = details?.current_issue ?? null;
      return;
    }
    toast.error(err instanceof Error ? err.message : 'Failed to archive issue');
  } finally {
    isArchiving.value = false;
  }
}

async function handleRestoreIssue(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const current = issueData.value;
  if (!slug || !current || !canEdit.value || !isArchived.value || isRestoring.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isRestoring.value = true;
  const projId = current.projectId || current.project_id || activeProjectId.value;

  try {
    const restored = await apiRestoreIssue(slug, current.id, {
      version: current.version,
      client_mutation_id: mutId,
    });
    issueData.value = restored;
    syncFormFields(restored);
    boardStore.upsertIssue(restored);
    if (projId) {
      void queryClient.invalidateQueries({ queryKey: ['archived-issues', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['board', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projId] });
    }
    await refreshTimeline(restored.id);
    toast.success(`Restored ${issueKey.value}`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    if (err instanceof ApiError && (err.status === 409 || err.code === 'VERSION_CONFLICT')) {
      hasConflict.value = true;
      const details = err.details as { current_issue?: IssueDetail } | undefined;
      conflictServerIssue.value = details?.current_issue ?? null;
      return;
    }
    toast.error(err instanceof Error ? err.message : 'Failed to restore issue');
  } finally {
    isRestoring.value = false;
  }
}

async function handleConfirmDeleteIssue(): Promise<void> {
  const slug = workspaceStore.activeSlug;
  const current = issueData.value;
  if (!slug || !current || !workspaceStore.isOwnerOrAdmin || isDeleting.value) return;

  const mutId = generateClientMutationId();
  boardStore.trackMutation(mutId);
  isDeleting.value = true;
  const keyLabel = issueKey.value || `ENG-${current.number}`;
  const projId = current.projectId || current.project_id || activeProjectId.value;

  try {
    await apiDeleteIssue(slug, current.id, mutId);
    boardStore.removeIssue(current.id);
    if (projId) {
      void queryClient.invalidateQueries({ queryKey: ['archived-issues', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['board', slug, projId] });
      void queryClient.invalidateQueries({ queryKey: ['cycles', slug, projId] });
    }
    isDeleteModalOpen.value = false;
    emit('close');
    toast.success(`Permanently deleted ${keyLabel}`);
  } catch (err: unknown) {
    boardStore.clearMutation(mutId);
    toast.error(err instanceof Error ? err.message : 'Failed to delete issue');
  } finally {
    isDeleting.value = false;
  }
}

function handleCopyKey(): void {
  if (!issueKey.value) return;
  navigator.clipboard.writeText(issueKey.value).catch(() => {});
  toast.info(`Copied ${issueKey.value} to clipboard`);
}

function formatDate(dateStr?: string | null): string {
  if (!dateStr) return '—';
  try {
    const d = new Date(dateStr);
    return d.toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  } catch {
    return dateStr;
  }
}
</script>

<template>
  <div v-if="issueId" class="fixed inset-0 z-50 flex justify-end">
    <!-- Backdrop Scrim -->
    <div
      class="fixed inset-0 bg-surface-container-lowest/70 backdrop-blur-sm transition-opacity"
      @click="handleClose"
    ></div>

    <!-- Slide-over Drawer Panel -->
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Issue Details"
      class="relative z-10 w-full max-w-2xl sm:max-w-3xl bg-surface-container-low shadow-2xl flex flex-col h-full border-l border-outline-variant/30 overflow-hidden animate-in slide-in-from-right duration-200"
    >
      <!-- Top Navigation & Key Bar -->
      <div class="px-4 sm:px-6 py-3 bg-surface-container flex items-center justify-between border-b border-outline-variant/20 shadow-sm shrink-0 min-w-0">
        <div class="flex items-center gap-2 sm:gap-3 min-w-0">
          <button
            @click="handleCopyKey"
            class="flex items-center gap-1.5 px-2.5 py-1 rounded bg-surface-container-high hover:bg-surface-bright text-xs font-mono font-semibold text-primary transition-colors cursor-pointer shrink-0"
            title="Click to copy ticket key"
          >
            <span>{{ issueKey }}</span>
            <Copy class="w-3.5 h-3.5 text-outline shrink-0" />
          </button>

          <div
            v-if="issueData"
            class="flex items-center gap-1.5 px-2 py-0.5 sm:px-2.5 sm:py-1 rounded-full bg-secondary-container/50 text-secondary text-xs font-medium shrink-0"
          >
            <Lock class="w-3.5 h-3.5 shrink-0" />
            <span class="font-mono text-[11px]">v{{ issueData.version }}</span>
          </div>

          <span
            v-if="isViewer"
            class="px-2 py-0.5 rounded-full bg-surface-container-high text-outline text-[10px] font-mono uppercase tracking-wider shrink-0"
          >
            Read-only
          </span>

          <div v-if="isSaving" class="flex items-center gap-1.5 text-xs text-on-surface-variant">
            <LoadingSpinner size="xs" />
            <span class="text-[11px] font-mono">Saving...</span>
          </div>
        </div>

        <div class="flex items-center gap-2 shrink-0">
          <button
            v-if="issueData && canEdit && !isArchived"
            type="button"
            data-testid="drawer-archive-issue-btn"
            :disabled="isArchiving"
            @click="handleArchiveIssue"
            title="Archive issue"
            :aria-label="'Archive issue'"
            class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-surface-container-high hover:bg-surface-bright text-on-surface-variant hover:text-on-surface text-xs font-medium transition-colors cursor-pointer disabled:opacity-50"
          >
            <LoadingSpinner v-if="isArchiving" size="xs" />
            <Archive v-else class="w-3.5 h-3.5 shrink-0" />
            <span class="hidden sm:inline">Archive</span>
          </button>

          <button
            v-if="issueData && workspaceStore.isOwnerOrAdmin"
            type="button"
            data-testid="drawer-delete-issue-btn"
            @click="isDeleteModalOpen = true"
            title="Delete issue permanently"
            :aria-label="'Delete issue permanently'"
            class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-error/10 hover:bg-error/20 border border-error/25 text-error text-xs font-medium transition-colors cursor-pointer"
          >
            <Trash2 class="w-3.5 h-3.5 shrink-0" />
            <span class="hidden sm:inline">Delete</span>
          </button>

          <button
            @click="handleClose"
            aria-label="Close drawer"
            title="Close drawer"
            class="flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-surface-container-high hover:bg-surface-bright text-on-surface-variant hover:text-on-surface transition-colors cursor-pointer"
          >
            <span class="hidden sm:inline text-[10px] font-mono px-1 rounded bg-surface-container-highest text-outline">Esc</span>
            <X class="w-4 h-4 shrink-0" />
          </button>
        </div>
      </div>

      <!-- Main Body Container -->
      <div class="relative flex-1 overflow-y-auto">
        <LoadingSpinner v-if="isLoading && !issueData" overlay label="Loading issue details..." size="lg" />

        <div v-if="issueData" class="p-4 sm:p-6 flex flex-col gap-5 sm:gap-6">
          <!-- Archived Issue Banner -->
          <div
            v-if="isArchived"
            data-testid="drawer-archived-banner"
            class="p-3.5 rounded-xl bg-surface-container-high border border-outline-variant/30 flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs"
          >
            <div class="flex items-center gap-2.5">
              <Archive class="w-4 h-4 text-primary shrink-0" />
              <div>
                <p class="font-semibold text-on-surface">This issue is archived</p>
                <p class="text-[11px] text-on-surface-variant">Archived issues are hidden from active boards, sprints, and telemetry.</p>
              </div>
            </div>
            <button
              v-if="canEdit"
              type="button"
              data-testid="drawer-restore-issue-btn"
              :disabled="isRestoring"
              @click="handleRestoreIssue"
              class="inline-flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors cursor-pointer shrink-0 disabled:opacity-60"
            >
              <LoadingSpinner v-if="isRestoring" size="xs" />
              <ArchiveRestore v-else class="w-3.5 h-3.5 shrink-0" />
              <span>Restore to Board</span>
            </button>
          </div>

          <!-- Remote Teammate Update Banner (non-destructive when user has unsaved edits) -->
          <div
            v-if="hasRemoteUpdate && !hasConflict"
            role="status"
            class="p-3 rounded-xl bg-primary-container/20 border border-primary/30 flex flex-col sm:flex-row sm:items-center justify-between gap-2.5 text-xs"
          >
            <div class="flex items-center gap-2 min-w-0">
              <RefreshCw class="w-3.5 h-3.5 text-primary shrink-0" />
              <span class="font-medium text-on-surface">
                Updated just now by a teammate — Reload
              </span>
            </div>
            <button
              type="button"
              @click="handleReloadRemoteUpdate"
              :disabled="isLoading"
              class="flex items-center justify-center gap-1.5 px-2.5 py-1 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors cursor-pointer shrink-0 disabled:opacity-60"
            >
              <LoadingSpinner v-if="isLoading" size="xs" />
              <RefreshCw v-else class="w-3.5 h-3.5 shrink-0" />
              <span>Reload</span>
            </button>
          </div>

          <!-- OCC 409 Conflict Warning Banner -->
          <div
            v-if="hasConflict"
            role="alert"
            class="p-3.5 rounded-xl bg-amber-500/10 border border-amber-400/40 flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs"
          >
            <div class="flex items-start gap-2.5">
              <AlertTriangle class="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
              <div class="flex flex-col gap-0.5">
                <span class="font-semibold text-on-surface">
                  This issue was modified by someone else while you were editing.
                </span>
                <span class="text-[11px] text-on-surface-variant">
                  Reload the latest version to synchronize your changes.
                </span>
              </div>
            </div>
            <button
              type="button"
              @click="handleReloadLatestVersion"
              :disabled="isLoading"
              class="flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg bg-amber-400 text-surface-container-lowest font-semibold hover:bg-amber-300 transition-colors cursor-pointer shrink-0 disabled:opacity-60"
            >
              <LoadingSpinner v-if="isLoading" size="xs" />
              <RefreshCw v-else class="w-3.5 h-3.5 shrink-0" />
              <span>Reload Latest Version</span>
            </button>
          </div>

          <!-- Title & Status Badges -->
          <div class="flex flex-col gap-2 min-w-0">
            <div class="flex items-center gap-2 flex-wrap text-xs">
              <span
                class="px-2.5 py-0.5 rounded-full border text-[11px] font-medium uppercase font-mono tracking-wider shrink-0"
                :class="priorityColorClass"
              >
                {{ issueData.priority }}
              </span>
              <span
                v-if="issueData.columnName || issueData.column_name"
                class="px-2.5 py-0.5 rounded-full bg-surface-container-high text-on-surface text-[11px] font-medium shrink-0"
              >
                {{ issueData.columnName || issueData.column_name }}
              </span>
            </div>

            <!-- Editable Title (owner/admin/member) vs Read-only Title (viewer) -->
            <div v-if="canEdit" class="flex flex-col gap-1">
              <label for="issue-drawer-title" class="sr-only">Issue Title</label>
              <input
                id="issue-drawer-title"
                v-model="editTitle"
                type="text"
                :disabled="isSaving || hasConflict"
                placeholder="Issue title"
                class="w-full px-3 py-2 rounded-xl bg-surface-container-lowest border border-outline-variant/25 focus:border-primary/60 focus:outline-none text-base sm:text-lg font-bold text-on-surface leading-tight transition-colors disabled:opacity-60"
              />
              <p v-if="titleValidationError" class="text-[11px] text-error">
                {{ titleValidationError }}
              </p>
            </div>
            <h2 v-else class="text-lg sm:text-xl font-bold text-on-surface leading-tight break-words">
              {{ issueData.title }}
            </h2>
          </div>

          <!-- Description Section -->
          <div class="flex flex-col gap-2">
            <div class="flex items-center justify-between">
              <h4 class="text-[11px] font-mono text-outline uppercase tracking-wider">Description</h4>
              <div v-if="canEdit && isTextDirty" class="flex items-center gap-2">
                <button
                  type="button"
                  @click="handleDiscardTextChanges"
                  :disabled="isSaving"
                  class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container-high hover:bg-surface-bright text-on-surface-variant text-xs font-medium transition-colors cursor-pointer disabled:opacity-50"
                >
                  <RotateCcw class="w-3.5 h-3.5 shrink-0" />
                  <span>Discard</span>
                </button>
                <button
                  type="button"
                  @click="handleSaveTextChanges"
                  :disabled="isSaving || hasConflict"
                  class="flex items-center gap-1.5 px-3 py-1 rounded-lg bg-primary text-on-primary text-xs font-medium hover:bg-primary/90 transition-colors cursor-pointer disabled:opacity-50"
                >
                  <LoadingSpinner v-if="isSaving" size="xs" />
                  <Save v-else class="w-3.5 h-3.5 shrink-0" />
                  <span>Save Changes</span>
                </button>
              </div>
            </div>

            <textarea
              v-if="canEdit"
              v-model="editDescription"
              rows="4"
              :disabled="isSaving || hasConflict"
              placeholder="Add a description..."
              class="w-full p-3.5 sm:p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/25 focus:border-primary/60 focus:outline-none text-xs text-on-surface leading-relaxed min-h-[100px] resize-y transition-colors disabled:opacity-60"
            ></textarea>
            <div
              v-else
              class="p-3.5 sm:p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/20 text-xs text-on-surface leading-relaxed min-h-[80px] whitespace-pre-wrap break-words"
            >
              {{ issueData.description || 'No description provided.' }}
            </div>
          </div>

          <!-- Editable Controls Grid (Status, Priority, Assignee, Cycle) for owner/admin/member -->
          <div
            v-if="canEdit"
            class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 p-3.5 sm:p-4 rounded-xl bg-surface-container-lowest/60 border border-outline-variant/20 text-xs"
          >
            <!-- Status (Column) Dropdown -->
            <div class="flex flex-col gap-1.5">
              <label for="issue-drawer-status" class="text-[10px] font-mono text-outline uppercase">
                Status
              </label>
              <select
                id="issue-drawer-status"
                v-model="selectedColumnId"
                @change="handleColumnChange"
                :disabled="isSaving || hasConflict"
                class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none cursor-pointer disabled:opacity-60"
              >
                <option
                  v-for="col in boardStore.columns"
                  :key="col.id"
                  :value="col.id"
                >
                  {{ col.name }}
                </option>
              </select>
            </div>

            <!-- Priority Dropdown -->
            <div class="flex flex-col gap-1.5">
              <label for="issue-drawer-priority" class="text-[10px] font-mono text-outline uppercase">
                Priority
              </label>
              <select
                id="issue-drawer-priority"
                v-model="selectedPriority"
                @change="handlePriorityChange"
                :disabled="isSaving || hasConflict"
                class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none cursor-pointer disabled:opacity-60"
              >
                <option
                  v-for="opt in priorityOptions"
                  :key="opt.value"
                  :value="opt.value"
                >
                  {{ opt.label }}
                </option>
              </select>
            </div>

            <!-- Assignee Dropdown -->
            <div class="flex flex-col gap-1.5">
              <label for="issue-drawer-assignee" class="text-[10px] font-mono text-outline uppercase">
                Assignee
              </label>
              <select
                id="issue-drawer-assignee"
                v-model="selectedAssigneeId"
                @change="handleAssigneeChange"
                :disabled="isSaving || hasConflict"
                class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none cursor-pointer disabled:opacity-60"
              >
                <option value="">Unassigned</option>
                <option
                  v-for="member in workspaceStore.members"
                  :key="getMemberId(member)"
                  :value="getMemberId(member)"
                >
                  {{ getMemberLabel(member) }}
                </option>
              </select>
            </div>

            <!-- Cycle Dropdown -->
            <div class="flex flex-col gap-1.5">
              <label for="issue-drawer-cycle" class="text-[10px] font-mono text-outline uppercase">
                Cycle
              </label>
              <select
                id="issue-drawer-cycle"
                v-model="selectedCycleId"
                @change="handleCycleChange"
                :disabled="isSaving || hasConflict"
                class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none cursor-pointer disabled:opacity-60"
              >
                <option value="">None</option>
                <option
                  v-for="cyc in cyclesList"
                  :key="cyc.id"
                  :value="cyc.id"
                  :disabled="cyc.status === 'completed'"
                >
                  {{ cyc.name }} ({{ cyc.status }})
                </option>
              </select>
            </div>

            <!-- Story Points Dropdown -->
            <div class="flex flex-col gap-1.5">
              <label for="issue-drawer-points" class="text-[10px] font-mono text-outline uppercase">
                Story Points
              </label>
              <select
                id="issue-drawer-points"
                v-model="selectedEstimatePoints"
                @change="handleEstimatePointsChange"
                :disabled="isSaving || hasConflict"
                class="w-full px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none cursor-pointer disabled:opacity-60"
              >
                <option value="">None</option>
                <option v-for="pt in pointOptions" :key="pt" :value="String(pt)">
                  {{ pt }} pts
                </option>
              </select>
            </div>

            <!-- Due Date Picker -->
            <div class="flex flex-col gap-1.5 sm:col-span-2 lg:col-span-3">
              <label for="issue-drawer-due-date" class="text-[10px] font-mono text-outline uppercase">
                Due Date
              </label>
              <div class="flex items-center gap-2">
                <input
                  id="issue-drawer-due-date"
                  v-model="selectedDueDate"
                  type="date"
                  @change="handleDueDateChange"
                  :disabled="isSaving || hasConflict"
                  class="px-2.5 py-1.5 rounded-lg bg-surface-container border border-outline-variant/25 text-xs text-on-surface focus:border-primary/60 focus:outline-none disabled:opacity-60"
                />
                <button
                  v-if="selectedDueDate"
                  type="button"
                  :disabled="isSaving || hasConflict"
                  @click="selectedDueDate = ''; handleDueDateChange()"
                  class="px-2 py-1 rounded-md text-[11px] text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-colors cursor-pointer"
                >
                  Clear
                </button>
              </div>
            </div>

            <!-- Multi-select Labels -->
            <div class="flex flex-col gap-2 sm:col-span-2 lg:col-span-4 pt-1 border-t border-outline-variant/15">
              <div class="flex items-center justify-between">
                <span class="text-[10px] font-mono text-outline uppercase flex items-center gap-1">
                  <Tag class="w-3 h-3 shrink-0" />
                  <span>Labels</span>
                </span>
                <button
                  type="button"
                  @click="showInlineNewLabel = !showInlineNewLabel"
                  class="text-[11px] font-medium text-primary hover:underline cursor-pointer"
                >
                  {{ showInlineNewLabel ? 'Cancel' : '+ New label' }}
                </button>
              </div>

              <div v-if="boardStore.labels.length > 0" class="flex flex-wrap gap-1.5">
                <button
                  v-for="lbl in boardStore.labels"
                  :key="lbl.id"
                  type="button"
                  :disabled="isSaving || hasConflict"
                  @click="handleToggleLabel(lbl.id)"
                  :class="[
                    selectedLabelIds.includes(lbl.id)
                      ? 'border-primary bg-primary/15 text-on-surface'
                      : 'border-outline-variant/25 bg-surface-container text-on-surface-variant hover:text-on-surface'
                  ]"
                  class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-50"
                >
                  <span
                    class="w-2 h-2 rounded-full shrink-0"
                    :style="{ backgroundColor: lbl.colorHex || lbl.color_hex || '#6B7280' }"
                  />
                  <span>{{ lbl.name }}</span>
                </button>
              </div>
              <p v-else class="text-[11px] text-on-surface-variant">No workspace labels created yet.</p>

              <div
                v-if="showInlineNewLabel"
                class="p-2.5 rounded-xl bg-surface-container border border-outline-variant/25 space-y-2"
              >
                <div class="flex items-center gap-2">
                  <input
                    v-model="newLabelName"
                    type="text"
                    maxlength="50"
                    placeholder="Label name"
                    class="flex-1 px-2.5 py-1 rounded-lg bg-surface text-xs text-on-surface border border-outline-variant/25 focus:outline-none focus:border-primary"
                  />
                  <button
                    type="button"
                    :disabled="isCreatingLabel || !newLabelName.trim()"
                    @click="handleCreateInlineLabel"
                    class="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-primary text-on-primary text-[11px] font-semibold hover:bg-primary/90 disabled:opacity-50 cursor-pointer"
                  >
                    <LoadingSpinner v-if="isCreatingLabel" size="xs" />
                    <span>Add</span>
                  </button>
                </div>
                <div class="flex items-center gap-1.5">
                  <button
                    v-for="c in labelColorPresets"
                    :key="c"
                    type="button"
                    @click="newLabelColor = c"
                    :title="`Select color ${c}`"
                    :aria-label="`Select color ${c}`"
                    :style="{ backgroundColor: c }"
                    :class="[
                      newLabelColor === c ? 'ring-2 ring-offset-1 ring-on-surface' : 'opacity-75 hover:opacity-100'
                    ]"
                    class="w-4 h-4 rounded-full cursor-pointer transition-all"
                  />
                </div>
                <p v-if="labelError" class="text-[11px] text-error">{{ labelError }}</p>
              </div>
            </div>
          </div>

          <!-- Metadata Properties Grid -->
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-2.5 sm:gap-3 p-3.5 sm:p-4 rounded-xl bg-surface-container-lowest/50 border border-outline-variant/15 text-xs">
            <!-- Assignee -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Assignee</span>
              <div class="flex items-center gap-1.5 text-on-surface">
                <div class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center text-[10px] font-bold shrink-0 overflow-hidden">
                  <img
                    v-if="issueData.assignee?.avatarUrl || issueData.assignee?.avatar_url"
                    :src="(issueData.assignee?.avatarUrl || issueData.assignee?.avatar_url)!"
                    class="w-full h-full object-cover"
                  />
                  <span v-else>{{ (issueData.assignee?.fullName || issueData.assignee?.full_name || 'U')[0] }}</span>
                </div>
                <span class="truncate">
                  {{ issueData.assignee?.fullName || issueData.assignee?.full_name || 'Unassigned' }}
                </span>
              </div>
            </div>

            <!-- Reporter -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Reporter</span>
              <div class="flex items-center gap-1.5 text-on-surface">
                <UserIcon class="w-4 h-4 text-outline shrink-0" />
                <span class="truncate">
                  {{ issueData.reporter?.fullName || issueData.reporter?.full_name || 'System' }}
                </span>
              </div>
            </div>

            <!-- Position -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Position</span>
              <div class="flex items-center gap-1.5 text-on-surface font-mono">
                <Layers class="w-3.5 h-3.5 text-outline shrink-0" />
                <span>{{ issueData.position?.toFixed(1) || '0.0' }}</span>
              </div>
            </div>

            <!-- Created At -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Created</span>
              <div class="flex items-center gap-1.5 text-on-surface font-mono text-[11px]">
                <Calendar class="w-3.5 h-3.5 text-outline shrink-0" />
                <span>{{ formatDate(issueData.createdAt || issueData.created_at) }}</span>
              </div>
            </div>

            <!-- Story Points -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Points</span>
              <span class="font-mono text-on-surface">
                {{
                  (issueData.estimatePoints ?? issueData.estimate_points) !== null &&
                  (issueData.estimatePoints ?? issueData.estimate_points) !== undefined
                    ? `${issueData.estimatePoints ?? issueData.estimate_points} pts`
                    : '—'
                }}
              </span>
            </div>

            <!-- Due Date -->
            <div class="flex flex-col gap-1">
              <span class="text-[10px] font-mono text-outline uppercase">Due Date</span>
              <span class="font-mono text-on-surface text-[11px]">
                {{ toDateInputValue(issueData.dueDate ?? issueData.due_date ?? null) || '—' }}
              </span>
            </div>

            <!-- Labels (Read-only display) -->
            <div v-if="(issueData.labels || []).length > 0" class="flex flex-col gap-1 col-span-2">
              <span class="text-[10px] font-mono text-outline uppercase">Labels</span>
              <div class="flex flex-wrap gap-1">
                <span
                  v-for="lbl in (issueData.labels || [])"
                  :key="lbl.id"
                  class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-surface-container border border-outline-variant/20 text-[10px] text-on-surface"
                >
                  <span
                    class="w-1.5 h-1.5 rounded-full shrink-0"
                    :style="{ backgroundColor: lbl.colorHex || lbl.color_hex || '#6B7280' }"
                  />
                  <span>{{ lbl.name }}</span>
                </span>
              </div>
            </div>
          </div>

          <!-- Merged Comments & Activity Logs Timeline -->
          <div class="flex flex-col gap-3 pt-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-[11px] font-mono text-outline uppercase tracking-wider flex items-center gap-2">
                <Clock class="w-3.5 h-3.5 text-outline" />
                <span>Discussion & Activity Timeline</span>
              </h4>

              <!-- Filter Tabs: All | Comments | Activity -->
              <div class="inline-flex items-center p-0.5 rounded-lg bg-surface-container border border-outline-variant/20 text-[11px]">
                <button
                  v-for="tab in [
                    { key: 'all', label: 'All' },
                    { key: 'comments', label: `Comments (${comments.length})` },
                    { key: 'activity', label: `Activity (${activityLogs.length})` },
                  ]"
                  :key="tab.key"
                  type="button"
                  :data-testid="`timeline-tab-${tab.key}`"
                  @click="timelineFilter = tab.key as 'all' | 'comments' | 'activity'"
                  :class="[
                    timelineFilter === tab.key
                      ? 'bg-primary text-on-primary shadow-sm'
                      : 'text-on-surface-variant hover:text-on-surface'
                  ]"
                  class="px-2 py-0.5 rounded-md font-medium transition-colors cursor-pointer"
                >
                  {{ tab.label }}
                </button>
              </div>
            </div>

            <!-- Comment Composer (hidden for viewer) -->
            <div v-if="canEdit" class="p-3 rounded-xl bg-surface-container-lowest border border-outline-variant/25 flex flex-col gap-2">
              <textarea
                v-model="newCommentBody"
                data-testid="comment-composer-input"
                rows="2"
                :disabled="isPostingComment"
                placeholder="Write a comment... (Cmd/Ctrl + Enter to post)"
                @keydown.meta.enter.prevent="handleSubmitComment"
                @keydown.ctrl.enter.prevent="handleSubmitComment"
                class="w-full bg-transparent text-xs text-on-surface placeholder:text-outline focus:outline-none resize-y leading-relaxed"
              ></textarea>
              <div class="flex items-center justify-between pt-1 border-t border-outline-variant/10">
                <span class="text-[10px] font-mono text-outline">Markdown-friendly · Cmd/Ctrl+Enter</span>
                <button
                  type="button"
                  data-testid="post-comment-btn"
                  :disabled="isPostingComment || !newCommentBody.trim()"
                  @click="handleSubmitComment"
                  class="flex items-center gap-1.5 px-3 py-1 rounded-lg bg-primary text-on-primary text-xs font-semibold hover:bg-primary/90 transition-colors cursor-pointer disabled:opacity-50"
                >
                  <LoadingSpinner v-if="isPostingComment" size="xs" />
                  <Send v-else class="w-3 h-3 shrink-0" />
                  <span>Post Comment</span>
                </button>
              </div>
            </div>

            <!-- Empty timeline state -->
            <div
              v-if="mergedTimeline.length === 0"
              class="p-6 rounded-xl bg-surface-container-lowest/30 border border-outline-variant/15 text-center text-xs text-outline"
            >
              No recorded comments or activity yet.
            </div>

            <!-- Timeline Entries List -->
            <div v-else class="flex flex-col gap-2.5">
              <template v-for="entry in mergedTimeline" :key="entry.id">
                <!-- Editable Comment Entry -->
                <div
                  v-if="entry.kind === 'comment'"
                  data-testid="timeline-comment-item"
                  class="p-3.5 rounded-xl bg-surface-container border border-primary/20 flex items-start gap-3 text-xs"
                >
                  <div class="w-6 h-6 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[10px] shrink-0 mt-0.5 overflow-hidden">
                    <img
                      v-if="entry.comment.author?.avatarUrl || entry.comment.author?.avatar_url"
                      :src="(entry.comment.author?.avatarUrl || entry.comment.author?.avatar_url)!"
                      class="w-full h-full object-cover"
                    />
                    <span v-else>{{ (entry.comment.author?.fullName || entry.comment.author?.full_name || 'U')[0] }}</span>
                  </div>

                  <div class="flex-1 min-w-0">
                    <div class="flex items-center justify-between gap-2">
                      <div class="flex items-center gap-1.5 min-w-0">
                        <MessageSquare class="w-3 h-3 text-primary shrink-0" />
                        <span class="font-semibold text-on-surface truncate">
                          {{ entry.comment.author?.fullName || entry.comment.author?.full_name || entry.comment.author?.email || 'Teammate' }}
                        </span>
                        <span v-if="isCommentEdited(entry.comment)" class="text-[10px] font-mono text-outline">(edited)</span>
                      </div>

                      <div class="flex items-center gap-1.5 shrink-0">
                        <span class="text-[10px] text-outline font-mono">
                          {{ formatDate(entry.comment.createdAt || entry.comment.created_at) }}
                        </span>
                        <button
                          v-if="canEditComment(entry.comment) && editingCommentId !== entry.comment.id"
                          type="button"
                          data-testid="edit-comment-btn"
                          @click="startEditingComment(entry.comment)"
                          class="p-1 rounded text-outline hover:text-primary hover:bg-surface-container-high transition-colors cursor-pointer"
                          title="Edit comment"
                          aria-label="Edit comment"
                        >
                          <Pencil class="w-3 h-3 shrink-0" />
                        </button>
                        <button
                          v-if="canDeleteComment(entry.comment)"
                          type="button"
                          data-testid="delete-comment-btn"
                          :disabled="busyCommentId === entry.comment.id"
                          @click="handleDeleteComment(entry.comment)"
                          class="p-1 rounded text-outline hover:text-error hover:bg-error-container/20 transition-colors cursor-pointer disabled:opacity-50"
                          title="Delete comment"
                          aria-label="Delete comment"
                        >
                          <LoadingSpinner v-if="busyCommentId === entry.comment.id" size="xs" />
                          <Trash2 v-else class="w-3 h-3 shrink-0" />
                        </button>
                      </div>
                    </div>

                    <!-- Inline Edit Mode -->
                    <div v-if="editingCommentId === entry.comment.id" class="mt-2 flex flex-col gap-2">
                      <textarea
                        v-model="editingCommentBody"
                        data-testid="edit-comment-input"
                        rows="2"
                        class="w-full p-2 rounded-lg bg-surface-container-lowest border border-primary/40 text-xs text-on-surface focus:outline-none resize-y"
                      ></textarea>
                      <div class="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          @click="cancelEditingComment"
                          class="px-2.5 py-1 rounded-lg bg-surface-container-high text-on-surface-variant text-[11px] font-medium hover:text-on-surface cursor-pointer"
                        >
                          Cancel
                        </button>
                        <button
                          type="button"
                          data-testid="save-comment-edit-btn"
                          :disabled="busyCommentId === entry.comment.id || !editingCommentBody.trim()"
                          @click="handleSaveCommentEdit(entry.comment)"
                          class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-primary text-on-primary text-[11px] font-semibold hover:bg-primary/90 cursor-pointer disabled:opacity-50"
                        >
                          <Check class="w-3 h-3 shrink-0" />
                          <span>Save</span>
                        </button>
                      </div>
                    </div>

                    <p v-else class="text-on-surface mt-1 leading-relaxed whitespace-pre-wrap break-words">
                      {{ entry.comment.body }}
                    </p>
                  </div>
                </div>

                <!-- Immutable Activity Log Entry -->
                <div
                  v-else
                  data-testid="timeline-activity-item"
                  class="p-3 rounded-xl bg-surface-container-lowest border border-outline-variant/15 flex items-start gap-3 text-xs"
                >
                  <!-- Actor Avatar -->
                  <div class="w-6 h-6 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[10px] shrink-0 mt-0.5 overflow-hidden">
                    <img
                      v-if="entry.log.actor?.avatarUrl || entry.log.actor?.avatar_url"
                      :src="(entry.log.actor?.avatarUrl || entry.log.actor?.avatar_url)!"
                      class="w-full h-full object-cover"
                    />
                    <span v-else>{{ (entry.log.actor?.fullName || entry.log.actor?.full_name || 'U')[0] }}</span>
                  </div>

                  <div class="flex-1 min-w-0">
                    <div class="flex items-center justify-between gap-2">
                      <span class="font-medium text-on-surface truncate">
                        {{ entry.log.actor?.fullName || entry.log.actor?.full_name || 'Teammate' }}
                      </span>
                      <span class="text-[10px] text-outline font-mono shrink-0">
                        {{ formatDate(entry.log.createdAt || entry.log.created_at) }}
                      </span>
                    </div>

                    <!-- Action Text / Body -->
                    <p class="text-on-surface-variant mt-0.5 leading-relaxed">
                      <span v-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_CREATED'">
                        Created <span class="font-mono font-medium text-primary">{{ issueKey }}</span>
                        <span v-if="entry.log.metadata?.column_name"> in {{ entry.log.metadata.column_name }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_MOVED'">
                        Moved from
                        <span class="font-medium text-on-surface">{{ entry.log.metadata?.from_column_name || 'previous column' }}</span>
                        to
                        <span class="font-medium text-on-surface">{{ entry.log.metadata?.to_column_name || entry.log.metadata?.target_column_name || 'new column' }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'PRIORITY_CHANGED'">
                        Changed priority from
                        <span class="font-mono uppercase text-on-surface">{{ entry.log.metadata?.from_priority || '—' }}</span>
                        to
                        <span class="font-mono uppercase text-on-surface">{{ entry.log.metadata?.to_priority || '—' }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ASSIGNEE_CHANGED'">
                        Updated assignee to
                        <span class="font-medium text-on-surface">{{ resolveMemberName(entry.log.metadata?.to_assignee_id) }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_CYCLE_CHANGED'">
                        Updated cycle to
                        <span class="font-medium text-on-surface">{{ resolveCycleName(entry.log.metadata?.to_cycle_id) }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_UPDATED'">
                        {{ formatUpdatedFields(entry.log) }}
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_ARCHIVED'">
                        Archived <span class="font-mono font-medium text-primary">{{ issueKey }}</span>
                      </span>
                      <span v-else-if="(entry.log.actionType || entry.log.action_type) === 'ISSUE_RESTORED'">
                        Restored <span class="font-mono font-medium text-primary">{{ issueKey }}</span>
                        <span v-if="entry.log.metadata?.column_name"> to {{ entry.log.metadata.column_name }}</span>
                      </span>
                      <span v-else-if="entry.log.body">
                        {{ entry.log.body }}
                      </span>
                      <span v-else>
                        Updated issue
                      </span>
                    </p>
                  </div>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>

      <!-- Permanent Delete Confirmation Modal -->
      <div
        v-if="isDeleteModalOpen && issueData"
        role="dialog"
        aria-modal="true"
        aria-label="Delete Issue Permanently"
        data-testid="drawer-delete-confirm-modal"
        class="fixed inset-0 z-[60] bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
        @click.self="isDeleteModalOpen = false"
      >
        <div class="w-full max-w-md rounded-2xl bg-surface-container-low border border-error/30 shadow-2xl p-6 space-y-4">
          <div class="flex items-start gap-3">
            <div class="w-10 h-10 rounded-xl bg-error/15 text-error flex items-center justify-center shrink-0">
              <Trash2 class="w-5 h-5 shrink-0" />
            </div>
            <div class="space-y-1">
              <h3 class="text-sm font-bold text-on-surface">Delete {{ issueKey }} permanently?</h3>
              <p class="text-xs text-on-surface-variant leading-relaxed">
                This will permanently remove <span class="font-mono font-semibold text-on-surface">{{ issueKey }}</span>
                and all of its comments. This action cannot be undone.
              </p>
            </div>
          </div>

          <div class="flex items-center justify-end gap-2 pt-2">
            <button
              type="button"
              :disabled="isDeleting"
              @click="isDeleteModalOpen = false"
              class="px-3.5 py-2 rounded-lg bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-colors cursor-pointer disabled:opacity-50"
            >
              Cancel
            </button>
            <button
              type="button"
              data-testid="drawer-confirm-delete-btn"
              :disabled="isDeleting"
              @click="handleConfirmDeleteIssue"
              class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-error text-on-error text-xs font-semibold hover:bg-error/90 transition-colors cursor-pointer disabled:opacity-60"
            >
              <LoadingSpinner v-if="isDeleting" size="xs" />
              <Trash2 v-else class="w-3.5 h-3.5 shrink-0" />
              <span>Delete Permanently</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
