/**
 * Traceline Multi-Tenant Workspace Store (Pinia)
 * Manages tenant boundaries, projects, and role memberships.
 */

import { defineStore } from 'pinia';
import { useAuthStore } from '@/stores/authStore';
import { hasStoredPreferenceConsent, useCookieConsentStore } from '@/stores/cookieConsentStore';
import {
  createWorkspace as apiCreateWorkspace,
  getWorkspaces as apiGetWorkspaces,
  getWorkspace as apiGetWorkspace,
  addWorkspaceMember as apiAddWorkspaceMember,
  updateWorkspaceMemberRole as apiUpdateWorkspaceMemberRole,
  removeWorkspaceMember as apiRemoveWorkspaceMember,
  createWorkspaceInvitation as apiCreateWorkspaceInvitation,
  getWorkspaceInvitations as apiGetWorkspaceInvitations,
  cancelWorkspaceInvitation as apiCancelWorkspaceInvitation,
  getNotifications as apiGetNotifications,
  acceptWorkspaceInvitation as apiAcceptWorkspaceInvitation,
  declineWorkspaceInvitation as apiDeclineWorkspaceInvitation,
  updateWorkspace as apiUpdateWorkspace,
  leaveWorkspace as apiLeaveWorkspace,
  deleteWorkspace as apiDeleteWorkspace,
} from '@/api/workspace';
import {
  createProject as apiCreateProject,
  getProjects as apiGetProjects,
  updateProject as apiUpdateProject,
  deleteProject as apiDeleteProject,
  type CreateProjectData,
} from '@/api/project';
import type {
  Workspace,
  WorkspaceWithRole,
  WorkspaceDetail,
  Project,
  MemberDetail,
  WorkspaceRole,
  WorkspaceInvitation,
  AcceptInvitationResult,
  UpdateWorkspaceRequest,
  UpdateProjectRequest,
} from '@/types/schema';

export interface WorkspaceState {
  workspaces: WorkspaceWithRole[];
  currentWorkspace: WorkspaceWithRole | Workspace | null;
  currentRole: WorkspaceRole | null;
  members: MemberDetail[];
  invitations: WorkspaceInvitation[];
  notifications: WorkspaceInvitation[];
  projects: Project[];
  currentProject: Project | null;
  onboardingSkipped: boolean;
  isLoading: boolean;
  errorMessage: string | null;
}

const ONBOARDING_SKIPPED_KEY = 'traceline_onboarding_skipped';

function readOnboardingSkipped(): boolean {
  return (
    typeof localStorage !== 'undefined' &&
    hasStoredPreferenceConsent() &&
    localStorage.getItem(ONBOARDING_SKIPPED_KEY) === 'true'
  );
}

