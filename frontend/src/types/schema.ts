/**
 * Traceline TypeScript Schema & DTO Definitions
 * Generated from Database Schema v1 & Stitch UI Specifications.
 * Strict typing enforced: Zero `any` types.
 */

// ==========================================
// 1. Primitive Enums & Union Types
// ==========================================

export type WorkspaceRole = 'owner' | 'admin' | 'member' | 'viewer';

export type InvitationStatus = 'pending' | 'accepted' | 'declined' | 'canceled';

export type ColumnCategory =
  | 'backlog'
  | 'unstarted'
  | 'started'
  | 'completed'
  | 'canceled';

export type Priority = 'urgent' | 'high' | 'medium' | 'low' | 'none';

export type CycleStatus = 'upcoming' | 'active' | 'completed';

export type ThemeMode = 'dark' | 'light' | 'system';

export type ConnectionStatus = 'connecting' | 'connected' | 'reconnecting' | 'disconnected';

export interface WsTicketResponse {
  ticket: string;
  expires_in_seconds: number;
}

export interface RemoteIssueUpdate {
  issueId: string;
  issue: IssueDetail;
  receivedAt: number;
}

export type ActionType =
  | 'created'
  | 'updated'
  | 'moved'
  | 'status_changed'
  | 'priority_changed'
  | 'assigned'
  | 'comment'
  | 'rebalanced'
  | 'ISSUE_CREATED'
  | 'ISSUE_UPDATED'
  | 'ISSUE_MOVED'
  | 'ISSUE_ARCHIVED'
  | 'ISSUE_RESTORED'
  | 'ISSUE_DELETED'
  | 'ISSUE_CYCLE_CHANGED'
  | 'PRIORITY_CHANGED'
  | 'ASSIGNEE_CHANGED'
  | 'COMMENT_ADDED'
  | 'COLUMN_WIP_UPDATED'
  | 'CYCLE_CREATED'
  | 'CYCLE_UPDATED'
  | 'CYCLE_DELETED';

export type ActivityActionType = ActionType;

export type WebSocketEventType =
  | 'ISSUE_CREATED'
  | 'ISSUE_UPDATED'
  | 'ISSUE_MOVED'
  | 'ISSUE_ARCHIVED'
  | 'ISSUE_RESTORED'
  | 'ISSUE_DELETED'
  | 'COLUMN_UPDATED'
  | 'COLUMN_DELETED'
  | 'BOARD_REBALANCED'
  | 'COMMENT_ADDED'
  | 'COMMENT_CREATED'
  | 'COMMENT_UPDATED'
  | 'COMMENT_DELETED'
  | 'USER_PRESENCE';

// ==========================================
// 2. Core Domain Models (Mirroring DB Tables)
// ==========================================

export interface User {
  id: string; // UUID
  email: string;
  fullName: string;
  avatarUrl: string | null;
  roleTitle?: string;
  timezone?: string;
  hasPassword?: boolean;
  authProvider?: string;
  oauthId?: string | null;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
  full_name?: string;
  role_title?: string;
  has_password?: boolean;
  avatar_url?: string | null;
  auth_provider?: string;
  oauth_id?: string | null;
  created_at?: string;
  updated_at?: string;
}

export interface ProvidersResponse {
  google: boolean;
  github: boolean;
}

export interface RefreshToken {
  id: string; // UUID
  userId: string;
  familyId: string;
  tokenHash: string; // SHA-256
  expiresAt: string;
  revokedAt: string | null;
  createdAt: string;
}

export interface Workspace {
  id: string; // UUID
  name: string;
  slug: string;
  ownerId?: string;
  owner_id?: string;
  logoUrl?: string | null;
  logo_url?: string | null;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
}

export interface WorkspaceWithRole extends Workspace {
  role: WorkspaceRole;
}

