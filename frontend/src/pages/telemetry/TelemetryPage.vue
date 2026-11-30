<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useQuery } from '@tanstack/vue-query';
import { useWorkspaceStore } from '@/stores/workspaceStore';
import { getProjectTelemetry, getWorkspaceActivity } from '@/api/telemetry';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { ActivityLog, MemberDetail } from '@/types/schema';
import {
  Activity,
  BarChart3,
  CheckCircle2,
  Layers,
  Search,
  ChevronLeft,
  ChevronRight,
  RefreshCw,
} from 'lucide-vue-next';

const route = useRoute();
const workspaceStore = useWorkspaceStore();

const selectedProjectId = ref<string>('');
const filterQuery = ref('');
const filterEntityType = ref('');
const filterActionType = ref('');
const filterActorId = ref('');
const offset = ref(0);
const limit = 25;

const activeSlug = computed(() => {
  const paramSlug = route.params.slug;
  const resolved = Array.isArray(paramSlug) ? paramSlug[0] : paramSlug;
  return resolved || workspaceStore.activeSlug;
});

watch(
  activeSlug,
  async (slug) => {
    if (!slug) return;
    if (slug !== workspaceStore.activeSlug) {
      workspaceStore.switchWorkspaceBySlug(slug);
    }
    if (workspaceStore.projects.length === 0) {
      try {
        await workspaceStore.fetchProjects(slug);
      } catch {
        // Non-fatal
      }
    }
    if (workspaceStore.members.length === 0) {
      try {
        await workspaceStore.fetchWorkspaceDetails(slug);
      } catch {
        // Non-fatal
      }
    }
  },
  { immediate: true }
);

watch(
  () => [workspaceStore.currentProject?.id, workspaceStore.projects] as const,
  ([currentId, projects]) => {
    if (currentId && (!selectedProjectId.value || !projects.some((p) => p.id === selectedProjectId.value))) {
      selectedProjectId.value = currentId;
    } else if (!selectedProjectId.value && projects.length > 0) {
      selectedProjectId.value = projects[0].id;
    }
  },
  { immediate: true }
);

watch([filterQuery, filterEntityType, filterActionType, filterActorId], () => {
  offset.value = 0;
});

const {
  data: telemetryData,
  isLoading: isTelemetryLoading,
  refetch: refetchTelemetry,
} = useQuery({
  queryKey: computed(() => ['telemetry', activeSlug.value, selectedProjectId.value]),
  queryFn: () => getProjectTelemetry(activeSlug.value, selectedProjectId.value),
  enabled: computed(() => !!activeSlug.value && !!selectedProjectId.value),
});

const {
  data: activityData,
  isLoading: isActivityLoading,
  refetch: refetchActivity,
} = useQuery({
  queryKey: computed(() => [
    'activity',
    activeSlug.value,
    offset.value,
    filterQuery.value,
    filterEntityType.value,
    filterActionType.value,
    filterActorId.value,
  ]),
  queryFn: () =>
    getWorkspaceActivity(activeSlug.value, {
      limit,
      offset: offset.value,
      q: filterQuery.value || undefined,
      entity_type: filterEntityType.value || undefined,
      action_type: filterActionType.value || undefined,
      actor_id: filterActorId.value || undefined,
    }),
  enabled: computed(() => !!activeSlug.value),
});

const totalIssues = computed(() => telemetryData.value?.total_issues ?? telemetryData.value?.totalIssues ?? 0);
const totalPoints = computed(() => telemetryData.value?.total_points ?? telemetryData.value?.totalPoints ?? 0);
const byCategory = computed(() => telemetryData.value?.by_category ?? telemetryData.value?.byCategory ?? []);
const byPriority = computed(() => telemetryData.value?.by_priority ?? telemetryData.value?.byPriority ?? []);
const wipUtilization = computed(() => telemetryData.value?.wip_utilization ?? telemetryData.value?.wipUtilization ?? []);
const recentCycles = computed(() => telemetryData.value?.recent_cycles ?? telemetryData.value?.recentCycles ?? []);

