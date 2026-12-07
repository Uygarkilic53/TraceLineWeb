<script setup lang="ts">
/**
 * Traceline SaaS Landing & Hook Page
 * Designed following Stitch UI system with dark-mode aesthetic,
 * Lucide icon integration, interactive live Kanban preview, and clear developer value propositions.
 */

import { ref, computed, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useAuthStore } from '@/stores/authStore';
import { useBoardStore } from '@/stores/boardStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { useContactWidgetStore } from '@/stores/contactWidgetStore';
import { TERMS_OF_SERVICE, PRIVACY_POLICY, type LegalDocument } from '@/terms/legalContent';
import TracelineIcon from '@/components/TracelineIcon.vue';
import LegalDocumentModal from '@/components/LegalDocumentModal.vue';
import {
  Zap,
  Terminal,
  RotateCw,
  ShieldCheck,
  Layers,
  ArrowRight,
  CheckCircle2,
  Kanban,
  Check,
  CircleDot,
  Plus,
  Menu,
  X,
  Sun,
  Moon,
} from 'lucide-vue-next';

const router = useRouter();
const authStore = useAuthStore();
const boardStore = useBoardStore();
const cookieConsentStore = useCookieConsentStore();
const contactWidgetStore = useContactWidgetStore();
const activeLegalDoc = ref<LegalDocument | null>(null);

const isSignedIn = computed(() => authStore.isAuthenticated && authStore.isSessionVerified);

watch(
  isSignedIn,
  (signedIn) => {
    if (signedIn) {
      router.replace('/board');
    }
  },
  { immediate: true }
);

const isMobileMenuOpen = ref(false);

// Demo Kanban Interactive State
const selectedFilter = ref<'all' | 'urgent' | 'high'>('all');
const activeCardId = ref<string>('TL-104');
const lastActionMessage = ref<string>('Click any card to inspect or move its column in real time');

interface DemoIssue {
  id: string;
  title: string;
  column: 'backlog' | 'in_progress' | 'in_review' | 'done';
  priority: 'urgent' | 'high' | 'normal';
  cycle: string;
  assignee: string;
}

const demoIssues = ref<DemoIssue[]>([
  {
    id: 'TL-101',
    title: 'Multi-tenant workspace isolation & tenant switcher',
    column: 'done',
    priority: 'high',
    cycle: 'Cycle 14',
    assignee: 'AK',
  },
  {
    id: 'TL-104',
    title: 'Real-time WebSocket board synchronization engine',
    column: 'in_progress',
    priority: 'urgent',
    cycle: 'Cycle 14',
    assignee: 'SL',
  },
  {
    id: 'TL-107',
    title: 'Command palette (⌘K) quick issue triage & filters',
    column: 'in_progress',
    priority: 'high',
    cycle: 'Cycle 14',
    assignee: 'TL',
  },
  {
    id: 'TL-112',
    title: 'Automated session security & access protection',
    column: 'in_review',
    priority: 'high',
    cycle: 'Cycle 14',
    assignee: 'MR',
  },
  {
    id: 'TL-118',
    title: 'Automated sprint cycle rollover & burnup analytics',
    column: 'backlog',
    priority: 'normal',
    cycle: 'Cycle 15',
    assignee: 'JD',
  },
  {
    id: 'TL-122',
    title: 'Optimistic UI card drag-and-drop state updates',
    column: 'backlog',
    priority: 'high',
    cycle: 'Cycle 15',
    assignee: 'EW',
  },
]);

const activeIssue = computed(() => {
  return demoIssues.value.find((i) => i.id === activeCardId.value) || demoIssues.value[0];
});

function getFilteredIssues(column: 'backlog' | 'in_progress' | 'in_review' | 'done') {
  return demoIssues.value.filter((issue) => {
    if (issue.column !== column) return false;
    if (selectedFilter.value === 'urgent') return issue.priority === 'urgent';
    if (selectedFilter.value === 'high') return issue.priority === 'high' || issue.priority === 'urgent';
    return true;
  });
}

function selectCard(cardId: string): void {
  activeCardId.value = cardId;
  const issue = demoIssues.value.find((i) => i.id === cardId);
  if (issue) {
    lastActionMessage.value = `Selected ${issue.id} · Status: ${formatColumnName(issue.column)}`;
  }
}

