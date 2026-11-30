/**
 * Toast Notification Composable adhering to frontend/AGENTS.md Section 2.5
 */

import type { StandardErrorEnvelope } from '@/types/schema';

export type ToastType = 'success' | 'error' | 'warning' | 'info';

export interface ToastAction {
  label: string;
  onClick: () => void | Promise<void>;
}

export interface ToastOptions {
  id?: string;
  title?: string;
  duration?: number;
  action?: ToastAction;
  dismissible?: boolean;
}

export interface ToastItem extends ToastOptions {
  id: string;
  type: ToastType;
  message: string;
  createdAt: number;
}

export interface UseToastReturn {
  success: (message: string, options?: ToastOptions) => string;
  error: (message: string, options?: ToastOptions) => string;
  warning: (message: string, options?: ToastOptions) => string;
  info: (message: string, options?: ToastOptions) => string;
  dismiss: (id: string) => void;
  clearAll: () => void;
  getToasts: () => ToastItem[];
  subscribe: (listener: (toasts: ToastItem[]) => void) => () => void;
}

// In-memory global toast store with subscriber pattern
class ToastStore {
  private toasts: ToastItem[] = [];
  private listeners: Array<(toasts: ToastItem[]) => void> = [];
  private timerMap: Map<string, number> = new Map();
  private maxVisible = 3;

  public subscribe(listener: (toasts: ToastItem[]) => void): () => void {
    this.listeners.push(listener);
    listener([...this.toasts]);
    return () => {
      this.listeners = this.listeners.filter((l) => l !== listener);
    };
  }

  public getToasts(): ToastItem[] {
    return [...this.toasts];
  }

  public add(type: ToastType, message: string, options: ToastOptions = {}): string {
    const id = options.id || `toast_${Date.now()}_${Math.random().toString(36).substring(2, 9)}`;

    // Deduplicate repeated identical messages or duplicate IDs (frontend/AGENTS.md Section 2)
    const duplicate = this.toasts.find(
      (t) => t.id === id || (t.message === message && t.type === type)
    );
    if (duplicate) {
      this.dismiss(duplicate.id);
    }

    const item: ToastItem = {
      id,
      type,
      message,
      title: options.title,
      duration: options.duration ?? this.getDefaultDuration(type),
      action: options.action,
      dismissible: options.dismissible ?? true,
      createdAt: Date.now(),
    };

    // FIFO queue capped to maxVisible
    if (this.toasts.length >= this.maxVisible) {
      const removed = this.toasts.shift();
      if (removed) {
        this.clearTimer(removed.id);
      }
    }

    this.toasts.push(item);
    this.notify();

    if (item.duration && item.duration > 0) {
      const timer = window.setTimeout(() => {
        this.dismiss(id);
      }, item.duration);
      this.timerMap.set(id, timer);
    }

    return id;
  }

  public dismiss(id: string): void {
    this.clearTimer(id);
    this.toasts = this.toasts.filter((t) => t.id !== id);
    this.notify();
  }

  public clearAll(): void {
    for (const id of this.timerMap.keys()) {
      this.clearTimer(id);
    }
    this.toasts = [];
    this.notify();
  }

  private clearTimer(id: string): void {
    const timer = this.timerMap.get(id);
    if (timer) {
      window.clearTimeout(timer);
      this.timerMap.delete(id);
    }
  }

  private getDefaultDuration(type: ToastType): number {
    switch (type) {
      case 'success':
      case 'info':
        return 3500;
      case 'warning':
        return 5000;
      case 'error':
        return 8000;
    }
  }

  private notify(): void {
    const copy = [...this.toasts];
    for (const listener of this.listeners) {
      listener(copy);
    }
  }
}

const globalToastStore = new ToastStore();

export function useToast(): UseToastReturn {
  return {
    success: (message: string, options?: ToastOptions) =>
      globalToastStore.add('success', message, options),
    error: (message: string, options?: ToastOptions) =>
      globalToastStore.add('error', message, options),
    warning: (message: string, options?: ToastOptions) =>
      globalToastStore.add('warning', message, options),
    info: (message: string, options?: ToastOptions) =>
      globalToastStore.add('info', message, options),
    dismiss: (id: string) => globalToastStore.dismiss(id),
    clearAll: () => globalToastStore.clearAll(),
    getToasts: () => globalToastStore.getToasts(),
    subscribe: (listener: (toasts: ToastItem[]) => void) =>
      globalToastStore.subscribe(listener),
  };
}

export function getErrorMessage(error: unknown, fallback: string): string {
  if (typeof error === 'object' && error !== null && 'response' in error) {
    const axiosError = error as { response?: { data?: StandardErrorEnvelope } };
    const apiError = axiosError.response?.data?.error;
    if (apiError?.message) {
      return apiError.message;
    }
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}