const completedCount = computed(() => {
  const cat = byCategory.value.find((c) => c.category === 'completed');
  return cat?.count ?? 0;
});

const overallCompletionPct = computed(() => {
  if (totalIssues.value === 0) return 0;
  return Math.round((completedCount.value / totalIssues.value) * 100);
});

const activeCycle = computed(() => recentCycles.value.find((c) => c.status === 'active') || recentCycles.value[0] || null);

const activityItems = computed<ActivityLog[]>(() => activityData.value?.items || []);
const activityTotal = computed(() => activityData.value?.total ?? 0);
const hasMoreActivity = computed(() => activityData.value?.has_more ?? activityData.value?.hasMore ?? false);

function categoryColor(cat: string): string {
  switch (cat) {
    case 'completed':
      return 'bg-emerald-400';
    case 'started':
      return 'bg-primary';
    case 'unstarted':
      return 'bg-secondary';
    case 'canceled':
      return 'bg-error';
    default:
      return 'bg-outline';
  }
}

function priorityColor(prio: string): string {
  switch (prio) {
    case 'urgent':
      return 'bg-error';
    case 'high':
      return 'bg-amber-400';
    case 'medium':
      return 'bg-primary';
    case 'low':
      return 'bg-secondary';
    default:
      return 'bg-outline';
  }
}

function getMemberId(m: MemberDetail): string {
  return m.user_id || m.userId || m.id;
}

function formatLogTime(ts?: string): string {
  if (!ts) return '—';
  try {
    return new Date(ts).toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  } catch {
    return ts;
  }
}

function handleRefreshAll(): void {
  void refetchTelemetry();
  void refetchActivity();
}
</script>