function moveActiveIssue(newColumn: 'backlog' | 'in_progress' | 'in_review' | 'done'): void {
  const issue = demoIssues.value.find((i) => i.id === activeCardId.value);
  if (issue && issue.column !== newColumn) {
    const prev = formatColumnName(issue.column);
    issue.column = newColumn;
    lastActionMessage.value = `Moved ${issue.id} from ${prev} to ${formatColumnName(newColumn)} (Synced)`;
  }
}

function addDemoCard(): void {
  const nextNum = demoIssues.value.length + 125;
  const newId = `TL-${nextNum}`;
  demoIssues.value.push({
    id: newId,
    title: 'New customer feature request triage',
    column: 'backlog',
    priority: 'normal',
    cycle: 'Cycle 15',
    assignee: 'YOU',
  });
  activeCardId.value = newId;
  lastActionMessage.value = `Created ${newId} in Backlog`;
}

function formatColumnName(col: 'backlog' | 'in_progress' | 'in_review' | 'done'): string {
  switch (col) {
    case 'backlog':
      return 'Backlog';
    case 'in_progress':
      return 'In Progress';
    case 'in_review':
      return 'In Review';
    case 'done':
      return 'Done';
  }
}

function scrollToDemo(): void {
  const el = document.getElementById('interactive-demo');
  if (el) {
    el.scrollIntoView({ behavior: 'smooth' });
  }
}

function navigateToRegister(): void {
  router.push('/auth?mode=register');
}

function navigateToLogin(): void {
  router.push('/auth?mode=login');
}
</script>