export interface MemberDetail {
  id: string;
  user_id?: string;
  userId?: string;
  fullName: string;
  full_name?: string;
  email: string;
  avatarUrl?: string | null;
  avatar_url?: string | null;
  role: WorkspaceRole;
  joinedAt?: string;
  joined_at?: string;
}

export interface WorkspaceDetail extends Workspace {
  members: MemberDetail[];
}

export interface WorkspaceInvitation {
  id: string;
  workspace_id?: string;
  workspaceId?: string;
  workspace_name?: string;
  workspaceName?: string;
  workspace_slug?: string;
  workspaceSlug?: string;
  inviter_id?: string;
  inviterId?: string;
  inviter_name?: string;
  inviterName?: string;
  inviter_email?: string;
  inviterEmail?: string;
  inviter_avatar_url?: string | null;
  inviterAvatarUrl?: string | null;
  invitee_id?: string;
  inviteeId?: string;
  invitee_name?: string;
  inviteeName?: string;
  invitee_email?: string;
  inviteeEmail?: string;
  invitee_avatar_url?: string | null;
  inviteeAvatarUrl?: string | null;
  role: WorkspaceRole;
  status: InvitationStatus;
  created_at?: string;
  createdAt?: string;
  responded_at?: string | null;
  respondedAt?: string | null;
}

export interface NotificationsResponse {
  invitations: WorkspaceInvitation[];
}

export interface AcceptInvitationResult {
  workspace: WorkspaceWithRole;
  member: MemberDetail;
}

export interface UserSummary {
  id: string;
  fullName?: string;
  full_name?: string;
  email?: string;
  avatarUrl?: string | null;
  avatar_url?: string | null;
}

export interface LabelSummary {
  id: string;
  name: string;
  colorHex?: string;
  color_hex?: string;
}

export interface WorkspaceMember {
  workspaceId: string;
  userId: string;
  role: WorkspaceRole;
  joinedAt: string;
  user?: User; // hydrated in API responses
}

export interface Project {
  id: string; // UUID
  workspaceId?: string;
  workspace_id?: string;
  name: string;
  key: string; // e.g. "ENG"
  description: string | null;
  issueSeq?: number; // Atomic counter
  issue_seq?: number;
  accentColor?: string; // Hex color, e.g. "#4F46E5"
  accent_color?: string;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
}

export interface Column {
  id: string; // UUID
  workspaceId?: string;
  workspace_id?: string;
  projectId?: string;
  project_id?: string;
  name: string;
  category: ColumnCategory;
  position: number; // Fractional index float64
  wipLimit?: number; // 0 = unlimited
  wip_limit?: number;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
}

export interface Cycle {
  id: string; // UUID
  workspaceId?: string;
  workspace_id?: string;
  projectId?: string;
  project_id?: string;
  name: string;
  startDate?: string | null;
  start_date?: string | null;
  endDate?: string | null;
  end_date?: string | null;
  status: CycleStatus;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
}

export interface CycleStats {
  total_issues: number;
  totalIssues?: number;
  completed_issues: number;
  completedIssues?: number;
  started_issues: number;
  startedIssues?: number;
  unstarted_issues: number;
  unstartedIssues?: number;
  backlog_issues: number;
  backlogIssues?: number;
  canceled_issues: number;
  canceledIssues?: number;
  total_points: number;
  totalPoints?: number;
  completed_points: number;
  completedPoints?: number;
  completion_rate: number;
  completionRate?: number;
}

export interface CycleWithStats extends Cycle {
  stats: CycleStats;
}

export interface CycleDetailResponse {
  cycle: CycleWithStats;
  issues: IssueDetail[];
}

export interface CreateCycleRequest {
  name: string;
  start_date?: string | null;
  end_date?: string | null;
  status?: 'upcoming' | 'active';
}

export interface UpdateCycleRequest {
  name?: string;
  start_date?: string | null;
  end_date?: string | null;
  status?: CycleStatus;
}

