/**
 * Telemetry & Workspace Audit Activity API Client
 */

import { request } from './client';
import type {
  ProjectTelemetryResponse,
  WorkspaceActivityQuery,
  WorkspaceActivityResponse,
} from '@/types/schema';

export async function getWorkspaceActivity(
  slug: string,
  params: WorkspaceActivityQuery = {}
): Promise<WorkspaceActivityResponse> {
  const qs = new URLSearchParams();
  if (params.limit !== undefined) qs.set('limit', String(params.limit));
  if (params.offset !== undefined) qs.set('offset', String(params.offset));
  if (params.actor_id) qs.set('actor_id', params.actor_id);
  if (params.entity_type) qs.set('entity_type', params.entity_type);
  if (params.action_type) qs.set('action_type', params.action_type);
  if (params.q) qs.set('q', params.q);

  const query = qs.toString();
  return request<WorkspaceActivityResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/activity${query ? `?${query}` : ''}`,
    { method: 'GET' }
  );
}

export async function getProjectTelemetry(
  slug: string,
  projectId: string
): Promise<ProjectTelemetryResponse> {
  return request<ProjectTelemetryResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/telemetry`,
    { method: 'GET' }
  );
}