<template>
  <div v-if="!isSignedIn" class="min-h-screen bg-surface font-body text-on-surface antialiased selection:bg-primary/20 selection:text-primary">
    <!-- 1. Topbar Navigation -->
    <header class="sticky top-0 z-50 w-full backdrop-blur-xl bg-surface/85 border-b border-outline-variant/15 transition-all">
      <div class="max-w-7xl mx-auto px-6 h-16 flex items-center justify-between">
        <!-- Brand Logo -->
        <div class="flex items-center gap-3 cursor-pointer" @click="router.push('/')">
          <TracelineIcon :size="30" :badge="true" />
          <span class="text-base font-bold tracking-tight text-on-surface">Traceline</span>
        </div>

        <!-- Desktop Navigation Links -->
        <nav class="hidden md:flex items-center gap-8 text-xs font-medium text-on-surface-variant">
          <a href="#features" class="hover:text-on-surface transition-colors">Features</a>
          <a href="#interactive-demo" class="hover:text-on-surface transition-colors">Interactive Demo</a>
          <a href="#comparison" class="hover:text-on-surface transition-colors">Why Traceline</a>
          <a href="#security" class="hover:text-on-surface transition-colors">Security</a>
        </nav>

        <!-- Right Action Navlinks -->
        <div class="hidden sm:flex items-center gap-3">
          <button
            type="button"
            data-testid="landing-theme-toggle"
            @click="boardStore.toggleTheme()"
            :title="boardStore.currentTheme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'"
            :aria-label="boardStore.currentTheme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'"
            class="p-2 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-all cursor-pointer"
          >
            <Sun v-if="boardStore.currentTheme === 'dark'" class="w-4 h-4 shrink-0" />
            <Moon v-else class="w-4 h-4 shrink-0" />
          </button>
          <button
            @click="navigateToLogin"
            class="px-3.5 py-1.5 rounded-lg text-xs font-medium text-on-surface-variant hover:text-on-surface hover:bg-surface-container transition-all cursor-pointer"
          >
            Sign In
          </button>
          <button
            @click="navigateToRegister"
            class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-[#001F47] hover:bg-[#002D62] text-white border border-[#003366]/60 text-xs font-semibold shadow-sm hover:ring-2 hover:ring-[#001F47]/40 transition-all cursor-pointer"
          >
            <span>Register</span>
            <ArrowRight class="w-3.5 h-3.5" />
          </button>
        </div>

        <!-- Mobile Menu Toggle Button -->
        <button
          @click="isMobileMenuOpen = !isMobileMenuOpen"
          class="md:hidden p-2 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container"
          aria-label="Toggle menu"
        >
          <Menu v-if="!isMobileMenuOpen" class="w-5 h-5" />
          <X v-else class="w-5 h-5" />
        </button>
      </div>

      <!-- Mobile Dropdown Nav -->
      <div
        v-if="isMobileMenuOpen"
        class="md:hidden border-b border-outline-variant/15 bg-surface-container-low px-6 py-4 flex flex-col gap-3 text-xs"
      >
        <a href="#features" @click="isMobileMenuOpen = false" class="py-1 text-on-surface-variant hover:text-on-surface">Features</a>
        <a href="#interactive-demo" @click="isMobileMenuOpen = false" class="py-1 text-on-surface-variant hover:text-on-surface">Interactive Demo</a>
        <a href="#comparison" @click="isMobileMenuOpen = false" class="py-1 text-on-surface-variant hover:text-on-surface">Why Traceline</a>
        <a href="#security" @click="isMobileMenuOpen = false" class="py-1 text-on-surface-variant hover:text-on-surface">Security</a>
        <div class="pt-3 border-t border-outline-variant/10 flex flex-col gap-2">
          <button
            @click="navigateToLogin"
            class="w-full text-center py-2 rounded-lg bg-surface-container text-on-surface font-medium cursor-pointer"
          >
            Sign In
          </button>
          <button
            @click="navigateToRegister"
            class="w-full text-center py-2 rounded-lg bg-[#001F47] hover:bg-[#002D62] text-white border border-[#003366]/60 font-semibold cursor-pointer"
          >
            Sign Up
          </button>
        </div>
      </div>
    </header>

    <!-- 2. Hero Section (The Hook) -->
    <section class="relative pt-20 pb-16 overflow-hidden">
      <!-- Ambient Radial Backdrops -->
      <div class="absolute top-1/4 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[650px] h-[350px] bg-primary/10 rounded-full blur-[120px] pointer-events-none"></div>
      <div class="absolute top-1/3 left-1/3 -translate-x-1/2 -translate-y-1/2 w-[400px] h-[250px] bg-tertiary/5 rounded-full blur-[90px] pointer-events-none"></div>

      <div class="max-w-5xl mx-auto px-6 text-center relative z-10 flex flex-col items-center">
        <!-- Release Badge -->
        <div class="inline-flex items-center gap-2 px-3.5 py-1 rounded-full bg-surface-container-high/60 border border-outline-variant/20 text-xs font-medium text-on-surface-variant mb-6 shadow-sm">
          <span class="w-2 h-2 rounded-full bg-emerald-400 animate-pulse"></span>
          <span>Next-Gen Issue Tracking</span>
          <span class="text-outline">·</span>
          <span class="text-primary font-semibold">Zero-Lag Experience</span>
        </div>

        <!-- Hook Headline -->
        <h1 class="text-4xl sm:text-5xl lg:text-6xl font-extrabold tracking-tight text-on-surface leading-[1.12] max-w-4xl">
          Issue tracking at the
          <span class="bg-gradient-to-r from-[#001F47] via-blue-600 to-sky-400 dark:from-[#93C5FD] dark:via-[#60A5FA] dark:to-[#79A9E8] bg-clip-text text-transparent">
            speed of thought.
          </span>
        </h1>

        <!-- Subheadline -->
        <p class="mt-6 text-base sm:text-lg text-on-surface-variant max-w-2xl leading-relaxed">
          Built for high-velocity software teams to plan, sprint, and ship without friction. Say goodbye to bloated forms, sluggish page loads, and ticket chaos.
        </p>

        <!-- CTA Buttons -->
        <div class="mt-8 flex flex-wrap items-center justify-center gap-3.5">
          <button
            @click="navigateToRegister"
            class="flex items-center gap-2 px-6 py-3 rounded-xl bg-[#001F47] hover:bg-[#002D62] text-white border border-[#003366]/70 font-semibold text-sm shadow-lg shadow-[#001F47]/30 hover:shadow-[#001F47]/50 hover:-translate-y-0.5 transition-all cursor-pointer"
          >
            <span>Start for Free</span>
            <ArrowRight class="w-4 h-4" />
          </button>

          <button
            @click="scrollToDemo"
            class="flex items-center gap-2 px-5 py-3 rounded-xl bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-on-surface font-semibold text-sm transition-all cursor-pointer"
          >
            <Kanban class="w-4 h-4 text-primary" />
            <span>Try Interactive Demo</span>
          </button>
        </div>

        <!-- Quick Value Highlights -->
        <div class="mt-12 flex flex-wrap items-center justify-center gap-8 text-xs text-on-surface-variant">
          <div class="flex items-center gap-2">
            <CheckCircle2 class="w-4 h-4 text-emerald-400" />
            <span>Instant real-time board sync</span>
          </div>
          <div class="flex items-center gap-2">
            <CheckCircle2 class="w-4 h-4 text-emerald-400" />
            <span>Keyboard-first (⌘K Command Palette)</span>
          </div>
          <div class="flex items-center gap-2">
            <CheckCircle2 class="w-4 h-4 text-emerald-400" />
            <span>Multi-tenant workspace isolation</span>
          </div>
        </div>
      </div>
    </section>

    <!-- 3. Interactive Hero Product Demo (Live Board Showcase) -->
    <section id="interactive-demo" class="py-12 px-6 max-w-7xl mx-auto">
      <div class="rounded-3xl border border-outline-variant/25 bg-surface-container-lowest/80 shadow-2xl p-4 sm:p-6 backdrop-blur-sm">
        <!-- Interactive Showcase Header -->
        <div class="flex flex-wrap items-center justify-between gap-4 pb-5 border-b border-outline-variant/15">
          <div class="flex items-center gap-3">
            <div class="w-7 h-7 rounded-lg bg-primary-container flex items-center justify-center text-on-primary-container font-bold text-xs">
              TL
            </div>
            <div>
              <div class="flex items-center gap-2">
                <h3 class="text-sm font-semibold text-on-surface">Core Platform Sprint Board</h3>
                <span class="px-2 py-0.5 rounded text-[10px] font-mono bg-emerald-500/15 text-emerald-400 font-medium">
                  Live Preview
                </span>
              </div>
              <p class="text-[11px] text-on-surface-variant font-mono">Workspace: engineering-velocity</p>
            </div>
          </div>

          <!-- Interactive Filters & Action -->
          <div class="flex flex-wrap items-center gap-3">
            <div class="inline-flex rounded-lg bg-surface-container p-0.5 text-xs">
              <button
                @click="selectedFilter = 'all'"
                :class="selectedFilter === 'all' ? 'bg-surface-container-highest text-on-surface font-semibold shadow-xs' : 'text-on-surface-variant hover:text-on-surface'"
                class="px-2.5 py-1 rounded-md transition-colors cursor-pointer"
              >
                All ({{ demoIssues.length }})
              </button>
              <button
                @click="selectedFilter = 'urgent'"
                :class="selectedFilter === 'urgent' ? 'bg-surface-container-highest text-on-surface font-semibold shadow-xs' : 'text-on-surface-variant hover:text-on-surface'"
                class="px-2.5 py-1 rounded-md transition-colors cursor-pointer"
              >
                Urgent Only
              </button>
              <button
                @click="selectedFilter = 'high'"
                :class="selectedFilter === 'high' ? 'bg-surface-container-highest text-on-surface font-semibold shadow-xs' : 'text-on-surface-variant hover:text-on-surface'"
                class="px-2.5 py-1 rounded-md transition-colors cursor-pointer"
              >
                High & Urgent
              </button>
            </div>

            <button
              @click="addDemoCard"
              class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-primary/10 hover:bg-primary/20 text-primary text-xs font-semibold transition-colors cursor-pointer"
            >
              <Plus class="w-3.5 h-3.5" />
              <span>Add Card</span>
            </button>
          </div>
        </div>

        <!-- Interactive Board Columns -->
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4 mt-6">
          <!-- Column 1: Backlog -->
          <div class="rounded-2xl bg-surface-container-low/70 border border-outline-variant/15 p-3 flex flex-col gap-2.5 min-h-[300px]">
            <div class="flex items-center justify-between px-1">
              <div class="flex items-center gap-2 text-xs font-semibold text-on-surface">
                <span class="w-2 h-2 rounded-full bg-slate-400"></span>
                <span>Backlog</span>
              </div>
              <span class="text-[11px] text-outline font-mono">{{ getFilteredIssues('backlog').length }}</span>
            </div>

            <div
              v-for="card in getFilteredIssues('backlog')"
              :key="card.id"
              @click="selectCard(card.id)"
              :class="activeCardId === card.id ? 'ring-2 ring-primary/80 bg-surface-container' : 'bg-surface-container-lowest hover:bg-surface-container'"
              class="p-3 rounded-xl border border-outline-variant/20 transition-all cursor-pointer group shadow-xs"
            >
              <div class="flex items-center justify-between mb-1.5">
                <span class="text-[10px] font-mono font-medium text-primary">{{ card.id }}</span>
                <span class="text-[10px] font-mono text-outline">{{ card.cycle }}</span>
              </div>
              <p class="text-xs font-medium text-on-surface leading-snug group-hover:text-primary transition-colors">
                {{ card.title }}
              </p>
              <div class="flex items-center justify-between mt-3 pt-2 border-t border-outline-variant/10 text-[10px]">
                <span
                  :class="card.priority === 'urgent' ? 'text-red-400 font-bold' : card.priority === 'high' ? 'text-amber-400 font-medium' : 'text-outline'"
                  class="capitalize"
                >
                  {{ card.priority }}
                </span>
                <div class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[9px]">
                  {{ card.assignee }}
                </div>
              </div>
            </div>
          </div>

          <!-- Column 2: In Progress -->
          <div class="rounded-2xl bg-surface-container-low/70 border border-outline-variant/15 p-3 flex flex-col gap-2.5 min-h-[300px]">
            <div class="flex items-center justify-between px-1">
              <div class="flex items-center gap-2 text-xs font-semibold text-on-surface">
                <span class="w-2 h-2 rounded-full bg-amber-400 animate-pulse"></span>
                <span>In Progress</span>
              </div>
              <span class="text-[11px] text-outline font-mono">{{ getFilteredIssues('in_progress').length }}</span>
            </div>

            <div
              v-for="card in getFilteredIssues('in_progress')"
              :key="card.id"
              @click="selectCard(card.id)"
              :class="activeCardId === card.id ? 'ring-2 ring-primary/80 bg-surface-container' : 'bg-surface-container-lowest hover:bg-surface-container'"
              class="p-3 rounded-xl border border-outline-variant/20 transition-all cursor-pointer group shadow-xs"
            >
              <div class="flex items-center justify-between mb-1.5">
                <span class="text-[10px] font-mono font-medium text-primary">{{ card.id }}</span>
                <span class="text-[10px] font-mono text-outline">{{ card.cycle }}</span>
              </div>
              <p class="text-xs font-medium text-on-surface leading-snug group-hover:text-primary transition-colors">
                {{ card.title }}
              </p>
              <div class="flex items-center justify-between mt-3 pt-2 border-t border-outline-variant/10 text-[10px]">
                <span
                  :class="card.priority === 'urgent' ? 'text-red-400 font-bold' : card.priority === 'high' ? 'text-amber-400 font-medium' : 'text-outline'"
                  class="capitalize"
                >
                  {{ card.priority }}
                </span>
                <div class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[9px]">
                  {{ card.assignee }}
                </div>
              </div>
            </div>
          </div>

          <!-- Column 3: In Review -->
          <div class="rounded-2xl bg-surface-container-low/70 border border-outline-variant/15 p-3 flex flex-col gap-2.5 min-h-[300px]">
            <div class="flex items-center justify-between px-1">
              <div class="flex items-center gap-2 text-xs font-semibold text-on-surface">
                <span class="w-2 h-2 rounded-full bg-blue-400"></span>
                <span>In Review</span>
              </div>
              <span class="text-[11px] text-outline font-mono">{{ getFilteredIssues('in_review').length }}</span>
            </div>

            <div
              v-for="card in getFilteredIssues('in_review')"
              :key="card.id"
              @click="selectCard(card.id)"
              :class="activeCardId === card.id ? 'ring-2 ring-primary/80 bg-surface-container' : 'bg-surface-container-lowest hover:bg-surface-container'"
              class="p-3 rounded-xl border border-outline-variant/20 transition-all cursor-pointer group shadow-xs"
            >
              <div class="flex items-center justify-between mb-1.5">
                <span class="text-[10px] font-mono font-medium text-primary">{{ card.id }}</span>
                <span class="text-[10px] font-mono text-outline">{{ card.cycle }}</span>
              </div>
              <p class="text-xs font-medium text-on-surface leading-snug group-hover:text-primary transition-colors">
                {{ card.title }}
              </p>
              <div class="flex items-center justify-between mt-3 pt-2 border-t border-outline-variant/10 text-[10px]">
                <span
                  :class="card.priority === 'urgent' ? 'text-red-400 font-bold' : card.priority === 'high' ? 'text-amber-400 font-medium' : 'text-outline'"
                  class="capitalize"
                >
                  {{ card.priority }}
                </span>
                <div class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[9px]">
                  {{ card.assignee }}
                </div>
              </div>
            </div>
          </div>

          <!-- Column 4: Done -->
          <div class="rounded-2xl bg-surface-container-low/70 border border-outline-variant/15 p-3 flex flex-col gap-2.5 min-h-[300px]">
            <div class="flex items-center justify-between px-1">
              <div class="flex items-center gap-2 text-xs font-semibold text-on-surface">
                <span class="w-2 h-2 rounded-full bg-emerald-400"></span>
                <span>Done</span>
              </div>
              <span class="text-[11px] text-outline font-mono">{{ getFilteredIssues('done').length }}</span>
            </div>

            <div
              v-for="card in getFilteredIssues('done')"
              :key="card.id"
              @click="selectCard(card.id)"
              :class="activeCardId === card.id ? 'ring-2 ring-primary/80 bg-surface-container' : 'bg-surface-container-lowest hover:bg-surface-container'"
              class="p-3 rounded-xl border border-outline-variant/20 transition-all cursor-pointer group shadow-xs opacity-90"
            >
              <div class="flex items-center justify-between mb-1.5">
                <span class="text-[10px] font-mono font-medium text-primary">{{ card.id }}</span>
                <span class="text-[10px] font-mono text-outline">{{ card.cycle }}</span>
              </div>
              <p class="text-xs font-medium text-on-surface leading-snug line-through text-outline">
                {{ card.title }}
              </p>
              <div class="flex items-center justify-between mt-3 pt-2 border-t border-outline-variant/10 text-[10px]">
                <span class="text-emerald-400 font-medium">Shipped</span>
                <div class="w-5 h-5 rounded-full bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-[9px]">
                  {{ card.assignee }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Interactive Mover & Live Status Bar -->
        <div class="mt-6 p-4 rounded-2xl bg-surface-container-low border border-outline-variant/20 flex flex-wrap items-center justify-between gap-4">
          <div class="flex items-center gap-3">
            <div class="w-2.5 h-2.5 rounded-full bg-emerald-400 animate-pulse shrink-0"></div>
            <div>
              <p class="text-xs font-semibold text-on-surface flex items-center gap-2">
                <span>Active Card:</span>
                <span class="text-primary font-mono">{{ activeIssue?.id }}</span>
                <span class="text-outline">·</span>
                <span class="truncate max-w-[280px] sm:max-w-md text-on-surface-variant font-normal">{{ activeIssue?.title }}</span>
              </p>
              <p class="text-[11px] text-outline mt-0.5">{{ lastActionMessage }}</p>
            </div>
          </div>

          <!-- Fast Column Move Buttons -->
          <div class="flex items-center gap-1.5">
            <span class="text-[11px] text-on-surface-variant mr-1 hidden sm:inline">Move to:</span>
            <button
              @click="moveActiveIssue('backlog')"
              :class="activeIssue?.column === 'backlog' ? 'bg-[#001F47] text-white font-semibold shadow-xs' : 'bg-surface-container text-on-surface-variant hover:text-on-surface'"
              class="px-2.5 py-1 rounded-lg text-xs transition-colors cursor-pointer"
            >
              Backlog
            </button>
            <button
              @click="moveActiveIssue('in_progress')"
              :class="activeIssue?.column === 'in_progress' ? 'bg-[#001F47] text-white font-semibold shadow-xs' : 'bg-surface-container text-on-surface-variant hover:text-on-surface'"
              class="px-2.5 py-1 rounded-lg text-xs transition-colors cursor-pointer"
            >
              In Progress
            </button>
            <button
              @click="moveActiveIssue('in_review')"
              :class="activeIssue?.column === 'in_review' ? 'bg-[#001F47] text-white font-semibold shadow-xs' : 'bg-surface-container text-on-surface-variant hover:text-on-surface'"
              class="px-2.5 py-1 rounded-lg text-xs transition-colors cursor-pointer"
            >
              In Review
            </button>
            <button
              @click="moveActiveIssue('done')"
              :class="activeIssue?.column === 'done' ? 'bg-[#001F47] text-white font-semibold shadow-xs' : 'bg-surface-container text-on-surface-variant hover:text-on-surface'"
              class="px-2.5 py-1 rounded-lg text-xs transition-colors cursor-pointer"
            >
              Done
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 4. Value Proposition: Why Teams Switch to Traceline -->
    <section id="features" class="py-20 max-w-7xl mx-auto px-6">
      <div class="text-center max-w-3xl mx-auto mb-16">
        <h2 class="text-xs uppercase font-mono tracking-wider text-primary font-bold">Why Traceline</h2>
        <p class="mt-2 text-3xl sm:text-4xl font-extrabold text-on-surface tracking-tight">
          Everything your team needs to move faster.
        </p>
        <p class="mt-3 text-sm sm:text-base text-on-surface-variant">
          We stripped out the bloated menus, complex custom fields, and endless loading spinners so your engineers can focus on shipping.
        </p>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
        <!-- Feature 1 -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <Zap class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Instant Real-Time Sync</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Every card drag, title edit, and status transition is broadcast instantaneously to your team through collaborative event streams. No refreshing required.
            </p>
          </div>
        </div>

        <!-- Feature 2 -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <Terminal class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Keyboard-First Velocity</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Triage issues without leaving your keyboard. Press <kbd class="px-1.5 py-0.5 rounded bg-surface-container font-mono text-[10px]">⌘K</kbd> to jump between workspaces, search issues, or execute actions in milliseconds.
            </p>
          </div>
        </div>

        <!-- Feature 3 -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <RotateCw class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Focused Cycles & Sprints</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Prevent backlog fatigue by time-boxing work into high-impact cycles. Keep your team aligned on what matters now without complex setup overhead.
            </p>
          </div>
        </div>

        <!-- Feature 4 -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <Layers class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Multi-Tenant Workspaces</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Create isolated workspaces for different products, client teams, or departments with dedicated member permissions and slug routing.
            </p>
          </div>
        </div>

        <!-- Feature 5 -->
        <div id="security" class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <ShieldCheck class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Hardened Security</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Modern salted password hashing, automatic token rotation, and active session protection keep your team's code and tasks safe.
            </p>
          </div>
        </div>

        <!-- Feature 6 -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4 hover:border-primary/40 transition-all group">
          <div class="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center text-primary group-hover:scale-105 transition-transform">
            <CircleDot class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-base font-bold text-on-surface">Clean Developer Experience</h3>
            <p class="text-xs text-on-surface-variant mt-1.5 leading-relaxed">
              Designed with a refined dark-mode palette, crisp typography, and uncluttered views so planning feels as satisfying as writing code.
            </p>
          </div>
        </div>
      </div>
    </section>

    <!-- 5. Comparison Section: Traceline vs Legacy Trackers -->
    <section id="comparison" class="py-16 bg-surface-container-low/50 border-y border-outline-variant/15">
      <div class="max-w-5xl mx-auto px-6">
        <div class="text-center mb-12">
          <h2 class="text-xs uppercase font-mono tracking-wider text-primary font-bold">The Difference</h2>
          <p class="mt-2 text-2xl sm:text-3xl font-extrabold text-on-surface tracking-tight">
            Built for engineering flow, not ticket bureaucracy.
          </p>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
          <!-- Legacy Tools Column -->
          <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 flex flex-col gap-4">
            <div class="flex items-center justify-between pb-3 border-b border-outline-variant/15">
              <span class="font-bold text-sm text-outline">Traditional Issue Trackers</span>
              <span class="text-xs px-2 py-0.5 rounded bg-surface-container text-outline">Outdated</span>
            </div>
            <ul class="flex flex-col gap-3 text-xs text-on-surface-variant">
              <li class="flex items-start gap-2.5">
                <span class="text-error font-bold text-base leading-none">×</span>
                <span>5 to 10 second page loads and constant spinners</span>
              </li>
              <li class="flex items-start gap-2.5">
                <span class="text-error font-bold text-base leading-none">×</span>
                <span>Overwhelming 40-field ticket creation dialogs</span>
              </li>
              <li class="flex items-start gap-2.5">
                <span class="text-error font-bold text-base leading-none">×</span>
                <span>Clunky UI that requires constant mouse navigation</span>
              </li>
              <li class="flex items-start gap-2.5">
                <span class="text-error font-bold text-base leading-none">×</span>
                <span>Stale board views requiring manual browser reloads</span>
              </li>
            </ul>
          </div>

          <!-- Traceline Column -->
          <div class="p-6 rounded-2xl bg-surface-container-lowest border-2 border-primary/50 shadow-lg shadow-primary/5 flex flex-col gap-4">
            <div class="flex items-center justify-between pb-3 border-b border-primary/20">
              <div class="flex items-center gap-2">
                <TracelineIcon :size="20" />
                <span class="font-bold text-sm text-on-surface">Traceline</span>
              </div>
              <span class="text-xs px-2 py-0.5 rounded bg-primary/20 text-primary font-semibold">Recommended</span>
            </div>
            <ul class="flex flex-col gap-3 text-xs text-on-surface">
              <li class="flex items-start gap-2.5">
                <Check class="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
                <span>Instant zero-lag interactions with real-time updates</span>
              </li>
              <li class="flex items-start gap-2.5">
                <Check class="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
                <span>Clean, minimal issue cards with just the details that matter</span>
              </li>
              <li class="flex items-start gap-2.5">
                <Check class="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
                <span>Fluid keyboard navigation and global ⌘K Command Palette</span>
              </li>
              <li class="flex items-start gap-2.5">
                <Check class="w-4 h-4 text-emerald-400 shrink-0 mt-0.5" />
                <span>Instant live synchronization across all team members</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </section>

    <!-- 6. Bottom Call to Action (The Final Hook) -->
    <section class="py-24 px-6 text-center relative overflow-hidden">
      <div class="max-w-3xl mx-auto flex flex-col items-center">
        <TracelineIcon :size="48" :badge="true" class="mb-6 shadow-xl" />

        <h2 class="text-3xl sm:text-4xl font-extrabold text-on-surface tracking-tight">
          Ready to experience high-velocity issue tracking?
        </h2>
        <p class="mt-4 text-sm sm:text-base text-on-surface-variant max-w-xl leading-relaxed">
          Create a workspace in 30 seconds. No credit card required. Free forever for small teams.
        </p>

        <div class="mt-8 flex flex-wrap items-center justify-center gap-4">
          <button
            @click="navigateToRegister"
            class="flex items-center gap-2 px-6 py-3 rounded-xl bg-[#001F47] hover:bg-[#002D62] text-white border border-[#003366]/70 font-semibold text-sm shadow-lg shadow-[#001F47]/30 hover:shadow-[#001F47]/50 hover:-translate-y-0.5 transition-all cursor-pointer"
          >
            <span>Create Your Free Workspace</span>
            <ArrowRight class="w-4 h-4" />
          </button>
          <button
            @click="navigateToLogin"
            class="px-5 py-3 rounded-xl bg-surface-container hover:bg-surface-container-high border border-outline-variant/20 text-on-surface font-semibold text-sm transition-all cursor-pointer"
          >
            Sign In to Existing Account
          </button>
        </div>
      </div>
    </section>

    <!-- 7. Footer -->
    <footer class="border-t border-outline-variant/15 py-12 px-6 bg-surface-container-lowest text-xs text-on-surface-variant">
      <div class="max-w-7xl mx-auto flex flex-col sm:flex-row items-center justify-between gap-6">
        <div class="flex items-center gap-3">
          <TracelineIcon :size="24" />
          <span class="font-bold text-on-surface">Traceline</span>
          <span class="text-outline font-mono">· Fast, modern issue tracking</span>
        </div>

        <div class="flex flex-wrap items-center justify-center gap-5">
          <a href="#features" class="hover:text-on-surface transition-colors">Features</a>
          <a href="#interactive-demo" class="hover:text-on-surface transition-colors">Demo</a>
          <a href="#comparison" class="hover:text-on-surface transition-colors">Why Traceline</a>
          <a href="#security" class="hover:text-on-surface transition-colors">Security</a>
          <button type="button" @click="activeLegalDoc = TERMS_OF_SERVICE" class="hover:text-on-surface transition-colors cursor-pointer">Terms of Service</button>
          <button type="button" @click="activeLegalDoc = PRIVACY_POLICY" class="hover:text-on-surface transition-colors cursor-pointer">Privacy Policy</button>
          <button type="button" @click="contactWidgetStore.open()" class="hover:text-on-surface transition-colors cursor-pointer">Contact Support</button>
          <button type="button" @click="cookieConsentStore.openPreferencesModal()" class="hover:text-on-surface transition-colors cursor-pointer">Cookie Preferences</button>
          <button @click="navigateToLogin" class="hover:text-on-surface transition-colors cursor-pointer">Sign In</button>
          <button @click="navigateToRegister" class="text-primary hover:underline font-semibold cursor-pointer">Sign Up</button>
        </div>

        <div class="text-[11px] text-outline font-mono">
          © 2026 Traceline. Built for speed.
        </div>
      </div>
    </footer>

    <LegalDocumentModal
      v-if="activeLegalDoc"
      :is-open="Boolean(activeLegalDoc)"
      :document="activeLegalDoc"
      @close="activeLegalDoc = null"
    />
  </div>
</template>