export interface Label {
  id: string; // UUID
  workspaceId: string;
  name: string;
  colorHex?: string; // e.g. "#6B7280"
  color_hex?: string;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
}

export interface Issue {
  id: string; // UUID
  workspaceId?: string;
  workspace_id?: string;
  projectId?: string;
  project_id?: string;
  columnId: string;
  column_id?: string;
  cycleId?: string | null;
  cycle_id?: string | null;
  number: number; // e.g. 42 -> "ENG-42"
  key?: string;
  title: string;
  description: string | null;
  priority: Priority;
  assigneeId: string | null;
  assignee_id?: string | null;
  reporterId?: string;
  reporter_id?: string;
  position: number; // Fractional index float64
  version: number; // Optimistic Concurrency Control (OCC)
  dueDate?: string | null;
  due_date?: string | null;
  estimatePoints?: number | null;
  estimate_points?: number | null;
  archivedAt?: string | null;
  archived_at?: string | null;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
  // Hydrated relational fields for UI:
  labels?: LabelSummary[] | Label[];
  assignee?: UserSummary | User | null;
  reporter?: UserSummary | User;
  columnName?: string;
  column_name?: string;
  columnCategory?: string;
  column_category?: string;
}

export interface IssueDetail extends Issue {
  key: string;
}

export interface BoardResponse {
  project: Project;
  columns: Column[];
  issues: IssueDetail[];
  labels: Label[];
}

export interface ActivityLog {
  id: string; // UUID
  workspaceId?: string;
  workspace_id?: string;
  issueId?: string | null;
  issue_id?: string | null;
  entityType?: string;
  entity_type?: string;
  entityId?: string | null;
  entity_id?: string | null;
  actorId?: string | null;
  actor_id?: string | null;
  actionType?: ActionType | string;
  action_type?: ActionType | string;
  body?: string | null;
  metadata?: Record<string, unknown>;
  createdAt?: string;
  created_at?: string;
  actor?: UserSummary | User | null;
}

export interface Comment {
  id: string;
  workspaceId?: string;
  workspace_id?: string;
  issueId?: string;
  issue_id?: string;
  authorId?: string | null;
  author_id?: string | null;
  body: string;
  createdAt?: string;
  created_at?: string;
  updatedAt?: string;
  updated_at?: string;
  author?: UserSummary | null;
}

export interface IssueWithTimeline {
  issue: IssueDetail;
  comments?: Comment[];
  activity_logs: ActivityLog[];
  activityLogs?: ActivityLog[];
}

// ==========================================
// 3. Normalized Pinia Board Store Shape
// ==========================================

export interface BoardFilters {
  searchQuery: string;
  search?: string;
  assigneeId: string | null;
  priority: Priority | null;
  labelIds?: string[];
  cycleId: string | null;
}

export interface BoardState {
  columnsById: Record<string, Column>;
  columnOrder: string[]; // array of column IDs sorted by position
  issuesById: Record<string, Issue>;
  pendingMutations: Set<string>; // tracks client_mutation_id
  filters: BoardFilters;
  isLoading: boolean;
  activeConflict: OCCConflictError | null;
  currentTheme: ThemeMode;
}

// ==========================================
// 4. API Request & Response DTOs
// ==========================================

export interface StandardErrorEnvelope {
  error: {
    code: string;
    message: string;
    requestId?: string;
    request_id?: string;
    details: Record<string, unknown>;
  };
}

export interface OCCConflictError {
  code: 'VERSION_CONFLICT';
  message: string;
  requestId?: string;
  request_id?: string;
  details: {
    current_issue?: IssueDetail;
    serverIssue?: Issue;
    clientVersion?: number;
    serverVersion?: number;
  };
}

// Auth Requests
export interface RegisterRequest {
  email: string;
  password: string;
  fullName?: string;
  full_name?: string;
  rememberMe?: boolean;
  remember_me?: boolean;
}

export interface LoginRequest {
  email: string;
  password: string;
  rememberMe?: boolean;
  remember_me?: boolean;
}

