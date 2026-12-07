/**
 * Traceline Normalized Board Store (Pinia)
 * Adheres strictly to frontend/AGENTS.md Section 1:
 * - Normalized state: issuesById, columnsById (Never nest issues in columns)
 * - Fractional Indexing & OCC Version Tracking
 */

import { defineStore } from 'pinia';
import { hasStoredPreferenceConsent, useCookieConsentStore } from '@/stores/cookieConsentStore';
import type {
  BoardRebalancedEventData,
  BoardResponse,
  Column,
  ColumnDeletedEventData,
  ColumnUpdatedEventData,
  Comment,
  CommentCreatedEventData,
  CommentDeletedEventData,
  CommentUpdatedEventData,
  ConnectionStatus,
  Issue,
  IssueArchivedEventData,
  IssueCreatedEventData,
  IssueDeletedEventData,
  IssueDetail,
  IssueMovedEventData,
  IssueRestoredEventData,
  IssueUpdatedEventData,
  Label,
  MoveIssueResponse,
  Priority,
  RemoteIssueUpdate,
  ThemeMode,
  WebSocketEvent,
  WebSocketEventEnvelope,
} from '@/types/schema';

const MUTATION_TTL_MS = 30_000;
const pendingMutationTimers = new Map<string, ReturnType<typeof setTimeout>>();

function normalizeColumn(col: Column, existing?: Column): Column {
  const merged: Column = existing ? { ...existing, ...col } : { ...col };
  // Resolve from incoming `col` first so `wip_limit: 0` with omitted `wipLimit` clears stale limits.
  const resolvedWipLimit =
    col.wipLimit ?? col.wip_limit ?? existing?.wipLimit ?? existing?.wip_limit ?? 0;
  merged.wipLimit = resolvedWipLimit;
  merged.wip_limit = resolvedWipLimit;

  const resolvedWorkspaceId =
    col.workspaceId ?? col.workspace_id ?? existing?.workspaceId ?? existing?.workspace_id;
  if (resolvedWorkspaceId !== undefined) {
    merged.workspaceId = resolvedWorkspaceId;
    merged.workspace_id = resolvedWorkspaceId;
  }

  const resolvedProjectId =
    col.projectId ?? col.project_id ?? existing?.projectId ?? existing?.project_id;
  if (resolvedProjectId !== undefined) {
    merged.projectId = resolvedProjectId;
    merged.project_id = resolvedProjectId;
  }

  return merged;
}

export interface BoardFilters {
  searchQuery: string;
  priority: Priority | null;
  assigneeId: string | null;
  cycleId: string | null;
  labelIds: string[];
}

export type BoardViewMode = 'board' | 'list' | 'archived';

export interface CommentRealtimeSignal {
  type: 'COMMENT_CREATED' | 'COMMENT_UPDATED' | 'COMMENT_DELETED';
  issueId: string;
  comment?: Comment;
  commentId?: string;
  isLocalEcho: boolean;
  receivedAt: number;
}

export interface MoveSnapshot {
  issueId: string;
  previousColumnId: string;
  previousPosition: number;
  previousVersion: number;
  previousColumnName?: string;
  previousColumnCategory?: string;
}

export interface BoardState {
  hydratedProjectId: string | null;
  viewMode: BoardViewMode;
  columnsById: Record<string, Column>;
  columnOrder: string[];
  issuesById: Record<string, Issue>;
  labelsById: Record<string, Label>;
  pendingMutations: Set<string>;
  connectionStatus: ConnectionStatus;
  lastRemoteIssueUpdate: RemoteIssueUpdate | null;
  lastCommentEvent: CommentRealtimeSignal | null;
  activeFilters: BoardFilters;
  isLoading: boolean;
  activeIssueId: string | null;
  currentTheme: ThemeMode;
}

