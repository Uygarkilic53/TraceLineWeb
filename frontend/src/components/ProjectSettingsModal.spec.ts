import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import ProjectSettingsModal from '@/components/ProjectSettingsModal.vue';
import { useBoardStore } from '@/stores/boardStore';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import * as projectApi from '@/api/project';
import type { Project } from '@/types/schema';

vi.mock('@/api/project', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/project')>();
  return {
    ...actual,
    updateProject: vi.fn(),
    deleteProject: vi.fn(),
    createColumn: vi.fn(),
    updateColumn: vi.fn(),
    deleteColumn: vi.fn(),
  };
});

const mockProject: Project = {
  id: 'proj-1',
  workspaceId: 'ws-1',
  name: 'Core Platform',
  key: 'ENG',
  description: 'Backend APIs',
};

describe('ProjectSettingsModal', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setActivePinia(createPinia());
  });

  function setupStores(role: 'owner' | 'admin') {
    const workspaceStore = useWorkspaceStore();
    const boardStore = useBoardStore();
    workspaceStore.setCurrentWorkspace({ id: 'ws-1', name: 'Acme', slug: 'acme', role });
    workspaceStore.setCurrentProject(mockProject);
    workspaceStore.projects = [mockProject];
    boardStore.hydrateBoard({
      project: mockProject,
      columns: [
        { id: 'col-1', projectId: 'proj-1', name: 'Backlog', category: 'backlog', position: 1000, wipLimit: 0 },
        { id: 'col-2', projectId: 'proj-1', name: 'In Progress', category: 'started', position: 2000, wipLimit: 3 },
      ],
      issues: [],
      labels: [],
    });
    return { workspaceStore, boardStore };
  }

  it('saves general project settings and gates delete project on key confirmation', async () => {
    setupStores('owner');
    const queryClient = new QueryClient();
    vi.mocked(projectApi.updateProject).mockResolvedValue({
      ...mockProject,
      name: 'Core V2',
    });
    vi.mocked(projectApi.deleteProject).mockResolvedValue(undefined);

    const wrapper = mount(ProjectSettingsModal, {
      props: { isOpen: true, slug: 'acme', project: mockProject },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });

    await wrapper.find('[data-testid="project-settings-name-input"]').setValue('Core V2');
    await wrapper.find('[data-testid="project-settings-save-btn"]').trigger('submit');
    await flushPromises();
    expect(projectApi.updateProject).toHaveBeenCalledWith('acme', 'proj-1', {
      name: 'Core V2',
      description: 'Backend APIs',
    });

    const delBtn = wrapper.find('[data-testid="delete-project-confirm-btn"]');
    expect((delBtn.element as HTMLButtonElement).disabled).toBe(true);

    await wrapper.find('[data-testid="delete-project-confirm-input"]').setValue('ENG');
    expect((delBtn.element as HTMLButtonElement).disabled).toBe(false);

    await delBtn.trigger('click');
    await flushPromises();
    expect(projectApi.deleteProject).toHaveBeenCalledWith('acme', 'proj-1');
    expect(wrapper.emitted('deleted')).toBeTruthy();
  });

  it('enforces owner-only WIP input, adds columns, and displays 422 COLUMN_NOT_EMPTY errors', async () => {
    const { workspaceStore, boardStore } = setupStores('admin');
    const queryClient = new QueryClient();

    vi.mocked(projectApi.createColumn).mockResolvedValue({
      id: 'col-3',
      projectId: 'proj-1',
      name: 'QA',
      category: 'started',
      position: 3000,
      wipLimit: 0,
    });
    vi.mocked(projectApi.deleteColumn).mockRejectedValue(
      new Error('cannot delete column that still contains issues')
    );

    const wrapper = mount(ProjectSettingsModal, {
      props: { isOpen: true, slug: 'acme', project: mockProject },
      global: { plugins: [[VueQueryPlugin, { queryClient }]] },
    });

    await wrapper.find('[data-testid="project-settings-tab-columns"]').trigger('click');

    // Admin cannot edit WIP limit inputs
    const adminWipInputs = wrapper.findAll('[data-testid="column-wip-input"]');
    expect(adminWipInputs.length).toBe(2);
    expect((adminWipInputs[0].element as HTMLInputElement).disabled).toBe(true);

    // Switch to owner -> WIP limit inputs become enabled
    workspaceStore.setCurrentRole('owner');
    await flushPromises();
    const ownerWipInputs = wrapper.findAll('[data-testid="column-wip-input"]');
    expect((ownerWipInputs[0].element as HTMLInputElement).disabled).toBe(false);

    // Add a new column
    await wrapper.find('[data-testid="new-column-name-input"]').setValue('QA');
    await wrapper.find('[data-testid="add-column-form"]').trigger('submit.prevent');
    await flushPromises();
    expect(projectApi.createColumn).toHaveBeenCalledWith(
      'acme',
      'proj-1',
      expect.objectContaining({ name: 'QA', category: 'started' })
    );
    expect(boardStore.columnsById['col-3']).toBeDefined();

    // Delete non-empty column surfaces inline error
    await wrapper.findAll('[data-testid="delete-column-row-btn"]')[0].trigger('click');
    await flushPromises();
    expect(wrapper.find('[data-testid="project-columns-error"]').text()).toContain('still contains issues');
  });
});