export const useWorkspaceStore = defineStore('workspace', {
  state: (): WorkspaceState => ({
    workspaces: [],
    currentWorkspace: null,
    currentRole: null,
    members: [],
    invitations: [],
    notifications: [],
    projects: [],
    currentProject: null,
    onboardingSkipped: readOnboardingSkipped(),
    isLoading: false,
    errorMessage: null,
  }),

  getters: {
    activeSlug(): string {
      return this.currentWorkspace?.slug || '';
    },

    activeWorkspaceName(): string {
      return this.currentWorkspace?.name || 'Workspace';
    },

    activeProjectKey(): string {
      return this.currentProject?.key || '';
    },

    activeProjectName(): string {
      return this.currentProject?.name || 'Project';
    },

    isOwnerOrAdmin(): boolean {
      return this.currentRole === 'owner' || this.currentRole === 'admin';
    },

    canManageWorkspace(): boolean {
      return this.currentRole === 'owner' || this.currentRole === 'admin';
    },

    canCreateIssue(): boolean {
      return this.currentRole === 'owner' || this.currentRole === 'admin' || this.currentRole === 'member';
    },
  },

  actions: {
    setWorkspaces(workspaces: WorkspaceWithRole[]): void {
      this.workspaces = workspaces;
    },

    setCurrentWorkspace(workspace: WorkspaceWithRole | Workspace | null): void {
      this.currentWorkspace = workspace;
      if (workspace) {
        if ('role' in workspace && workspace.role) {
          this.currentRole = workspace.role;
        } else {
          const matched = this.workspaces.find((w) => w.id === workspace.id || w.slug === workspace.slug);
          this.currentRole = matched?.role || null;
        }
      } else {
        this.currentRole = null;
      }
    },

    setCurrentRole(role: WorkspaceRole | null): void {
      this.currentRole = role;
    },

    setProjects(projects: Project[]): void {
      this.projects = projects;
    },

    setCurrentProject(project: Project | null): void {
      this.currentProject = project;
    },

    setMembers(members: MemberDetail[]): void {
      this.members = members;
    },

    skipOnboarding(): void {
      this.onboardingSkipped = true;
      if (typeof localStorage !== 'undefined' && useCookieConsentStore().canPersistPreferences) {
        localStorage.setItem(ONBOARDING_SKIPPED_KEY, 'true');
      }
    },

    clearOnboardingSkip(): void {
      this.onboardingSkipped = false;
      if (typeof localStorage !== 'undefined') {
        localStorage.removeItem(ONBOARDING_SKIPPED_KEY);
      }
    },

    switchWorkspaceBySlug(slug: string): boolean {
      const match = this.workspaces.find((w) => w.slug === slug);
      if (match) {
        if (this.currentWorkspace?.slug !== slug) {
          this.projects = [];
          this.currentProject = null;
          this.members = [];
          this.invitations = [];
        }
        this.currentWorkspace = match;
        this.currentRole = match.role;
        return true;
      }
      return false;
    },

    reset(): void {
      this.workspaces = [];
      this.currentWorkspace = null;
      this.currentRole = null;
      this.members = [];
      this.invitations = [];
      this.notifications = [];
      this.projects = [];
      this.currentProject = null;
      this.isLoading = false;
      this.errorMessage = null;
    },

    async fetchWorkspaces(): Promise<WorkspaceWithRole[]> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const list = await apiGetWorkspaces();
        this.workspaces = list;

        // If current workspace is not set or not in list, default to first or update role
        if (!this.currentWorkspace && list.length > 0) {
          this.currentWorkspace = list[0];
          this.currentRole = list[0].role;
        } else if (this.currentWorkspace) {
          const match = list.find((w) => w.id === this.currentWorkspace?.id || w.slug === this.currentWorkspace?.slug);
          if (match) {
            this.currentWorkspace = match;
            this.currentRole = match.role;
          }
        }
        return list;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to fetch workspaces';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async fetchWorkspaceDetails(slug: string): Promise<WorkspaceDetail> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const detail = await apiGetWorkspace(slug);
        if (!this.currentWorkspace || this.currentWorkspace.slug === slug) {
          this.members = detail.members || [];
        }
        if (this.currentWorkspace?.slug === slug) {
          this.currentWorkspace = {
            ...this.currentWorkspace,
            ...detail,
          };
        }
        return detail;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to load workspace details';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async fetchProjects(slug: string): Promise<Project[]> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const projects = await apiGetProjects(slug);
        this.projects = projects;
        if (!this.currentProject && projects.length > 0) {
          this.currentProject = projects[0];
        } else if (this.currentProject) {
          const match = projects.find((p) => p.id === this.currentProject?.id);
          if (match) {
            this.currentProject = match;
          } else if (projects.length > 0) {
            this.currentProject = projects[0];
          }
        }
        return projects;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to load projects';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async createWorkspace(name: string, slug: string): Promise<Workspace> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const newWs = await apiCreateWorkspace(name, slug);
        const wsWithRole: WorkspaceWithRole = {
          ...newWs,
          role: 'owner',
        };
        this.workspaces.push(wsWithRole);
        this.currentWorkspace = wsWithRole;
        this.currentRole = 'owner';
        this.projects = [];
        this.currentProject = null;
        this.invitations = [];

        const authStore = useAuthStore();
        if (authStore.user) {
          this.members = [
            {
              id: authStore.user.id,
              user_id: authStore.user.id,
              userId: authStore.user.id,
              fullName: authStore.user.fullName || authStore.user.full_name || authStore.user.email,
              full_name: authStore.user.full_name || authStore.user.fullName || authStore.user.email,
              email: authStore.user.email,
              avatarUrl: authStore.user.avatarUrl ?? authStore.user.avatar_url ?? null,
              avatar_url: authStore.user.avatar_url ?? authStore.user.avatarUrl ?? null,
              role: 'owner',
            },
          ];
        } else {
          this.members = [];
        }

        this.clearOnboardingSkip();
        return newWs;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to create workspace';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async createProject(slug: string, data: CreateProjectData): Promise<Project> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const newProj = await apiCreateProject(slug, data);
        this.projects.push(newProj);
        this.currentProject = newProj;
        return newProj;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to create project';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async addMember(slug: string, email: string, role: WorkspaceRole): Promise<MemberDetail> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const member = await apiAddWorkspaceMember(slug, email, role);
        const existingIndex = this.members.findIndex(
          (m) => m.id === member.id || m.user_id === member.id || m.userId === member.id
        );
        if (existingIndex !== -1) {
          this.members[existingIndex] = member;
        } else {
          this.members.push(member);
        }
        return member;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to invite member';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async updateMemberRole(slug: string, userId: string, role: WorkspaceRole): Promise<MemberDetail> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        const updated = await apiUpdateWorkspaceMemberRole(slug, userId, role);
        const existingIndex = this.members.findIndex(
          (m) =>
            m.id === userId ||
            m.user_id === userId ||
            m.userId === userId ||
            m.id === updated.id
        );
        if (existingIndex !== -1) {
          this.members[existingIndex] = updated;
        } else {
          this.members.push(updated);
        }
        return updated;
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to update member role';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async removeMember(slug: string, userId: string): Promise<void> {
      this.isLoading = true;
      this.errorMessage = null;
      try {
        await apiRemoveWorkspaceMember(slug, userId);
        this.members = this.members.filter(
          (m) => m.id !== userId && m.user_id !== userId && m.userId !== userId
        );
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : 'Failed to remove member';
        this.errorMessage = msg;
        throw err;
      } finally {
        this.isLoading = false;
      }
    },

    async syncWorkspaces(): Promise<WorkspaceWithRole[]> {
      try {
        const list = await apiGetWorkspaces();
        this.workspaces = list;

        if (!this.currentWorkspace && list.length > 0) {
          this.currentWorkspace = list[0];
          this.currentRole = list[0].role;
        } else if (this.currentWorkspace) {
          const match = list.find(
            (w) => w.id === this.currentWorkspace?.id || w.slug === this.currentWorkspace?.slug
          );
          if (match) {
            this.currentWorkspace = match;
            this.currentRole = match.role;
          } else if (list.length > 0) {
            this.currentWorkspace = list[0];
            this.currentRole = list[0].role;
          } else {
            this.currentWorkspace = null;
            this.currentRole = null;
          }
        }
        return list;
      } catch {
        // Silent background sync: preserve existing state on transient errors
        return this.workspaces;
      }
    },

    async syncWorkspaceDetails(slug: string): Promise<void> {
      if (!slug) return;
      try {
        const detail = await apiGetWorkspace(slug);
        if (this.currentWorkspace && this.currentWorkspace.slug !== slug) {
          return;
        }
        this.members = detail.members || [];
        if (this.currentWorkspace?.slug === slug) {
          this.currentWorkspace = {
            ...this.currentWorkspace,
            ...detail,
          };
        }
      } catch {
        // Silent background sync: preserve existing members on transient errors
      }
    },

    async fetchNotifications(): Promise<WorkspaceInvitation[]> {
      try {
        const res = await apiGetNotifications();
        this.notifications = res.invitations || [];
        return this.notifications;
      } catch {
        // Silent background sync: preserve existing notifications on transient errors
        return this.notifications;
      }
    },

    async fetchWorkspaceInvitations(slug: string): Promise<WorkspaceInvitation[]> {
      if (!slug) return this.invitations;
      try {
        const list = await apiGetWorkspaceInvitations(slug);
        this.invitations = list || [];
        return this.invitations;
      } catch {
        // Silent background sync: preserve existing invitations on transient errors
        return this.invitations;
      }
    },

    async inviteMember(slug: string, email: string, role: WorkspaceRole): Promise<WorkspaceInvitation> {
      const invitation = await apiCreateWorkspaceInvitation(slug, email, role);
      const existingIndex = this.invitations.findIndex((inv) => inv.id === invitation.id);
      if (existingIndex !== -1) {
        this.invitations[existingIndex] = invitation;
      } else {
        this.invitations.unshift(invitation);
      }
      return invitation;
    },

    async cancelInvitation(slug: string, invitationId: string): Promise<void> {
      await apiCancelWorkspaceInvitation(slug, invitationId);
      this.invitations = this.invitations.filter((inv) => inv.id !== invitationId);
    },

    async acceptInvitation(invitationId: string): Promise<AcceptInvitationResult> {
      const res = await apiAcceptWorkspaceInvitation(invitationId);
      this.notifications = this.notifications.filter((inv) => inv.id !== invitationId);

      const existingIndex = this.workspaces.findIndex(
        (w) => w.id === res.workspace.id || w.slug === res.workspace.slug
      );
      if (existingIndex !== -1) {
        this.workspaces[existingIndex] = res.workspace;
      } else {
        this.workspaces.push(res.workspace);
      }

      if (!this.currentWorkspace) {
        this.currentWorkspace = res.workspace;
        this.currentRole = res.workspace.role;
      }

      this.clearOnboardingSkip();
      await this.syncWorkspaces();
      if (this.activeSlug && this.activeSlug === res.workspace.slug) {
        await this.syncWorkspaceDetails(this.activeSlug);
      }

      return res;
    },

    async declineInvitation(invitationId: string): Promise<void> {
      await apiDeclineWorkspaceInvitation(invitationId);
      this.notifications = this.notifications.filter((inv) => inv.id !== invitationId);
    },

    async updateWorkspace(slug: string, payload: UpdateWorkspaceRequest): Promise<Workspace> {
      const updated = await apiUpdateWorkspace(slug, payload);
      this.workspaces = this.workspaces.map((w) =>
        w.slug === slug || w.id === updated.id ? { ...w, ...updated } : w
      );
      if (this.currentWorkspace && (this.currentWorkspace.slug === slug || this.currentWorkspace.id === updated.id)) {
        this.currentWorkspace = { ...this.currentWorkspace, ...updated };
      }
      return updated;
    },

    async leaveWorkspace(slug: string): Promise<void> {
      await apiLeaveWorkspace(slug);
      this.workspaces = this.workspaces.filter((w) => w.slug !== slug);
      if (this.currentWorkspace?.slug === slug) {
        const next = this.workspaces[0] || null;
        this.currentWorkspace = next;
        this.currentRole = next ? next.role : null;
        this.projects = [];
        this.currentProject = null;
        this.members = [];
        this.invitations = [];
      }
    },

    async deleteWorkspace(slug: string, confirmSlug: string): Promise<void> {
      await apiDeleteWorkspace(slug, confirmSlug);
      this.workspaces = this.workspaces.filter((w) => w.slug !== slug);
      if (this.currentWorkspace?.slug === slug) {
        const next = this.workspaces[0] || null;
        this.currentWorkspace = next;
        this.currentRole = next ? next.role : null;
        this.projects = [];
        this.currentProject = null;
        this.members = [];
        this.invitations = [];
      }
    },

    async updateProject(slug: string, projectId: string, payload: UpdateProjectRequest): Promise<Project> {
      const updated = await apiUpdateProject(slug, projectId, payload);
      this.projects = this.projects.map((p) => (p.id === updated.id ? { ...p, ...updated } : p));
      if (this.currentProject?.id === updated.id) {
        this.currentProject = { ...this.currentProject, ...updated };
      }
      return updated;
    },

    async deleteProject(slug: string, projectId: string): Promise<void> {
      await apiDeleteProject(slug, projectId);
      this.projects = this.projects.filter((p) => p.id !== projectId);
      if (this.currentProject?.id === projectId) {
        this.currentProject = this.projects[0] || null;
      }
    },
  },
});