export const useBoardStore = defineStore('board', {
  state: (): BoardState => {
    const savedTheme = (typeof localStorage !== 'undefined' && hasStoredPreferenceConsent()
      ? (localStorage.getItem('traceline-theme') as ThemeMode)
      : 'dark') || 'dark';

    return {
      hydratedProjectId: null,
      viewMode: 'board',
      columnsById: {},
      columnOrder: [],
      issuesById: {},
      labelsById: {},
      pendingMutations: new Set<string>(),
      connectionStatus: 'disconnected',
      lastRemoteIssueUpdate: null,
      lastCommentEvent: null,
      activeFilters: {
        searchQuery: '',
        priority: null,
        assigneeId: null,
        cycleId: null,
        labelIds: [],
      },
      isLoading: false,
      activeIssueId: null,
      currentTheme: savedTheme,
    };
  },

  getters: {
    columns(): Column[] {
      return this.columnOrder.map((id) => this.columnsById[id]).filter(Boolean);
    },

    labels(): Label[] {
      return Object.values(this.labelsById).sort((a, b) =>
        a.name.localeCompare(b.name)
      );
    },

    getIssuesByColumn(): (columnId: string) => Issue[] {
      return (columnId: string): Issue[] => {
        const q = this.activeFilters.searchQuery.toLowerCase().trim();

        return Object.values(this.issuesById)
          .filter((issue: Issue) => {
            const colMatch = issue.columnId === columnId || issue.column_id === columnId;
            if (!colMatch) return false;

            if (q) {
              const titleMatch = issue.title.toLowerCase().includes(q);
              const keyMatch = issue.key ? issue.key.toLowerCase().includes(q) : false;
              const numMatch = issue.number ? `eng-${issue.number}`.includes(q) : false;
              if (!titleMatch && !keyMatch && !numMatch) {
                return false;
              }
            }

            if (this.activeFilters.priority && issue.priority !== this.activeFilters.priority) {
              return false;
            }

            if (this.activeFilters.assigneeId) {
              const issueAssignee = issue.assigneeId || issue.assignee_id;
              if (issueAssignee !== this.activeFilters.assigneeId) {
                return false;
              }
            }

            if (this.activeFilters.cycleId) {
              const issueCycle = issue.cycleId ?? issue.cycle_id ?? null;
              if (issueCycle !== this.activeFilters.cycleId) {
                return false;
              }
            }

            if (this.activeFilters.labelIds.length > 0) {
              const issueLabels = (issue.labels || []).map((l) => l.id);
              const hasMatch = this.activeFilters.labelIds.some((id) =>
                issueLabels.includes(id)
              );
              if (!hasMatch) {
                return false;
              }
            }

            return true;
          })
          .sort((a: Issue, b: Issue) => a.position - b.position);
      };
    },

    filteredIssues(): Issue[] {
      const q = this.activeFilters.searchQuery.toLowerCase().trim();
      const colOrderIndex = new Map<string, number>();
      this.columnOrder.forEach((id, idx) => colOrderIndex.set(id, idx));

      return Object.values(this.issuesById)
        .filter((issue: Issue) => {
          if (q) {
            const titleMatch = issue.title.toLowerCase().includes(q);
            const keyMatch = issue.key ? issue.key.toLowerCase().includes(q) : false;
            const numMatch = issue.number ? `eng-${issue.number}`.includes(q) : false;
            if (!titleMatch && !keyMatch && !numMatch) {
              return false;
            }
          }

          if (this.activeFilters.priority && issue.priority !== this.activeFilters.priority) {
            return false;
          }

          if (this.activeFilters.assigneeId) {
            const issueAssignee = issue.assigneeId || issue.assignee_id;
            if (issueAssignee !== this.activeFilters.assigneeId) {
              return false;
            }
          }

          if (this.activeFilters.cycleId) {
            const issueCycle = issue.cycleId ?? issue.cycle_id ?? null;
            if (issueCycle !== this.activeFilters.cycleId) {
              return false;
            }
          }

          if (this.activeFilters.labelIds.length > 0) {
            const issueLabels = (issue.labels || []).map((l) => l.id);
            const hasMatch = this.activeFilters.labelIds.some((id) =>
              issueLabels.includes(id)
            );
            if (!hasMatch) {
              return false;
            }
          }

          return true;
        })
        .sort((a: Issue, b: Issue) => {
          const colA = colOrderIndex.get(a.columnId || a.column_id || '') ?? Number.MAX_SAFE_INTEGER;
          const colB = colOrderIndex.get(b.columnId || b.column_id || '') ?? Number.MAX_SAFE_INTEGER;
          if (colA !== colB) return colA - colB;
          return a.position - b.position;
        });
    },

    // Backward-compatibility alias
    getIssuesForColumn(): (columnId: string) => Issue[] {
      return this.getIssuesByColumn;
    },

    activeIssue(): Issue | null {
      if (!this.activeIssueId) return null;
      return this.issuesById[this.activeIssueId] || null;
    },

    totalIssueCount(): number {
      return Object.keys(this.issuesById).length;
    },
  },

  actions: {
    hydrateBoard(payload: BoardResponse): void {
      const nextColumnsById: Record<string, Column> = {};
      const sortedColumns = [...(payload.columns || [])].sort((a, b) => a.position - b.position);
      const nextColumnOrder: string[] = [];

      for (const col of sortedColumns) {
        nextColumnsById[col.id] = normalizeColumn(col);
        nextColumnOrder.push(col.id);
      }

      const nextIssuesById: Record<string, Issue> = {};
      for (const issue of payload.issues || []) {
        nextIssuesById[issue.id] = issue;
      }

      const nextLabelsById: Record<string, Label> = {};
      for (const lbl of payload.labels || []) {
        nextLabelsById[lbl.id] = lbl;
      }

      this.columnsById = nextColumnsById;
      this.columnOrder = nextColumnOrder;
      this.issuesById = nextIssuesById;
      this.labelsById = nextLabelsById;
      this.hydratedProjectId = payload.project?.id ?? null;
    },

    upsertLabel(label: Label): void {
      if (!label?.id) return;
      this.labelsById = {
        ...this.labelsById,
        [label.id]: label,
      };
    },

    removeLabel(labelId: string): void {
      if (!labelId) return;
      if (labelId in this.labelsById) {
        const next = { ...this.labelsById };
        delete next[labelId];
        this.labelsById = next;
      }
      if (this.activeFilters.labelIds.includes(labelId)) {
        this.activeFilters.labelIds = this.activeFilters.labelIds.filter((id) => id !== labelId);
      }
    },

    updateColumn(col: Column): void {
      if (!col?.id) return;
      const existing = this.columnsById[col.id];
      this.columnsById[col.id] = normalizeColumn(col, existing);
      const nextOrder = this.columnOrder.includes(col.id)
        ? [...this.columnOrder]
        : [...this.columnOrder, col.id];
      this.columnOrder = nextOrder.sort(
        (a, b) => (this.columnsById[a]?.position ?? 0) - (this.columnsById[b]?.position ?? 0)
      );
    },

    removeColumn(columnId: string): void {
      if (!columnId) return;
      if (columnId in this.columnsById) {
        const next = { ...this.columnsById };
        delete next[columnId];
        this.columnsById = next;
      }
      if (this.columnOrder.includes(columnId)) {
        this.columnOrder = this.columnOrder.filter((id) => id !== columnId);
      }
    },

    upsertIssue(issue: Issue | IssueDetail): void {
      const existing = this.issuesById[issue.id];
      const merged: Issue = existing
        ? {
            ...existing,
            ...issue,
          }
        : { ...issue };

      // Keep camelCase/snake_case column and assignee fields synchronized even when cleared to null
      const resolvedColId = issue.columnId ?? issue.column_id ?? merged.columnId ?? merged.column_id;
      if (resolvedColId) {
        merged.columnId = resolvedColId;
        merged.column_id = resolvedColId;
        const targetCol = this.columnsById[resolvedColId];
        if (!issue.columnName && !issue.column_name && targetCol) {
          merged.columnName = targetCol.name;
          merged.column_name = targetCol.name;
          merged.columnCategory = targetCol.category;
          merged.column_category = targetCol.category;
        }
      }

      const hasExplicitUnassign =
        ('assignee_id' in issue && issue.assignee_id === null && issue.assigneeId === undefined) ||
        ('assigneeId' in issue && issue.assigneeId === null && issue.assignee_id === undefined) ||
        (issue.assigneeId === null && issue.assignee_id === null);

      if (hasExplicitUnassign) {
        merged.assigneeId = null;
        merged.assignee_id = null;
        if (issue.assignee === undefined) {
          merged.assignee = null;
        }
      } else {
        const resolvedAssigneeId = issue.assigneeId ?? issue.assignee_id;
        if (resolvedAssigneeId !== undefined) {
          merged.assigneeId = resolvedAssigneeId;
          merged.assignee_id = resolvedAssigneeId;
        }
      }

      const hasExplicitCycleClear =
        ('cycle_id' in issue && issue.cycle_id === null && issue.cycleId === undefined) ||
        ('cycleId' in issue && issue.cycleId === null && issue.cycle_id === undefined) ||
        (issue.cycleId === null && issue.cycle_id === null);

      if (hasExplicitCycleClear) {
        merged.cycleId = null;
        merged.cycle_id = null;
      } else {
        const resolvedCycleId = issue.cycleId ?? issue.cycle_id;
        if (resolvedCycleId !== undefined) {
          merged.cycleId = resolvedCycleId;
          merged.cycle_id = resolvedCycleId;
        }
      }

      const hasExplicitDueDateClear =
        ('due_date' in issue && issue.due_date === null && issue.dueDate === undefined) ||
        ('dueDate' in issue && issue.dueDate === null && issue.due_date === undefined) ||
        (issue.dueDate === null && issue.due_date === null);
      if (hasExplicitDueDateClear) {
        merged.dueDate = null;
        merged.due_date = null;
      } else {
        const resolvedDueDate = issue.dueDate ?? issue.due_date;
        if (resolvedDueDate !== undefined) {
          merged.dueDate = resolvedDueDate;
          merged.due_date = resolvedDueDate;
        }
      }

      const hasExplicitPointsClear =
        ('estimate_points' in issue && issue.estimate_points === null && issue.estimatePoints === undefined) ||
        ('estimatePoints' in issue && issue.estimatePoints === null && issue.estimate_points === undefined) ||
        (issue.estimatePoints === null && issue.estimate_points === null);
      if (hasExplicitPointsClear) {
        merged.estimatePoints = null;
        merged.estimate_points = null;
      } else {
        const resolvedPoints = issue.estimatePoints ?? issue.estimate_points;
        if (resolvedPoints !== undefined) {
          merged.estimatePoints = resolvedPoints;
          merged.estimate_points = resolvedPoints;
        }
      }

      this.issuesById[issue.id] = merged;
    },

    removeIssue(issueId: string): void {
      if (!issueId) return;
      if (issueId in this.issuesById) {
        const next = { ...this.issuesById };
        delete next[issueId];
        this.issuesById = next;
      }
      if (this.activeIssueId === issueId) {
        this.activeIssueId = null;
      }
      if (this.lastRemoteIssueUpdate?.issueId === issueId) {
        this.lastRemoteIssueUpdate = null;
      }
    },

    optimisticMoveIssue(
      issueId: string,
      targetColumnId: string,
      newPosition: number
    ): MoveSnapshot | null {
      const existing = this.issuesById[issueId];
      if (!existing) {
        return null;
      }

      const snapshot: MoveSnapshot = {
        issueId,
        previousColumnId: existing.columnId || existing.column_id || '',
        previousPosition: existing.position,
        previousVersion: existing.version,
        previousColumnName: existing.columnName ?? existing.column_name,
        previousColumnCategory: existing.columnCategory ?? existing.column_category,
      };

      const targetCol = this.columnsById[targetColumnId];
      this.issuesById[issueId] = {
        ...existing,
        columnId: targetColumnId,
        column_id: targetColumnId,
        position: newPosition,
        ...(targetCol
          ? {
              columnName: targetCol.name,
              column_name: targetCol.name,
              columnCategory: targetCol.category,
              column_category: targetCol.category,
            }
          : {}),
      };

      return snapshot;
    },

    commitMoveIssue(result: MoveIssueResponse): void {
      if (result.issue) {
        this.upsertIssue(result.issue);
      }

      const positions = result.column_positions || result.columnPositions || [];
      if (result.rebalanced && positions.length > 0) {
        for (const pos of positions) {
          const id = pos.issue_id || pos.issueId;
          if (!id) continue;
          const existing = this.issuesById[id];
          if (existing) {
            this.issuesById[id] = {
              ...existing,
              position: pos.position,
              version: pos.version,
            };
          }
        }
      }
    },

    rollbackMoveIssue(snapshot: MoveSnapshot): void {
      const existing = this.issuesById[snapshot.issueId];
      if (!existing) {
        return;
      }

      this.issuesById[snapshot.issueId] = {
        ...existing,
        columnId: snapshot.previousColumnId,
        column_id: snapshot.previousColumnId,
        position: snapshot.previousPosition,
        version: snapshot.previousVersion,
        columnName: snapshot.previousColumnName,
        column_name: snapshot.previousColumnName,
        columnCategory: snapshot.previousColumnCategory,
        column_category: snapshot.previousColumnCategory,
      };
    },

    setFilter(filters: Partial<BoardFilters>): void {
      this.activeFilters = {
        ...this.activeFilters,
        ...filters,
      };
    },

    resetFilters(): void {
      this.activeFilters = {
        searchQuery: '',
        priority: null,
        assigneeId: null,
        cycleId: null,
        labelIds: [],
      };
    },

    setLabelFilter(labelIds: string[]): void {
      this.activeFilters.labelIds = labelIds;
    },

    setSearchFilter(query: string): void {
      this.activeFilters.searchQuery = query;
    },

    setPriorityFilter(priority: Priority | null): void {
      this.activeFilters.priority = priority;
    },

    setAssigneeFilter(assigneeId: string | null): void {
      this.activeFilters.assigneeId = assigneeId;
    },

    setCycleFilter(cycleId: string | null): void {
      this.activeFilters.cycleId = cycleId;
    },

    setViewMode(mode: BoardViewMode): void {
      this.viewMode = mode;
    },

    setActiveIssue(issueId: string | null): void {
      this.activeIssueId = issueId;
      if (!issueId || (this.lastRemoteIssueUpdate && this.lastRemoteIssueUpdate.issueId !== issueId)) {
        this.lastRemoteIssueUpdate = null;
      }
    },

    trackMutation(id: string): void {
      if (!id) return;
      const existingTimer = pendingMutationTimers.get(id);
      if (existingTimer !== undefined) {
        globalThis.clearTimeout(existingTimer);
      }
      this.pendingMutations.add(id);
      const timer = globalThis.setTimeout(() => {
        this.clearMutation(id);
      }, MUTATION_TTL_MS);
      pendingMutationTimers.set(id, timer);
    },

    clearMutation(id: string): void {
      if (!id) return;
      const existingTimer = pendingMutationTimers.get(id);
      if (existingTimer !== undefined) {
        globalThis.clearTimeout(existingTimer);
        pendingMutationTimers.delete(id);
      }
      this.pendingMutations.delete(id);
    },

    setConnectionStatus(status: ConnectionStatus): void {
      this.connectionStatus = status;
    },

    clearRemoteIssueUpdate(issueId?: string): void {
      if (!issueId || this.lastRemoteIssueUpdate?.issueId === issueId) {
        this.lastRemoteIssueUpdate = null;
      }
    },

    clearCommentEvent(issueId?: string): void {
      if (!issueId || this.lastCommentEvent?.issueId === issueId) {
        this.lastCommentEvent = null;
      }
    },

    handleRealtimeEvent(envelope: WebSocketEvent | WebSocketEventEnvelope): void {
      const clientMutationId = envelope.client_mutation_id ?? envelope.clientMutationId ?? null;
      const isLocalEcho = Boolean(clientMutationId && this.pendingMutations.has(clientMutationId));
      if (isLocalEcho && clientMutationId) {
        this.clearMutation(clientMutationId);
      }

      switch (envelope.event) {
        case 'ISSUE_CREATED': {
          const data = envelope.data as IssueCreatedEventData | undefined;
          if (data?.issue) {
            this.upsertIssue(data.issue);
          }
          break;
        }
        case 'ISSUE_UPDATED': {
          const data = envelope.data as IssueUpdatedEventData | undefined;
          if (!data?.issue) break;
          this.upsertIssue(data.issue);

          if (!isLocalEcho && this.activeIssueId === data.issue.id) {
            const stored = this.issuesById[data.issue.id];
            if (stored) {
              this.lastRemoteIssueUpdate = {
                issueId: data.issue.id,
                issue: {
                  ...stored,
                  key: stored.key || `ENG-${stored.number}`,
                },
                receivedAt: Date.now(),
              };
            }
          }
          break;
        }
        case 'ISSUE_MOVED': {
          const data = envelope.data as IssueMovedEventData | undefined;
          if (!data) break;

          const issueId = data.issue?.id ?? data.issue_id ?? data.issueId;
          const columnId =
            data.column_id ?? data.columnId ?? data.issue?.column_id ?? data.issue?.columnId;

          if (data.issue) {
            this.upsertIssue(data.issue);
          } else if (issueId && this.issuesById[issueId]) {
            const existing = this.issuesById[issueId];
            const resolvedColId = columnId || existing.columnId || existing.column_id || '';
            const targetCol = resolvedColId ? this.columnsById[resolvedColId] : undefined;
            this.issuesById[issueId] = {
              ...existing,
              columnId: resolvedColId,
              column_id: resolvedColId,
              position: data.position,
              version: data.version,
              ...(targetCol
                ? {
                    columnName: targetCol.name,
                    column_name: targetCol.name,
                    columnCategory: targetCol.category,
                    column_category: targetCol.category,
                  }
                : {}),
            };
          }

          if (!isLocalEcho && issueId && this.activeIssueId === issueId && this.issuesById[issueId]) {
            const stored = this.issuesById[issueId];
            this.lastRemoteIssueUpdate = {
              issueId,
              issue: {
                ...stored,
                key: stored.key || `ENG-${stored.number}`,
              },
              receivedAt: Date.now(),
            };
          }
          break;
        }
        case 'ISSUE_ARCHIVED': {
          const data = envelope.data as IssueArchivedEventData | undefined;
          const issueId = data?.issue_id ?? data?.issueId ?? data?.issue?.id;
          if (issueId) {
            this.removeIssue(issueId);
          }
          break;
        }
        case 'ISSUE_RESTORED': {
          const data = envelope.data as IssueRestoredEventData | undefined;
          if (data?.issue) {
            this.upsertIssue(data.issue);
          }
          break;
        }
        case 'ISSUE_DELETED': {
          const data = envelope.data as IssueDeletedEventData | undefined;
          const issueId = data?.issue_id ?? data?.issueId;
          if (issueId) {
            this.removeIssue(issueId);
          }
          break;
        }
        case 'COLUMN_UPDATED': {
          const data = envelope.data as ColumnUpdatedEventData | Column | undefined;
          const col =
            data && typeof data === 'object' && 'column' in data
              ? data.column
              : (data as Column | undefined);
          if (col?.id) {
            this.updateColumn(col);
          }
          break;
        }
        case 'COLUMN_DELETED': {
          const data = envelope.data as ColumnDeletedEventData | undefined;
          const columnId = data?.column_id ?? data?.columnId;
          if (columnId) {
            this.removeColumn(columnId);
          }
          break;
        }
        case 'BOARD_REBALANCED': {
          const data = envelope.data as BoardRebalancedEventData | undefined;
          const positions = data?.positions || [];
          for (const pos of positions) {
            const id = pos.issue_id || pos.issueId;
            if (!id) continue;
            const existing = this.issuesById[id];
            if (existing) {
              this.issuesById[id] = {
                ...existing,
                position: pos.position,
                version: pos.version,
              };
            }
          }
          break;
        }
        case 'COMMENT_CREATED': {
          const data = envelope.data as CommentCreatedEventData | undefined;
          const issueId = data?.issue_id ?? data?.issueId ?? data?.comment?.issue_id ?? data?.comment?.issueId;
          if (issueId && data?.comment) {
            this.lastCommentEvent = {
              type: 'COMMENT_CREATED',
              issueId,
              comment: data.comment,
              isLocalEcho,
              receivedAt: Date.now(),
            };
          }
          break;
        }
        case 'COMMENT_UPDATED': {
          const data = envelope.data as CommentUpdatedEventData | undefined;
          const issueId = data?.issue_id ?? data?.issueId ?? data?.comment?.issue_id ?? data?.comment?.issueId;
          if (issueId && data?.comment) {
            this.lastCommentEvent = {
              type: 'COMMENT_UPDATED',
              issueId,
              comment: data.comment,
              isLocalEcho,
              receivedAt: Date.now(),
            };
          }
          break;
        }
        case 'COMMENT_DELETED': {
          const data = envelope.data as CommentDeletedEventData | undefined;
          const issueId = data?.issue_id ?? data?.issueId;
          const commentId = data?.comment_id ?? data?.commentId;
          if (issueId && commentId) {
            this.lastCommentEvent = {
              type: 'COMMENT_DELETED',
              issueId,
              commentId,
              isLocalEcho,
              receivedAt: Date.now(),
            };
          }
          break;
        }
        default:
          break;
      }
    },

    setTheme(theme: ThemeMode): void {
      this.currentTheme = theme;
      if (typeof localStorage !== 'undefined' && useCookieConsentStore().canPersistPreferences) {
        localStorage.setItem('traceline-theme', theme);
      }
      if (typeof document !== 'undefined') {
        if (theme === 'dark') {
          document.documentElement.classList.add('dark');
        } else {
          document.documentElement.classList.remove('dark');
        }
      }
    },

    toggleTheme(): void {
      const nextTheme = this.currentTheme === 'dark' ? 'light' : 'dark';
      this.setTheme(nextTheme);
    },
  },
});
