import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { effectScope, ref, nextTick } from 'vue';
import { setActivePinia, createPinia } from 'pinia';
import { flushPromises } from '@vue/test-utils';
import { useWebSocket, calculateBackoffDelay } from '@/composables/useWebSocket';
import { useAuthStore } from '@/stores/authStore';
import { useBoardStore } from '@/stores/boardStore';
import * as projectApi from '@/api/project';
import type { IssueDetail, User } from '@/types/schema';

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    requestWsTicket: vi.fn(),
  };
});

class MockWebSocket {
  static instances: MockWebSocket[] = [];
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;

  readonly url: string;
  readyState = MockWebSocket.CONNECTING;
  onopen: ((ev: Event) => void) | null = null;
  onmessage: ((ev: MessageEvent) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  onclose: ((ev: CloseEvent) => void) | null = null;
  closeCalls = 0;

  constructor(url: string) {
    this.url = url;
    MockWebSocket.instances.push(this);
  }

  close(): void {
    this.closeCalls++;
    this.readyState = MockWebSocket.CLOSED;
  }

  simulateOpen(): void {
    this.readyState = MockWebSocket.OPEN;
    this.onopen?.(new Event('open'));
  }

  simulateUnexpectedClose(): void {
    this.readyState = MockWebSocket.CLOSED;
    this.onclose?.(new CloseEvent('close', { code: 1006, wasClean: false }));
  }

  simulateMessage(payload: unknown): void {
    this.onmessage?.(new MessageEvent('message', { data: JSON.stringify(payload) }));
  }
}

function makeUser(): User {
  return {
    id: 'usr-1',
    email: 'alice@traceline.dev',
    fullName: 'Alice',
    avatarUrl: null,
    createdAt: '2026-11-25T00:00:00Z',
    updatedAt: '2026-11-25T00:00:00Z',
  };
}

describe('useWebSocket', () => {
  const originalWebSocket = globalThis.WebSocket;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    localStorage.clear();
    MockWebSocket.instances = [];
    vi.stubGlobal('WebSocket', MockWebSocket as unknown as typeof WebSocket);
    setActivePinia(createPinia());

    const authStore = useAuthStore();
    authStore.setSession('tok-1', makeUser());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.stubGlobal('WebSocket', originalWebSocket);
    vi.useRealTimers();
  });

  it('fetches a fresh ticket on initial connect and on every reconnect with exponential backoff', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0);

    vi.mocked(projectApi.requestWsTicket)
      .mockResolvedValueOnce({ ticket: 'ticket-1', expires_in_seconds: 30 })
      .mockResolvedValueOnce({ ticket: 'ticket-2', expires_in_seconds: 30 })
      .mockResolvedValueOnce({ ticket: 'ticket-3', expires_in_seconds: 30 });

    const slug = ref('acme');
    const projectId = ref('proj-1');
    const onReconnected = vi.fn();
    const boardStore = useBoardStore();

    const scope = effectScope();
    let statusRef!: ReturnType<typeof useWebSocket>['connectionStatus'];

    scope.run(() => {
      const ws = useWebSocket({ slug, projectId, onReconnected });
      statusRef = ws.connectionStatus;
    });

    expect(statusRef.value).toBe('connecting');
    expect(boardStore.connectionStatus).toBe('connecting');

    await flushPromises();
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(1);
    expect(projectApi.requestWsTicket).toHaveBeenNthCalledWith(1, 'acme', 'proj-1');
    expect(MockWebSocket.instances).toHaveLength(1);
    expect(MockWebSocket.instances[0].url).toContain('/api/v1/ws?ticket=ticket-1');

    // Initial open should NOT trigger onReconnected
    MockWebSocket.instances[0].simulateOpen();
    expect(statusRef.value).toBe('connected');
    expect(boardStore.connectionStatus).toBe('connected');
    expect(onReconnected).not.toHaveBeenCalled();

    // First unexpected drop -> 1000ms backoff (attempt 0)
    MockWebSocket.instances[0].simulateUnexpectedClose();
    expect(statusRef.value).toBe('reconnecting');
    expect(boardStore.connectionStatus).toBe('reconnecting');

    await vi.advanceTimersByTimeAsync(999);
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(2);
    expect(MockWebSocket.instances).toHaveLength(2);
    expect(MockWebSocket.instances[1].url).toContain('/api/v1/ws?ticket=ticket-2');

    // Dropping before open -> attempt 1 backoff = 2000ms
    MockWebSocket.instances[1].simulateUnexpectedClose();
    expect(statusRef.value).toBe('reconnecting');

    await vi.advanceTimersByTimeAsync(1999);
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(3);
    expect(MockWebSocket.instances[2].url).toContain('/api/v1/ws?ticket=ticket-3');

    // Reconnect succeeds -> triggers onReconnected callback
    MockWebSocket.instances[2].simulateOpen();
    expect(statusRef.value).toBe('connected');
    expect(onReconnected).toHaveBeenCalledTimes(1);

