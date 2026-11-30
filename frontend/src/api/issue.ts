/**
 * Issue API Client
 */

import { request } from './client';
import type {
  Comment,
  CreateCommentRequest,
  IssueDetail,
  IssueWithTimeline,
  MoveIssueRequest,
  MoveIssueResponse,
  Priority,
  UpdateCommentRequest,
  UpdateIssueRequest,
} from '@/types/schema';

export interface CreateIssueData {
  title: string;
  description?: string;
  column_id: string;
  cycle_id?: string | null;
  priority?: Priority;
  assignee_id?: string | null;
  client_mutation_id?: string;
}

export async function createIssue(
  slug: string,
  projectId: string,
  data: CreateIssueData
): Promise<IssueDetail> {
  return request<IssueDetail>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/issues`,
    {
      method: 'POST',
      body: JSON.stringify(data),
    }
  );
}

export async function getIssue(slug: string, issueId: string): Promise<IssueWithTimeline> {
  return request<IssueWithTimeline>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}`,
    {
      method: 'GET',
    }
  );
}

export async function moveIssue(
  slug: string,
  issueId: string,
  payload: MoveIssueRequest
): Promise<MoveIssueResponse> {
  return request<MoveIssueResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/move`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function updateIssue(
  slug: string,
  issueId: string,
  payload: UpdateIssueRequest
): Promise<IssueDetail> {
  return request<IssueDetail>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function createComment(
  slug: string,
  issueId: string,
  payload: CreateCommentRequest
): Promise<Comment> {
  return request<Comment>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    }
  );
}

export async function updateComment(
  slug: string,
  issueId: string,
  commentId: string,
  payload: UpdateCommentRequest
): Promise<Comment> {
  return request<Comment>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments/${encodeURIComponent(commentId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function deleteComment(
  slug: string,
  issueId: string,
  commentId: string,
  clientMutationId?: string
): Promise<void> {
  const qs = clientMutationId ? `?client_mutation_id=${encodeURIComponent(clientMutationId)}` : '';
  return request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments/${encodeURIComponent(commentId)}${qs}`,
    {
      method: 'DELETE',
    }
  );
}
