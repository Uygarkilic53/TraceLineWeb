/**
 * Fractional Indexing & Optimistic Kanban Move Composable
 * - Calculates float64 fractional positions for O(1) column moves/reordering
 * - Optimistically mutates normalized boardStore state
 * - Commits server versions / rebalanced column positions on 200 OK
 * - Rolls back immediately and surfaces error toast on 422/409/network failures
 * - Never fires a toast on successful drag-and-drop (frontend/AGENTS.md Section 2)
 */

import { ref } from 'vue';
import { ApiError } from '@/api/client';
import { moveIssue as apiMoveIssue } from '@/api/issue';
import { useBoardStore } from '@/stores/boardStore';
import { useToast } from '@/composables/useToast';
import type { Issue, IssueDetail } from '@/types/schema';

export const DEFAULT_INITIAL_POSITION = 1000.0;
export const DEFAULT_POSITION_STEP = 1000.0;

/**
 * Computes the new fractional position when moving an issue into a column at `targetIndex`.
 * Excludes `movingIssueId` from `targetColumnIssues` so same-column reorders compute exact neighbors.
 */
export function calculateMovePosition(
  targetColumnIssues: Issue[],
  targetIndex: number,
  movingIssueId?: string
): number {
  const filtered = [...targetColumnIssues]
    .filter((issue) => issue.id !== movingIssueId)
    .sort((a, b) => a.position - b.position);

  if (filtered.length === 0) {
    return DEFAULT_INITIAL_POSITION;
  }

  if (targetIndex <= 0) {
    const first = filtered[0];
    return first.position > 0 ? first.position / 2.0 : 0.0001;
  }

  if (targetIndex >= filtered.length) {
    const last = filtered[filtered.length - 1];
    return last.position + DEFAULT_POSITION_STEP;
  }

  const prev = filtered[targetIndex - 1];
  const next = filtered[targetIndex];
  return (prev.position + next.position) / 2.0;
}

export function generateClientMutationId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `mut_${Date.now()}_${Math.random().toString(36).slice(2, 11)}`;
}

export function useOptimisticMove() {
  const boardStore = useBoardStore();
  const toast = useToast();
  const isMoving = ref(false);

  async function moveIssue(
    slug: string,
    issueId: string,
    targetColumnId: string,
    newPosition: number
  ): Promise<boolean> {
    const existing = boardStore.issuesById[issueId];
    if (!existing) {
      return false;
    }

    const clientMutationId = generateClientMutationId();
    const snapshot = boardStore.optimisticMoveIssue(issueId, targetColumnId, newPosition);
    if (!snapshot) {
      return false;
    }

    boardStore.trackMutation(clientMutationId);
    isMoving.value = true;
    try {
      const response = await apiMoveIssue(slug, issueId, {
        target_column_id: targetColumnId,
        new_position: newPosition,
        version: snapshot.previousVersion,
        client_mutation_id: clientMutationId,
      });

      boardStore.commitMoveIssue(response);
      return true;
    } catch (err: unknown) {
      boardStore.clearMutation(clientMutationId);
      if (err instanceof ApiError && (err.status === 409 || err.code === 'VERSION_CONFLICT')) {
        const details = err.details as { current_issue?: IssueDetail } | undefined;
        if (details?.current_issue) {
          boardStore.upsertIssue(details.current_issue);
        } else {
          boardStore.rollbackMoveIssue(snapshot);
        }
      } else {
        boardStore.rollbackMoveIssue(snapshot);
      }

      const errorMessage =
        err instanceof ApiError || err instanceof Error
          ? err.message
          : 'Failed to move issue. Changes reverted.';
      toast.error(errorMessage);
      return false;
    } finally {
      isMoving.value = false;
    }
  }

  async function moveIssueToIndex(
    slug: string,
    issueId: string,
    targetColumnId: string,
    targetIndex: number
  ): Promise<boolean> {
    const columnIssues = boardStore.getIssuesByColumn(targetColumnId);
    const newPosition = calculateMovePosition(columnIssues, targetIndex, issueId);
    return moveIssue(slug, issueId, targetColumnId, newPosition);
  }

  return {
    isMoving,
    moveIssue,
    moveIssueToIndex,
    calculateMovePosition,
  };
}