    scope.stop();
    expect(statusRef.value).toBe('disconnected');
  });

  it('computes exponential backoff capped at 30s plus jitter', () => {
    vi.spyOn(Math, 'random').mockReturnValue(0.5);
    expect(calculateBackoffDelay(0)).toBe(1250);
    expect(calculateBackoffDelay(1)).toBe(2250);
    expect(calculateBackoffDelay(2)).toBe(4250);
    expect(calculateBackoffDelay(3)).toBe(8250);
    expect(calculateBackoffDelay(4)).toBe(16250);
    expect(calculateBackoffDelay(5)).toBe(30250);
    expect(calculateBackoffDelay(10)).toBe(30250);
  });

  it('tears down cleanly on project switch, logout, and scope dispose', async () => {
    vi.mocked(projectApi.requestWsTicket)
      .mockResolvedValueOnce({ ticket: 't-proj-1', expires_in_seconds: 30 })
      .mockResolvedValueOnce({ ticket: 't-proj-2', expires_in_seconds: 30 });

    const slug = ref('acme');
    const projectId = ref('proj-1');
    const authStore = useAuthStore();
    const boardStore = useBoardStore();

    const scope = effectScope();
    let statusRef!: ReturnType<typeof useWebSocket>['connectionStatus'];

    scope.run(() => {
      statusRef = useWebSocket({ slug, projectId }).connectionStatus;
    });

    await flushPromises();
    const firstSocket = MockWebSocket.instances[0];
    firstSocket.simulateOpen();
    expect(statusRef.value).toBe('connected');

    // Switch project -> closes first socket cleanly and opens new connection
    projectId.value = 'proj-2';
    await nextTick();
    await flushPromises();

    expect(firstSocket.closeCalls).toBe(1);
    expect(MockWebSocket.instances).toHaveLength(2);
    expect(projectApi.requestWsTicket).toHaveBeenNthCalledWith(2, 'acme', 'proj-2');
    const secondSocket = MockWebSocket.instances[1];
    secondSocket.simulateOpen();
    expect(statusRef.value).toBe('connected');

    // Logout -> closes socket and sets disconnected without scheduling reconnect
    authStore.clearSession();
    await nextTick();
    expect(secondSocket.closeCalls).toBe(1);
    expect(statusRef.value).toBe('disconnected');
    expect(boardStore.connectionStatus).toBe('disconnected');

    await vi.advanceTimersByTimeAsync(5000);
    expect(projectApi.requestWsTicket).toHaveBeenCalledTimes(2);

    scope.stop();
  });

  it('dispatches incoming JSON events to boardStore and calls onIssueRemoteUpdate only for remote updates', async () => {
    vi.mocked(projectApi.requestWsTicket).mockResolvedValueOnce({
      ticket: 't-events',
      expires_in_seconds: 30,
    });

    const slug = ref('acme');
    const projectId = ref('proj-1');
    const onIssueRemoteUpdate = vi.fn();
    const boardStore = useBoardStore();

    const issue: IssueDetail = {
      id: 'iss-1',
      workspaceId: 'ws-1',
      projectId: 'proj-1',
      columnId: 'col-todo',
      number: 1,
      key: 'ENG-1',
      title: 'Initial',
      description: null,
      priority: 'medium',
      assigneeId: null,
      position: 1000,
      version: 1,
    };

    boardStore.hydrateBoard({
      project: { id: 'proj-1', name: 'Eng', key: 'ENG', description: null },
      columns: [{ id: 'col-todo', name: 'Todo', category: 'unstarted', position: 1000 }],
      issues: [issue],
      labels: [],
    });

    const scope = effectScope();
    scope.run(() => {
      useWebSocket({ slug, projectId, onIssueRemoteUpdate });
    });

    await flushPromises();
    const sock = MockWebSocket.instances[0];
    sock.simulateOpen();

    // Local echo -> suppressed from onIssueRemoteUpdate
    boardStore.trackMutation('mut-local');
    sock.simulateMessage({
      event: 'ISSUE_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-1',
      client_mutation_id: 'mut-local',
      timestamp: '2026-11-25T16:50:00Z',
      data: { issue: { ...issue, title: 'Local update', version: 2 } },
    });

    expect(boardStore.issuesById['iss-1'].title).toBe('Local update');
    expect(boardStore.pendingMutations.has('mut-local')).toBe(false);
    expect(onIssueRemoteUpdate).not.toHaveBeenCalled();

    // Remote update -> updates store AND notifies onIssueRemoteUpdate
    sock.simulateMessage({
      event: 'ISSUE_UPDATED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-2',
      client_mutation_id: 'mut-remote',
      timestamp: '2026-11-25T16:50:05Z',
      data: { issue: { ...issue, title: 'Remote update', version: 3 } },
    });

    expect(boardStore.issuesById['iss-1'].title).toBe('Remote update');
    expect(boardStore.issuesById['iss-1'].version).toBe(3);
    expect(onIssueRemoteUpdate).toHaveBeenCalledWith('iss-1');

    // Remote archive -> removes issue from store
    sock.simulateMessage({
      event: 'ISSUE_ARCHIVED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-2',
      client_mutation_id: 'mut-remote-arch',
      timestamp: '2026-11-25T16:50:10Z',
      data: { issue_id: 'iss-1' },
    });
    expect(boardStore.issuesById['iss-1']).toBeUndefined();
    expect(onIssueRemoteUpdate).toHaveBeenCalledWith('iss-1');

    // Remote restore -> adds issue back to store
    sock.simulateMessage({
      event: 'ISSUE_RESTORED',
      workspace_id: 'ws-1',
      project_id: 'proj-1',
      actor_id: 'usr-2',
      client_mutation_id: 'mut-remote-rest',
      timestamp: '2026-11-25T16:50:15Z',
      data: { issue: { ...issue, version: 4 } },
    });
    expect(boardStore.issuesById['iss-1']).toBeDefined();
    expect(boardStore.issuesById['iss-1'].version).toBe(4);

    scope.stop();
  });
});