export interface ForgotPasswordRequest {
  email: string;
}

export interface ResetPasswordRequest {
  token: string;
  newPassword?: string;
  new_password?: string;
}

export interface OAuthLoginRequest {
  provider: 'google' | 'github';
  code?: string;
  email?: string;
  fullName?: string;
  full_name?: string;
  avatarUrl?: string;
  avatar_url?: string;
}

export interface MessageResponse {
  message: string;
}

export interface AuthResponse {
  accessToken?: string;
  access_token?: string;
  user: User;
}

export interface AvatarResponse {
  avatarUrl?: string;
  avatar_url?: string;
  user?: User;
  message?: string;
}

// Workspace Requests
export interface CreateWorkspaceRequest {
  name: string;
  slug: string;
  logoUrl?: string;
}

export interface CreateProjectRequest {
  name: string;
  key: string;
  description?: string;
  accentColor?: string;
}

export interface UpdateColumnWipLimitRequest {
  wip_limit: number;
  client_mutation_id?: string;
}

// Issue Requests
export interface CreateIssueRequest {
  title: string;
  description?: string;
  columnId: string;
  cycleId?: string | null;
  priority?: Priority;
  assigneeId?: string | null;
  estimatePoints?: number | null;
  dueDate?: string | null;
  labelIds?: string[];
}

export interface UpdateIssueRequest {
  version: number; // Required for OCC check
  title?: string;
  description?: string | null;
  priority?: Priority;
  assignee_id?: string | null;
  cycle_id?: string | null;
  column_id?: string;
  estimate_points?: number | null;
  due_date?: string | null;
  label_ids?: string[];
  client_mutation_id?: string;
}

export interface CreateCommentRequest {
  body: string;
  client_mutation_id?: string;
}

export interface UpdateCommentRequest {
  body: string;
  client_mutation_id?: string;
}

export interface ColumnPosition {
  issue_id: string;
  issueId?: string;
  position: number;
  version: number;
}

export interface MoveIssueRequest {
  target_column_id: string;
  new_position: number; // Computed middle position: (prev + next) / 2.0
  version: number; // Required for OCC check
  client_mutation_id?: string; // UUID for suppressing local WS echo
}

export interface MoveIssueResponse {
  issue: IssueDetail;
  rebalanced: boolean;
  column_positions: ColumnPosition[];
  columnPositions?: ColumnPosition[];
}

// ==========================================
// 5. WebSocket Event Envelope & Specific Payloads
// ==========================================

export interface WebSocketEventEnvelope<E extends WebSocketEventType = WebSocketEventType, T = unknown> {
  event: E;
  workspace_id?: string;
  workspaceId?: string;
  project_id?: string;
  projectId?: string;
  actor_id?: string;
  actorId?: string;
  client_mutation_id?: string | null;
  clientMutationId?: string | null;
  timestamp: string; // ISO 8601
  data: T;
}

export interface IssueCreatedEventData {
  issue: IssueDetail;
}

export interface IssueUpdatedEventData {
  issue: IssueDetail;
  changed_fields?: string[];
  changedFields?: string[];
}

export interface IssueMovedEventData {
  issue?: IssueDetail;
  issue_id?: string;
  issueId?: string;
  column_id?: string;
  columnId?: string;
  position: number;
  version: number;
}

export interface IssueDeletedEventData {
  issue_id?: string;
  issueId?: string;
  column_id?: string;
  columnId?: string;
  key?: string;
}

export interface IssueArchivedEventData {
  issue_id?: string;
  issueId?: string;
  issue?: IssueDetail;
}

export interface IssueRestoredEventData {
  issue_id?: string;
  issueId?: string;
  issue?: IssueDetail;
}

export interface ArchiveIssueRequest {
  version: number;
  client_mutation_id?: string;
}

export interface RestoreIssueRequest {
  version: number;
  column_id?: string;
  client_mutation_id?: string;
}

