/**
 * Project API Client
 */

import { request } from './client';
import type { Project, BoardResponse, Column, WsTicketResponse } from '@/types/schema';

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