<template>
  <AppLayout>
    <div class="flex flex-col w-full pb-16 gap-6">
      <!-- Header -->
      <div class="py-4 border-b border-outline-variant/10 flex flex-wrap items-center justify-between gap-4">
        <div>
          <div class="flex items-center gap-2 text-xs text-on-surface-variant font-mono mb-1">
            <span>{{ workspaceStore.activeWorkspaceName }}</span>
            <span>/</span>
            <span>Telemetry</span>
          </div>
          <h1 class="text-xl font-bold text-on-surface flex items-center gap-2">
            <Activity class="w-5 h-5 text-primary shrink-0" />
            <span>Project Analytics & Workspace Audit Log</span>
          </h1>
        </div>

        <div class="flex items-center gap-2.5">
          <select
            v-if="workspaceStore.projects.length > 0"
            v-model="selectedProjectId"
            aria-label="Select project for telemetry"
            class="bg-surface-container text-xs text-on-surface px-3 py-1.5 rounded-lg border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary"
          >
            <option v-for="proj in workspaceStore.projects" :key="proj.id" :value="proj.id">
              {{ proj.key }} — {{ proj.name }}
            </option>
          </select>

          <button
            type="button"
            @click="handleRefreshAll"
            class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-xs font-medium text-on-surface transition-colors cursor-pointer"
          >
            <RefreshCw class="w-3.5 h-3.5 shrink-0" />
            <span>Refresh</span>
          </button>
        </div>
      </div>

      <!-- KPI Summary Cards -->
      <div class="relative grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <LoadingSpinner v-if="isTelemetryLoading && !telemetryData" overlay label="Aggregating telemetry..." />

        <div class="p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/20 flex flex-col gap-1 shadow-sm">
          <span class="text-[11px] font-mono text-outline uppercase tracking-wider">Total Issues</span>
          <span class="text-2xl font-bold font-mono text-on-surface">{{ totalIssues }}</span>
          <span class="text-[11px] text-on-surface-variant font-mono">{{ completedCount }} completed</span>
        </div>

        <div class="p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/20 flex flex-col gap-1 shadow-sm">
          <span class="text-[11px] font-mono text-outline uppercase tracking-wider">Total Story Points</span>
          <span class="text-2xl font-bold font-mono text-primary">{{ totalPoints }} pts</span>
          <span class="text-[11px] text-outline font-mono">Across all columns</span>
        </div>

        <div class="p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/20 flex flex-col gap-1 shadow-sm">
          <span class="text-[11px] font-mono text-outline uppercase tracking-wider">Completion Rate</span>
          <span class="text-2xl font-bold font-mono text-emerald-400">{{ overallCompletionPct }}%</span>
          <div class="w-full h-1.5 bg-surface-container-high rounded-full overflow-hidden mt-1">
            <div class="h-full bg-emerald-400 rounded-full transition-all" :style="{ width: `${overallCompletionPct}%` }"></div>
          </div>
        </div>

        <div class="p-4 rounded-xl bg-surface-container-lowest border border-outline-variant/20 flex flex-col gap-1 shadow-sm">
          <span class="text-[11px] font-mono text-outline uppercase tracking-wider">Latest Sprint</span>
          <span class="text-base font-bold text-on-surface truncate">
            {{ activeCycle ? activeCycle.name : 'No Cycles' }}
          </span>
          <span class="text-[11px] text-outline font-mono capitalize">
            {{ activeCycle ? `${activeCycle.status} · ${activeCycle.stats.completion_rate}% done` : 'Create a cycle to track velocity' }}
          </span>
        </div>
      </div>

      <!-- Charts Grid: Category & Priority Breakdown + WIP Utilization -->
      <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <!-- Category Breakdown -->
        <div class="p-5 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold text-on-surface flex items-center gap-2">
              <BarChart3 class="w-4 h-4 text-primary shrink-0" />
              <span>Issues by Category</span>
            </h3>
            <span class="text-[11px] font-mono text-outline">{{ totalIssues }} total</span>
          </div>

          <div v-if="byCategory.length === 0" class="py-6 text-center text-xs text-outline">
            No category data yet.
          </div>

          <div v-else class="flex flex-col gap-3">
            <div v-for="cat in byCategory" :key="cat.category" class="flex flex-col gap-1 text-xs">
              <div class="flex items-center justify-between font-mono">
                <span class="capitalize text-on-surface">{{ cat.category }}</span>
                <span class="text-outline">{{ cat.count }} ({{ cat.points }} pts)</span>
              </div>
              <div class="w-full h-2 rounded-full bg-surface-container-high overflow-hidden">
                <div
                  :class="categoryColor(cat.category)"
                  class="h-full rounded-full transition-all duration-300"
                  :style="{ width: `${totalIssues > 0 ? Math.round((cat.count / totalIssues) * 100) : 0}%` }"
                ></div>
              </div>
            </div>
          </div>
        </div>

        <!-- Priority Distribution -->
        <div class="p-5 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold text-on-surface flex items-center gap-2">
              <Layers class="w-4 h-4 text-primary shrink-0" />
              <span>Priority Distribution</span>
            </h3>
          </div>

          <div v-if="byPriority.length === 0" class="py-6 text-center text-xs text-outline">
            No priority data yet.
          </div>

          <div v-else class="flex flex-col gap-3">
            <div v-for="pm in byPriority" :key="pm.priority" class="flex flex-col gap-1 text-xs">
              <div class="flex items-center justify-between font-mono">
                <span class="capitalize text-on-surface">{{ pm.priority }}</span>
                <span class="text-outline">{{ pm.count }}</span>
              </div>
              <div class="w-full h-2 rounded-full bg-surface-container-high overflow-hidden">
                <div
                  :class="priorityColor(pm.priority)"
                  class="h-full rounded-full transition-all duration-300"
                  :style="{ width: `${totalIssues > 0 ? Math.round((pm.count / totalIssues) * 100) : 0}%` }"
                ></div>
              </div>
            </div>
          </div>
        </div>

        <!-- Column WIP Utilization -->
        <div class="p-5 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-semibold text-on-surface flex items-center gap-2">
              <CheckCircle2 class="w-4 h-4 text-primary shrink-0" />
              <span>WIP Utilization</span>
            </h3>
          </div>

          <div v-if="wipUtilization.length === 0" class="py-6 text-center text-xs text-outline">
            No columns configured.
          </div>

          <div v-else class="flex flex-col gap-3">
            <div v-for="col in wipUtilization" :key="col.column_id" class="flex flex-col gap-1 text-xs">
              <div class="flex items-center justify-between font-mono">
                <span class="text-on-surface truncate">{{ col.name }}</span>
                <span class="text-outline shrink-0">
                  {{ col.issue_count }} {{ col.wip_limit > 0 ? `/ ${col.wip_limit} (${col.utilization_pct}%)` : '(no limit)' }}
                </span>
              </div>
              <div class="w-full h-2 rounded-full bg-surface-container-high overflow-hidden">
                <div
                  :class="col.wip_limit > 0 && col.utilization_pct >= 100 ? 'bg-error' : 'bg-primary'"
                  class="h-full rounded-full transition-all duration-300"
                  :style="{ width: `${col.wip_limit > 0 ? Math.min(100, col.utilization_pct) : 0}%` }"
                ></div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Recent Cycles Summary -->
      <div v-if="recentCycles.length > 0" class="rounded-2xl bg-surface-container-lowest border border-outline-variant/20 p-5 shadow-sm flex flex-col gap-3">
        <h3 class="text-sm font-semibold text-on-surface">Recent Sprint Cycles</h3>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div
            v-for="cyc in recentCycles"
            :key="cyc.id"
            class="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant/15 flex flex-col gap-2 text-xs"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold text-on-surface truncate">{{ cyc.name }}</span>
              <span class="px-2 py-0.5 rounded-full bg-surface-container text-[10px] font-mono uppercase text-outline">
                {{ cyc.status }}
              </span>
            </div>
            <div class="flex items-center justify-between font-mono text-[11px] text-outline">
              <span>{{ cyc.stats.completed_issues }}/{{ cyc.stats.total_issues }} issues</span>
              <span class="text-primary font-semibold">{{ cyc.stats.completion_rate }}%</span>
            </div>
            <div class="w-full h-1.5 rounded-full bg-surface-container-high overflow-hidden">
              <div class="h-full bg-primary rounded-full" :style="{ width: `${cyc.stats.completion_rate}%` }"></div>
            </div>
          </div>
        </div>
      </div>

      <!-- Workspace Audit Log Table -->
      <div class="rounded-2xl bg-surface-container-lowest border border-outline-variant/20 p-5 shadow-sm flex flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-sm font-semibold text-on-surface">Workspace Audit Log</h3>
            <p class="text-xs text-on-surface-variant mt-0.5">
              Immutable tenant-scoped event ledger ({{ activityTotal }} total events)
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2 text-xs">
            <div class="relative">
              <Search class="w-3.5 h-3.5 text-outline absolute left-2.5 top-2.5 pointer-events-none" />
              <input
                v-model="filterQuery"
                data-testid="audit-search-input"
                type="text"
                placeholder="Search logs..."
                class="pl-8 pr-3 py-1.5 rounded-lg bg-surface-container text-on-surface border border-outline-variant/20 focus:outline-none focus:ring-1 focus:ring-primary"
              />
            </div>

            <select
              v-model="filterEntityType"
              aria-label="Filter by entity type"
              class="px-2.5 py-1.5 rounded-lg bg-surface-container text-on-surface border border-outline-variant/20 focus:outline-none"
            >
              <option value="">All Entities</option>
              <option value="issue">Issue</option>
              <option value="cycle">Cycle</option>
              <option value="column">Column</option>
              <option value="project">Project</option>
              <option value="member">Member</option>
              <option value="workspace">Workspace</option>
            </select>

            <select
              v-model="filterActionType"
              aria-label="Filter by action type"
              class="px-2.5 py-1.5 rounded-lg bg-surface-container text-on-surface border border-outline-variant/20 focus:outline-none"
            >
              <option value="">All Actions</option>
              <option value="ISSUE_CREATED">ISSUE_CREATED</option>
              <option value="ISSUE_MOVED">ISSUE_MOVED</option>
              <option value="ISSUE_UPDATED">ISSUE_UPDATED</option>
              <option value="ISSUE_CYCLE_CHANGED">ISSUE_CYCLE_CHANGED</option>
              <option value="COMMENT_ADDED">COMMENT_ADDED</option>
              <option value="COLUMN_WIP_UPDATED">COLUMN_WIP_UPDATED</option>
              <option value="CYCLE_CREATED">CYCLE_CREATED</option>
              <option value="CYCLE_UPDATED">CYCLE_UPDATED</option>
              <option value="CYCLE_DELETED">CYCLE_DELETED</option>
              <option value="PROJECT_CREATED">PROJECT_CREATED</option>
              <option value="MEMBER_ADDED">MEMBER_ADDED</option>
            </select>

            <select
              v-model="filterActorId"
              aria-label="Filter by actor"
              class="px-2.5 py-1.5 rounded-lg bg-surface-container text-on-surface border border-outline-variant/20 focus:outline-none max-w-[150px]"
            >
              <option value="">All Actors</option>
              <option v-for="m in workspaceStore.members" :key="getMemberId(m)" :value="getMemberId(m)">
                {{ m.fullName || m.full_name || m.email }}
              </option>
            </select>
          </div>
        </div>

        <div class="relative overflow-x-auto">
          <LoadingSpinner v-if="isActivityLoading && activityItems.length === 0" size="md" label="Loading audit log..." />

          <table v-else data-testid="audit-log-table" class="w-full text-left text-xs">
            <thead>
              <tr class="border-b border-outline-variant/15 text-outline text-[11px] font-mono">
                <th class="py-2.5 px-3">Timestamp</th>
                <th class="py-2.5 px-3">Actor</th>
                <th class="py-2.5 px-3">Entity</th>
                <th class="py-2.5 px-3">Action</th>
                <th class="py-2.5 px-3">Details</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-outline-variant/10 text-on-surface">
              <tr v-for="log in activityItems" :key="log.id" class="hover:bg-surface-container-low transition-colors">
                <td class="py-2.5 px-3 font-mono text-outline whitespace-nowrap">
                  {{ formatLogTime(log.createdAt || log.created_at) }}
                </td>
                <td class="py-2.5 px-3 whitespace-nowrap">
                  {{ log.actor?.fullName || log.actor?.full_name || log.actor?.email || 'System' }}
                </td>
                <td class="py-2.5 px-3 font-mono uppercase text-[10px] text-outline whitespace-nowrap">
                  {{ log.entityType || log.entity_type || 'issue' }}
                </td>
                <td class="py-2.5 px-3 whitespace-nowrap">
                  <span class="px-2 py-0.5 rounded bg-primary-container/20 text-primary font-mono text-[10px] font-semibold">
                    {{ log.actionType || log.action_type }}
                  </span>
                </td>
                <td class="py-2.5 px-3 text-on-surface-variant max-w-md truncate">
                  {{ log.body || '—' }}
                </td>
              </tr>
              <tr v-if="activityItems.length === 0">
                <td colspan="5" class="py-8 text-center text-outline">
                  No audit log entries match your filters.
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Pagination Controls -->
        <div class="flex items-center justify-between pt-2 border-t border-outline-variant/10 text-xs font-mono text-outline">
          <span>
            Showing {{ activityTotal === 0 ? 0 : offset + 1 }}–{{ Math.min(offset + activityItems.length, activityTotal) }} of {{ activityTotal }}
          </span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              data-testid="audit-prev-btn"
              :disabled="offset === 0"
              @click="offset = Math.max(0, offset - limit)"
              class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container hover:bg-surface-container-high disabled:opacity-40 cursor-pointer"
            >
              <ChevronLeft class="w-3.5 h-3.5 shrink-0" />
              <span>Prev</span>
            </button>
            <button
              type="button"
              data-testid="audit-next-btn"
              :disabled="!hasMoreActivity"
              @click="offset = offset + limit"
              class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container hover:bg-surface-container-high disabled:opacity-40 cursor-pointer"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 shrink-0" />
            </button>
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