export interface DeleteIssueResponse {
  message: string;
  issue_id: string;
}

export interface ColumnUpdatedEventData {
  column: Column;
}

export interface ColumnDeletedEventData {
  column_id?: string;
  columnId?: string;
}

export interface BoardRebalancedPosition {
  issue_id?: string;
  issueId?: string;
  position: number;
  version: number;
}

export interface BoardRebalancedEventData {
  column_id?: string;
  columnId?: string;
  positions: BoardRebalancedPosition[];
}

export interface CommentAddedEventData {
  log: ActivityLog;
}

export interface CommentCreatedEventData {
  issue_id?: string;
  issueId?: string;
  comment: Comment;
}

export interface CommentUpdatedEventData {
  issue_id?: string;
  issueId?: string;
  comment: Comment;
}

export interface CommentDeletedEventData {
  issue_id?: string;
  issueId?: string;
  comment_id?: string;
  commentId?: string;
}

export interface UserPresenceEventData {
  userId: string;
  status: 'online' | 'offline';
  activeIssueId?: string | null;
}

// Strictly Typed Discriminated Union for all WebSocket Events
export type WebSocketEvent =
  | WebSocketEventEnvelope<'ISSUE_CREATED', IssueCreatedEventData>
  | WebSocketEventEnvelope<'ISSUE_UPDATED', IssueUpdatedEventData>
  | WebSocketEventEnvelope<'ISSUE_MOVED', IssueMovedEventData>
  | WebSocketEventEnvelope<'ISSUE_ARCHIVED', IssueArchivedEventData>
  | WebSocketEventEnvelope<'ISSUE_RESTORED', IssueRestoredEventData>
  | WebSocketEventEnvelope<'ISSUE_DELETED', IssueDeletedEventData>
  | WebSocketEventEnvelope<'COLUMN_UPDATED', ColumnUpdatedEventData>
  | WebSocketEventEnvelope<'COLUMN_DELETED', ColumnDeletedEventData>
  | WebSocketEventEnvelope<'BOARD_REBALANCED', BoardRebalancedEventData>
  | WebSocketEventEnvelope<'COMMENT_ADDED', CommentAddedEventData>
  | WebSocketEventEnvelope<'COMMENT_CREATED', CommentCreatedEventData>
  | WebSocketEventEnvelope<'COMMENT_UPDATED', CommentUpdatedEventData>
  | WebSocketEventEnvelope<'COMMENT_DELETED', CommentDeletedEventData>
  | WebSocketEventEnvelope<'USER_PRESENCE', UserPresenceEventData>;

// ==========================================
// 6. Telemetry, Audit Log, and User Profile Types
// ==========================================

export interface WorkspaceActivityQuery {
  limit?: number;
  offset?: number;
  actor_id?: string;
  entity_type?: string;
  action_type?: string;
  q?: string;
}

export interface WorkspaceActivityResponse {
  items: ActivityLog[];
  total: number;
  limit: number;
  offset: number;
  has_more: boolean;
  hasMore?: boolean;
}

export interface CategoryMetric {
  category: ColumnCategory | string;
  count: number;
  points: number;
}

export interface PriorityMetric {
  priority: Priority | string;
  count: number;
}

export interface ColumnWipMetric {
  column_id: string;
  columnId?: string;
  name: string;
  category: ColumnCategory | string;
  issue_count: number;
  issueCount?: number;
  wip_limit: number;
  wipLimit?: number;
  utilization_pct: number;
  utilizationPct?: number;
}

export interface ProjectTelemetryResponse {
  project: Project;
  total_issues: number;
  totalIssues?: number;
  total_points: number;
  totalPoints?: number;
  by_category: CategoryMetric[];
  byCategory?: CategoryMetric[];
  by_priority: PriorityMetric[];
  byPriority?: PriorityMetric[];
  wip_utilization: ColumnWipMetric[];
  wipUtilization?: ColumnWipMetric[];
  recent_cycles: CycleWithStats[];
  recentCycles?: CycleWithStats[];
}

