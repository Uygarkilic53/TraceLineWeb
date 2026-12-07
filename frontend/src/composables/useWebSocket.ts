/**
 * WebSocket Real-Time Board Sync Composable
 * - Requests short-lived single-use ticket before connecting and on every reconnect
 * - Exponential backoff with jitter (1s -> 2s -> 4s -> 8s -> 16s -> max 30s)
 * - Syncs reactive connectionStatus to boardStore
 * - Triggers quiet background refetch on reconnect
 * - Cleanly tears down on project/slug change, logout, or scope dispose
 */

import { ref, watch, onScopeDispose, getCurrentScope, type Ref } from 'vue';
import { requestWsTicket } from '@/api/project';
import { useAuthStore } from '@/stores/authStore';
import { useBoardStore } from '@/stores/boardStore';
import type {
  ConnectionStatus,
  IssueArchivedEventData,
  IssueDeletedEventData,
  IssueMovedEventData,
  IssueRestoredEventData,
  IssueUpdatedEventData,
  WebSocketEventEnvelope,
} from '@/types/schema';

export interface UseWebSocketOptions {
  slug: Ref<string>;
  projectId: Ref<string>;
  onReconnected?: () => void;
  onIssueRemoteUpdate?: (issueId: string) => void;
}

export interface UseWebSocketReturn {
  connectionStatus: Ref<ConnectionStatus>;
  disconnect: () => void;
  reconnect: () => void;
}

const BASE_BACKOFF_MS = 1000;
const MAX_BACKOFF_MS = 30_000;
const JITTER_MS = 500;

export function calculateBackoffDelay(attempt: number): number {
  const exp = Math.min(MAX_BACKOFF_MS, BASE_BACKOFF_MS * Math.pow(2, attempt));
  const jitter = Math.floor(Math.random() * JITTER_MS);
  return exp + jitter;
}

