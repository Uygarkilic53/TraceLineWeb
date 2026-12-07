import { request } from './client';
import type { ContactSubmitRequest, MessageResponse } from '@/types/schema';

export async function submitContactMessage(
  payload: ContactSubmitRequest,
): Promise<MessageResponse> {
  return request<MessageResponse>('/api/v1/contact', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}
