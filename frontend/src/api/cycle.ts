/**
 * Cycle API Client
 */

import { request } from './client';
import type {
  CreateCycleRequest,
  CycleDetailResponse,
  CycleStatus,
  CycleWithStats,
  UpdateCycleRequest,
} from '@/types/schema';

export async function listCycles(
  slug: string,
  projectId: string,
  status?: CycleStatus | ''
): Promise<CycleWithStats[]> {
  const qs = status ? `?status=${encodeURIComponent(status)}` : '';
  return request<CycleWithStats[]>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/cycles${qs}`,
    { method: 'GET' }
  );
}

export async function createCycle(
  slug: string,
  projectId: string,
  payload: CreateCycleRequest
): Promise<CycleWithStats> {
  return request<CycleWithStats>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}/cycles`,
    {
      method: 'POST',
      body: JSON.stringify(payload),
    }
  );
}

export async function getCycle(slug: string, cycleId: string): Promise<CycleDetailResponse> {
  return request<CycleDetailResponse>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cycles/${encodeURIComponent(cycleId)}`,
    { method: 'GET' }
  );
}

export async function updateCycle(
  slug: string,
  cycleId: string,
  payload: UpdateCycleRequest
): Promise<CycleWithStats> {
  return request<CycleWithStats>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cycles/${encodeURIComponent(cycleId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }
  );
}

export async function deleteCycle(slug: string, cycleId: string): Promise<void> {
  return request<void>(
    `/api/v1/workspaces/${encodeURIComponent(slug)}/cycles/${encodeURIComponent(cycleId)}`,
    { method: 'DELETE' }
  );
}