function buildWebSocketUrl(ticket: string): string {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${window.location.host}/api/v1/ws?ticket=${encodeURIComponent(ticket)}`;
}

function extractRemoteIssueId(envelope: WebSocketEventEnvelope): string | null {
  if (envelope.event === 'ISSUE_UPDATED') {
    const data = envelope.data as IssueUpdatedEventData | undefined;
    return data?.issue?.id ?? null;
  }
  if (envelope.event === 'ISSUE_MOVED') {
    const data = envelope.data as IssueMovedEventData | undefined;
    return data?.issue?.id ?? data?.issue_id ?? data?.issueId ?? null;
  }
  if (envelope.event === 'ISSUE_ARCHIVED') {
    const data = envelope.data as IssueArchivedEventData | undefined;
    return data?.issue_id ?? data?.issueId ?? data?.issue?.id ?? null;
  }
  if (envelope.event === 'ISSUE_RESTORED') {
    const data = envelope.data as IssueRestoredEventData | undefined;
    return data?.issue?.id ?? data?.issue_id ?? data?.issueId ?? null;
  }
  if (envelope.event === 'ISSUE_DELETED') {
    const data = envelope.data as IssueDeletedEventData | undefined;
    return data?.issue_id ?? data?.issueId ?? null;
  }
  return null;
}

export function useWebSocket(options: UseWebSocketOptions): UseWebSocketReturn {
  const authStore = useAuthStore();
  const boardStore = useBoardStore();

  const connectionStatus = ref<ConnectionStatus>('disconnected');
  let activeSocket: WebSocket | null = null;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let reconnectAttempt = 0;
  let hasConnectedOnce = false;
  let connectionAttemptId = 0;
  let disposed = false;

  function setStatus(status: ConnectionStatus): void {
    connectionStatus.value = status;
    boardStore.setConnectionStatus(status);
  }

  function clearReconnectTimer(): void {
    if (reconnectTimer !== null) {
      globalThis.clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function closeActiveSocket(): void {
    if (!activeSocket) return;
    const sock = activeSocket;
    activeSocket = null;
    sock.onopen = null;
    sock.onmessage = null;
    sock.onerror = null;
    sock.onclose = null;
    try {
      sock.close();
    } catch {
      // Ignore errors when closing an already closed socket
    }
  }

  function teardown(resetSessionFlags: boolean): void {
    connectionAttemptId++;
    clearReconnectTimer();
    closeActiveSocket();
    if (resetSessionFlags) {
      reconnectAttempt = 0;
      hasConnectedOnce = false;
    }
    setStatus('disconnected');
  }

  function scheduleReconnect(slug: string, projectId: string): void {
    if (disposed || !authStore.isAuthenticated) {
      setStatus('disconnected');
      return;
    }
    if (options.slug.value !== slug || options.projectId.value !== projectId) {
      return;
    }

    clearReconnectTimer();
    const delay = calculateBackoffDelay(reconnectAttempt);
    reconnectAttempt++;
    setStatus('reconnecting');

    const scheduledAttemptId = connectionAttemptId;
    reconnectTimer = globalThis.setTimeout(() => {
      reconnectTimer = null;
      if (disposed || scheduledAttemptId !== connectionAttemptId) return;
      void openConnection(slug, projectId, true);
    }, delay);
  }

  async function openConnection(slug: string, projectId: string, isReconnect: boolean): Promise<void> {
    if (disposed || !authStore.isAuthenticated || !slug || !projectId) {
      setStatus('disconnected');
      return;
    }

    const attemptId = ++connectionAttemptId;
    clearReconnectTimer();
    closeActiveSocket();
    setStatus(isReconnect ? 'reconnecting' : 'connecting');

    let ticket: string;
    try {
      const response = await requestWsTicket(slug, projectId);
      ticket = response.ticket;
    } catch {
      if (
        disposed ||
        attemptId !== connectionAttemptId ||
        !authStore.isAuthenticated ||
        options.slug.value !== slug ||
        options.projectId.value !== projectId
      ) {
        return;
      }
      scheduleReconnect(slug, projectId);
      return;
    }

    if (
      disposed ||
      attemptId !== connectionAttemptId ||
      !authStore.isAuthenticated ||
      options.slug.value !== slug ||
      options.projectId.value !== projectId ||
      !ticket
    ) {
      return;
    }

    const socket = new WebSocket(buildWebSocketUrl(ticket));
    activeSocket = socket;

    socket.onopen = () => {
      if (disposed || socket !== activeSocket || attemptId !== connectionAttemptId) {
        return;
      }
      const wasReconnect = hasConnectedOnce || isReconnect;
      hasConnectedOnce = true;
      reconnectAttempt = 0;
      setStatus('connected');

      if (wasReconnect) {
        options.onReconnected?.();
      }
    };

    socket.onmessage = (event: MessageEvent) => {
      if (disposed || socket !== activeSocket) return;
      if (typeof event.data !== 'string') return;

      let envelope: WebSocketEventEnvelope;
      try {
        envelope = JSON.parse(event.data) as WebSocketEventEnvelope;
      } catch {
        return;
      }

      if (!envelope || typeof envelope.event !== 'string') {
        return;
      }

      const clientMutationId = envelope.client_mutation_id ?? envelope.clientMutationId ?? null;
      const isLocalEcho = Boolean(
        clientMutationId && boardStore.pendingMutations.has(clientMutationId)
      );

      boardStore.handleRealtimeEvent(envelope);

      if (!isLocalEcho && options.onIssueRemoteUpdate) {
        const issueId = extractRemoteIssueId(envelope);
        if (issueId) {
          options.onIssueRemoteUpdate(issueId);
        }
      }
    };

    socket.onerror = () => {
      // Browser/jsdom follows error with close; reconnect is handled in onclose
    };

    socket.onclose = () => {
      if (socket !== activeSocket) {
        return;
      }
      activeSocket = null;

      if (disposed || attemptId !== connectionAttemptId) {
        return;
      }

      if (
        !authStore.isAuthenticated ||
        options.slug.value !== slug ||
        options.projectId.value !== projectId
      ) {
        setStatus('disconnected');
        return;
      }

      scheduleReconnect(slug, projectId);
    };
  }

  function disconnect(): void {
    teardown(true);
  }

  function reconnect(): void {
    const slug = options.slug.value;
    const projectId = options.projectId.value;
    if (!slug || !projectId || !authStore.isAuthenticated || disposed) {
      teardown(true);
      return;
    }
    reconnectAttempt = 0;
    void openConnection(slug, projectId, hasConnectedOnce);
  }

  watch(
    [options.slug, options.projectId, () => authStore.isAuthenticated],
    ([slug, projectId, isAuthenticated]) => {
      teardown(true);
      if (isAuthenticated && slug && projectId && !disposed) {
        void openConnection(slug, projectId, false);
      }
    },
    { immediate: true }
  );

  if (getCurrentScope()) {
    onScopeDispose(() => {
      disposed = true;
      teardown(true);
    });
  }

  return {
    connectionStatus,
    disconnect,
    reconnect,
  };
}
