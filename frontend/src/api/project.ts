/**
 * Project API Client
 */

import { request } from './client';
import type {
  Project,
  BoardResponse,
  Column,
  WsTicketResponse,
  UpdateProjectRequest,
  CreateColumnRequest,
  UpdateColumnRequest,
} from '@/types/schema';

export interface CreateProjectData {
  name: string;
  key: string;
  description?: string;
}

export async function createProject(slug: string, data: CreateProjectData): Promise<Project> {
  return request<Project>(`/api/v1/workspaces/${encodeURIComponent(slug)}/projects`, {
    method: 'POST',
    body: JSON.stringify(data),
  });
}

export async function getProjects(slug: string): Promise<Project[]> {
  return request<Project[]>(`/api/v1/workspaces/${encodeURIComponent(slug)}/projects`, {
    method: 'GET',
  });
}

export async function getBoard(slug: string, projectId: string): Promise<BoardResponse> {
  return request<BoardResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/board`,
    {
      method: 'GET',
    }
  );
}

export async function requestWsTicket(slug: string, projectId: string): Promise<WsTicketResponse> {
  return request<WsTicketResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/ws-ticket`,
    {
      method: 'POST',
    }
  );
}

export async function updateColumnWipLimit(
  slug: string,
  projectId: string,
  columnId: string,
  wipLimit: number,
  clientMutationId?: string
): Promise<Column> {
  return request<Column>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/columns/${encodeURIComponent(columnId)}`,
    {
      method: 'PATCH',
      headers: clientMutationId ? { client_mutation_id: clientMutationId } : undefined,
      body: JSON.stringify({
        wip_limit: wipLimit,
        ...(clientMutationId ? { client_mutation_id: clientMutationId } : {}),
      }),
    }
  );
}

export async function updateProject(
  slug: string,
  projectId: string,
  payload: UpdateProjectRequest
): Promise<Project> {
  return request<Project>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function deleteProject(slug: string, projectId: string): Promise<void> {
  await request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}`,
    {
      method: 'DELETE',
    }
  );
}

export async function createColumn(
  slug: string,
  projectId: string,
  payload: CreateColumnRequest
): Promise<Column> {
  return request<Column>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/columns`,
    {
      method: 'POST',
      headers: payload.client_mutation_id ? { client_mutation_id: payload.client_mutation_id } : undefined,
      body: JSON.stringify(payload),
    }
  );
}

export async function updateColumn(
  slug: string,
  projectId: string,
  columnId: string,
  payload: UpdateColumnRequest
): Promise<Column> {
  return request<Column>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/columns/${encodeURIComponent(columnId)}`,
    {
      method: 'PATCH',
      headers: payload.client_mutation_id ? { client_mutation_id: payload.client_mutation_id } : undefined,
      body: JSON.stringify(payload),
    }
  );
}

export async function deleteColumn(
  slug: string,
  projectId: string,
  columnId: string,
  clientMutationId?: string
): Promise<void> {
  await request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/columns/${encodeURIComponent(columnId)}`,
    {
      method: 'DELETE',
      headers: clientMutationId ? { client_mutation_id: clientMutationId } : undefined,
    }
  );
}