export interface TelemetryMetricSnapshot {
  timestamp: string;
  activeWebSocketConnections: number;
  wsLatencyP50Ms: number;
  wsLatencyP95Ms: number;
  wsLatencyP99Ms: number;
  redisPubSubMsgPerSec: number;
  postgresQueryP95Ms: number;
  activeDbConnections: number;
  occConflictRatePercent: number;
  occTotalConflicts: number;
  minPositionGap: number;
}

export interface LiveTelemetryEvent {
  id: string;
  timestamp: string;
  eventType: string;
  workspaceSlug: string;
  projectKey: string;
  actorEmail: string;
  clientMutationId: string | null;
  version: number | null;
  latencyMs: number;
  status: 'OK' | 'CONFLICT' | 'ERROR';
}

export interface SessionInfo {
  id: string; // UUID of refresh_token
  familyId: string; // UUID
  tokenHashPreview: string; // first 16 chars of SHA-256
  device: string;
  browser: string;
  os: string;
  ipAddress: string;
  region: string;
  createdAt: string;
  expiresAt: string;
  revokedAt: string | null;
  isCurrent: boolean;
}

export interface SessionSummary {
  id: string;
  family_id?: string;
  familyId?: string;
  user_agent?: string;
  userAgent?: string;
  ip_address?: string;
  ipAddress?: string;
  created_at?: string;
  createdAt?: string;
  expires_at?: string;
  expiresAt?: string;
  is_current?: boolean;
  isCurrent?: boolean;
}

export interface UpdateProfileRequest {
  full_name?: string;
  role_title?: string;
  timezone?: string;
}

export interface ChangePasswordRequest {
  current_password?: string;
  new_password: string;
}

export interface DeleteAccountRequest {
  password?: string;
  confirmation: string;
}

export interface UpdateWorkspaceRequest {
  name?: string;
  logo_url?: string | null;
  clear_logo?: boolean;
}

export interface UpdateProjectRequest {
  name?: string;
  description?: string | null;
}

export interface CreateColumnRequest {
  name: string;
  category: ColumnCategory;
  position?: number;
  wip_limit?: number;
  client_mutation_id?: string;
}

export interface UpdateColumnRequest {
  name?: string;
  category?: ColumnCategory;
  position?: number;
  wip_limit?: number;
  client_mutation_id?: string;
}

export interface UserProfileUpdate {
  fullName?: string;
  email?: string;
  avatarUrl?: string | null;
  designation?: string;
  department?: string;
  timezone?: string;
  locale?: string;
  bio?: string;
}

export interface UserPreferences {
  themeMode: ThemeMode;
  accentColor?: string; // e.g. '#001F47'
  preferredWorkspaceId?: string;
  notificationEmail: boolean;
  keyboardShortcutsEnabled: boolean;
}

export type ContactReason =
  | 'bug_report'
  | 'account_issue'
  | 'feature_request'
  | 'security_abuse'
  | 'general';

export interface ContactSubmitRequest {
  reason: ContactReason;
  name: string;
  email: string;
  subject: string;
  message: string;
  page_url?: string;
  workspace_slug?: string;
  website?: string;
}

export interface PasswordResetToken {
  id: string; // UUID
  userId: string; // UUID
  tokenHash: string; // SHA-256
  expiresAt: string; // ISO 8601
  usedAt: string | null; // ISO 8601
  createdAt: string; // ISO 8601
}

export interface DeveloperPreferences {
  gitBranchFormat: string; // e.g. "sc/{key}-{slug}"
  gitCommitAttribution: boolean;
  boardCardDensity: 'comfortable' | 'compact' | 'detailed';
  occConflictPolicy: 'prompt_diff' | 'auto_reload' | 'server_wins';
  soundEffectsEnabled: boolean;
}

