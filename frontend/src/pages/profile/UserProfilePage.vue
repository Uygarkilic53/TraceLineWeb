<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue';
import { useRouter } from 'vue-router';
import { useAuthStore } from '@/stores/authStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { authApi } from '@/api/auth';
import { useToast, getErrorMessage } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { SessionSummary } from '@/types/schema';
import {
  Save,
  ShieldCheck,
  Lock,
  Laptop,
  Smartphone,
  ShieldAlert,
  Key,
  Upload,
  Trash2,
  Cookie,
  X,
  RefreshCw,
} from 'lucide-vue-next';

const router = useRouter();
const authStore = useAuthStore();
const cookieConsentStore = useCookieConsentStore();
const toast = useToast();

const COMMON_TIMEZONES = [
  'UTC',
  'America/New_York',
  'America/Chicago',
  'America/Denver',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Europe/London',
  'Europe/Berlin',
  'Europe/Paris',
  'Europe/Istanbul',
  'Asia/Dubai',
  'Asia/Kolkata',
  'Asia/Singapore',
  'Asia/Tokyo',
  'Australia/Sydney',
];

const fileInputRef = ref<HTMLInputElement | null>(null);
const isAvatarLoading = ref(false);

// Profile state
const fullName = ref('');
const roleTitle = ref('');
const timezone = ref('UTC');
const profileError = ref<string | null>(null);
const isSavingProfile = ref(false);

watch(
  () => authStore.user,
  (user) => {
    if (!user) return;
    fullName.value = user.fullName || user.full_name || '';
    roleTitle.value = user.roleTitle ?? user.role_title ?? '';
    timezone.value = user.timezone || 'UTC';
  },
  { immediate: true }
);

const timezoneOptions = computed<string[]>(() => {
  const current = timezone.value?.trim();
  if (current && !COMMON_TIMEZONES.includes(current)) {
    return [current, ...COMMON_TIMEZONES];
  }
  return COMMON_TIMEZONES;
});

const hasPassword = computed<boolean>(() => {
  return (authStore.user?.hasPassword ?? authStore.user?.has_password) !== false;
});

// Password change state
const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const passwordError = ref<string | null>(null);
const isUpdatingPassword = ref(false);

// Active sessions state
const sessions = ref<SessionSummary[]>([]);
const isLoadingSessions = ref(false);
const sessionsError = ref<string | null>(null);
const busySessionId = ref<string | null>(null);
const isRevokingOthers = ref(false);

// Delete account modal state
const isDeleteModalOpen = ref(false);
const deletePassword = ref('');
const deleteConfirmation = ref('');
const deleteAccountError = ref<string | null>(null);
const isDeletingAccount = ref(false);

function parseSessionDevice(userAgent?: string): { title: string; subtitle: string; isMobile: boolean } {
  const ua = (userAgent || '').trim();
  if (!ua) {
    return { title: 'Web Browser Session', subtitle: 'Unknown user agent', isMobile: false };
  }

  const isMobile = /iPhone|Android|Mobile|iPad/i.test(ua);
  let browser = 'Browser';
  if (/Edg\//i.test(ua)) browser = 'Microsoft Edge';
  else if (/Chrome\//i.test(ua)) browser = 'Chrome';
  else if (/Firefox\//i.test(ua)) browser = 'Firefox';
  else if (/Safari\//i.test(ua)) browser = 'Safari';

  let os = 'Desktop';
  if (/iPhone|iPad/i.test(ua)) os = 'iOS';
  else if (/Android/i.test(ua)) os = 'Android';
  else if (/Mac OS X|Macintosh/i.test(ua)) os = 'macOS';
  else if (/Windows/i.test(ua)) os = 'Windows';
  else if (/Linux/i.test(ua)) os = 'Linux';

  return {
    title: `${os} · ${browser}`,
    subtitle: ua.length > 72 ? `${ua.slice(0, 72)}...` : ua,
    isMobile,
  };
}

function formatSessionTimestamp(raw?: string): string {
  if (!raw) return 'Recently';
  const dt = new Date(raw);
  if (Number.isNaN(dt.getTime())) return raw;
  return dt.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

async function fetchSessions(): Promise<void> {
  isLoadingSessions.value = true;
  sessionsError.value = null;
  try {
    sessions.value = await authApi.listSessions();
  } catch (err: unknown) {
    sessionsError.value = getErrorMessage(err, 'Failed to load active sessions.');
  } finally {
    isLoadingSessions.value = false;
  }
}

onMounted(() => {
  void fetchSessions();
});

async function handleSaveProfile(): Promise<void> {
  profileError.value = null;
  const trimmedName = fullName.value.trim();
  if (!trimmedName) {
    profileError.value = 'Full name cannot be empty.';
    return;
  }
  if (trimmedName.length > 100) {
    profileError.value = 'Full name must be 100 characters or less.';
    return;
  }
  const trimmedRole = roleTitle.value.trim();
  if (trimmedRole.length > 100) {
    profileError.value = 'Role title must be 100 characters or less.';
    return;
  }

  isSavingProfile.value = true;
  try {
    await authStore.updateProfile({
      full_name: trimmedName,
      role_title: trimmedRole,
      timezone: timezone.value || 'UTC',
    });
    toast.success('Profile updated successfully.');
  } catch (err: unknown) {
    profileError.value = getErrorMessage(err, 'Failed to update profile.');
  } finally {
    isSavingProfile.value = false;
  }
}

async function handleUpdatePassword(): Promise<void> {
  passwordError.value = null;
  if (hasPassword.value && !currentPassword.value) {
    passwordError.value = 'Current password is required.';
    return;
  }
  if (!newPassword.value || newPassword.value.length < 8) {
    passwordError.value = 'New password must be at least 8 characters.';
    return;
  }
  if (newPassword.value !== confirmPassword.value) {
    passwordError.value = 'New passwords do not match.';
    return;
  }

  isUpdatingPassword.value = true;
  try {
    await authStore.changePassword({
      ...(hasPassword.value ? { current_password: currentPassword.value } : {}),
      new_password: newPassword.value,
    });
    currentPassword.value = '';
    newPassword.value = '';
    confirmPassword.value = '';
    toast.success('Password updated. Other device sessions have been revoked.');
    await fetchSessions();
  } catch (err: unknown) {
    passwordError.value = getErrorMessage(err, 'Failed to update password.');
  } finally {
    isUpdatingPassword.value = false;
  }
}

async function handleRevokeSession(id: string): Promise<void> {
  if (!id || busySessionId.value) return;
  busySessionId.value = id;
  try {
    await authApi.revokeSession(id);
    sessions.value = sessions.value.filter((s) => s.id !== id);
    toast.info('Session revoked successfully.');
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, 'Failed to revoke session.'));
  } finally {
    busySessionId.value = null;
  }
}

async function handleRevokeAllOthers(): Promise<void> {
  if (isRevokingOthers.value) return;
  isRevokingOthers.value = true;
  try {
    await authApi.revokeOtherSessions();
    sessions.value = sessions.value.filter((s) => s.is_current || s.isCurrent);
    toast.info('All other device sessions have been revoked.');
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, 'Failed to revoke other sessions.'));
  } finally {
    isRevokingOthers.value = false;
  }
}

function openDeleteModal(): void {
  deletePassword.value = '';
  deleteConfirmation.value = '';
  deleteAccountError.value = null;
  isDeleteModalOpen.value = true;
}

async function handleDeleteAccount(): Promise<void> {
  deleteAccountError.value = null;
  if (deleteConfirmation.value.trim().toUpperCase() !== 'DELETE') {
    deleteAccountError.value = 'Please type DELETE to confirm permanent account deletion.';
    return;
  }
  if (hasPassword.value && !deletePassword.value) {
    deleteAccountError.value = 'Current password is required to delete your account.';
    return;
  }

  isDeletingAccount.value = true;
  try {
    await authStore.deleteAccount({
      ...(hasPassword.value ? { password: deletePassword.value } : {}),
      confirmation: deleteConfirmation.value.trim(),
    });
    isDeleteModalOpen.value = false;
    toast.success('Your account has been permanently deleted.');
    await router.push('/');
  } catch (err: unknown) {
    deleteAccountError.value = getErrorMessage(err, 'Failed to delete account.');
  } finally {
    isDeletingAccount.value = false;
  }
}

function triggerFileInput(): void {
  fileInputRef.value?.click();
}

async function onFileSelected(event: Event): Promise<void> {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  if (!file) return;

  target.value = '';

  const validTypes = ['image/jpeg', 'image/png', 'image/webp'];
  if (!validTypes.includes(file.type)) {
    toast.error('Only JPEG, PNG, and WebP images are supported.');
    return;
  }

  const maxSize = 5 * 1024 * 1024;
  if (file.size > maxSize) {
    toast.error('Avatar image must be smaller than 5MB.');
    return;
  }

  isAvatarLoading.value = true;
  try {
    await authStore.uploadAvatar(file);
    toast.success('Avatar updated successfully.');
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, 'Failed to upload avatar.'));
  } finally {
    isAvatarLoading.value = false;
  }
}

async function handleDeleteAvatar(): Promise<void> {
  if (!authStore.userAvatar) return;

  isAvatarLoading.value = true;
  try {
    await authStore.deleteAvatar();
    toast.success('Avatar removed successfully.');
  } catch (err: unknown) {
    toast.error(getErrorMessage(err, 'Failed to remove avatar.'));
  } finally {
    isAvatarLoading.value = false;
  }
}
</script>

<template>
  <AppLayout>
    <div class="flex flex-col w-full pb-16">
      <!-- Header -->
      <div class="py-5 border-b border-outline-variant/10 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 class="text-xl font-bold text-on-surface">User Profile &amp; Account Security</h1>
          <p class="text-xs text-on-surface-variant mt-0.5">Manage your personal information, login credentials, and active device sessions.</p>
        </div>

        <button
          type="button"
          data-testid="save-profile-btn"
          :disabled="isSavingProfile"
          @click="handleSaveProfile"
          class="flex items-center gap-2 px-3.5 py-2 rounded-xl bg-primary text-on-primary hover:bg-primary/90 text-xs font-semibold shadow-sm transition-all cursor-pointer disabled:opacity-60"
        >
          <LoadingSpinner v-if="isSavingProfile" size="xs" />
          <Save v-else class="w-3.5 h-3.5 shrink-0" />
          <span>Save Profile</span>
        </button>
      </div>

      <div class="flex flex-col gap-6 mt-6 max-w-4xl">
        <!-- 1. Profile Details Card -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-6">
          <div class="flex flex-col sm:flex-row items-start sm:items-center gap-5">
            <!-- User Avatar Display -->
            <div class="relative w-16 h-16 rounded-2xl bg-primary-container text-on-primary-container flex items-center justify-center font-bold text-xl shadow-md overflow-hidden shrink-0 border border-outline-variant/20">
              <img
                v-if="authStore.userAvatar"
                :src="authStore.userAvatar"
                :alt="authStore.displayName"
                class="w-full h-full object-cover"
              />
              <span v-else>{{ authStore.userInitials }}</span>
              <LoadingSpinner v-if="isAvatarLoading" overlay />
            </div>

            <div class="flex flex-col gap-2 min-w-0">
              <div class="flex flex-col">
                <h3 class="text-base font-semibold text-on-surface">{{ authStore.displayName }}</h3>
                <p class="text-xs text-on-surface-variant font-mono">{{ authStore.userEmail || 'developer@traceline.app' }}</p>
              </div>

              <!-- Avatar Actions -->
              <div class="flex items-center gap-2 pt-1">
                <input
                  ref="fileInputRef"
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  class="hidden"
                  @change="onFileSelected"
                />
                <button
                  type="button"
                  :disabled="isAvatarLoading"
                  @click="triggerFileInput"
                  class="flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-surface-container hover:bg-surface-container-high text-xs font-medium text-on-surface transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  <Upload class="w-3.5 h-3.5 shrink-0" />
                  <span>Upload Avatar</span>
                </button>

                <button
                  v-if="authStore.userAvatar"
                  type="button"
                  :disabled="isAvatarLoading"
                  @click="handleDeleteAvatar"
                  class="flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-error/10 hover:bg-error/20 text-xs font-medium text-error transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  <Trash2 class="w-3.5 h-3.5 shrink-0" />
                  <span>Remove</span>
                </button>
              </div>
              <p class="text-[11px] text-on-surface-variant">JPEG, PNG, or WebP up to 5MB.</p>
            </div>
          </div>

          <p
            v-if="profileError"
            data-testid="profile-form-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ profileError }}
          </p>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label for="profile-full-name" class="block text-outline mb-1.5 font-medium">Full Name</label>
              <input
                id="profile-full-name"
                v-model="fullName"
                type="text"
                maxlength="100"
                :disabled="isSavingProfile"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors"
              />
            </div>
            <div>
              <label for="profile-email" class="block text-outline mb-1.5 font-medium">Primary Email</label>
              <input
                id="profile-email"
                :value="authStore.userEmail"
                disabled
                class="w-full bg-surface-container-low text-outline font-mono px-3 py-2 rounded-xl border border-outline-variant/20 cursor-not-allowed"
              />
            </div>
            <div>
              <label for="profile-role-title" class="block text-outline mb-1.5 font-medium">Role Title</label>
              <input
                id="profile-role-title"
                v-model="roleTitle"
                type="text"
                maxlength="100"
                placeholder="e.g. Staff Engineer"
                :disabled="isSavingProfile"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors"
              />
            </div>
            <div>
              <label for="profile-timezone" class="block text-outline mb-1.5 font-medium">Timezone</label>
              <select
                id="profile-timezone"
                v-model="timezone"
                :disabled="isSavingProfile"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors cursor-pointer"
              >
                <option v-for="tz in timezoneOptions" :key="tz" :value="tz">
                  {{ tz }}
                </option>
              </select>
            </div>
          </div>
        </div>

        <!-- 2. Security & Password Management -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-start gap-3">
            <div class="w-9 h-9 rounded-xl bg-primary/10 flex items-center justify-center text-primary shrink-0 mt-0.5">
              <ShieldCheck class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Security &amp; Password Management</h3>
              <p class="text-xs text-on-surface-variant mt-0.5 leading-relaxed">
                Your password is protected by Argon2id, an industry-standard salted hashing method. Updating your password automatically revokes all other active device sessions.
              </p>
            </div>
          </div>

          <p
            v-if="passwordError"
            data-testid="password-form-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ passwordError }}
          </p>

          <form
            data-testid="change-password-form"
            @submit.prevent="handleUpdatePassword"
            class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs pt-2"
          >
            <div v-if="hasPassword">
              <label for="pwd-current" class="block text-outline mb-1.5 font-medium">Current Password</label>
              <input
                id="pwd-current"
                v-model="currentPassword"
                type="password"
                autocomplete="current-password"
                :disabled="isUpdatingPassword"
                placeholder="••••••••••••"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
              />
            </div>
            <div>
              <label for="pwd-new" class="block text-outline mb-1.5 font-medium">
                {{ hasPassword ? 'New Password' : 'Set Account Password' }}
              </label>
              <input
                id="pwd-new"
                v-model="newPassword"
                type="password"
                autocomplete="new-password"
                :disabled="isUpdatingPassword"
                placeholder="••••••••••••"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
              />
            </div>
            <div>
              <label for="pwd-confirm" class="block text-outline mb-1.5 font-medium">Confirm Password</label>
              <input
                id="pwd-confirm"
                v-model="confirmPassword"
                type="password"
                autocomplete="new-password"
                :disabled="isUpdatingPassword"
                placeholder="••••••••••••"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
              />
            </div>

            <div class="sm:col-span-3 flex justify-end pt-2">
              <button
                type="submit"
                :disabled="isUpdatingPassword"
                data-testid="update-password-btn"
                class="flex items-center gap-2 px-4 py-2 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-on-surface text-xs font-semibold transition-all cursor-pointer disabled:opacity-60"
              >
                <LoadingSpinner v-if="isUpdatingPassword" size="xs" />
                <Key v-else class="w-3.5 h-3.5 shrink-0" />
                <span>{{ hasPassword ? 'Update Password' : 'Set Password' }}</span>
              </button>
            </div>
          </form>
        </div>

        <!-- 3. Active Sessions -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-start gap-3">
              <div class="w-9 h-9 rounded-xl bg-surface-container flex items-center justify-center text-on-surface-variant shrink-0 mt-0.5">
                <Lock class="w-4 h-4" />
              </div>
              <div>
                <h3 class="text-sm font-semibold text-on-surface">Active Sessions</h3>
                <p class="text-xs text-on-surface-variant mt-0.5">Live refresh token sessions with automatic rotation.</p>
              </div>
            </div>
            <div class="flex items-center gap-3">
              <button
                type="button"
                @click="fetchSessions"
                :disabled="isLoadingSessions"
                title="Refresh sessions"
                aria-label="Refresh sessions"
                class="p-1.5 rounded-lg text-outline hover:text-on-surface hover:bg-surface-container transition-colors cursor-pointer"
              >
                <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': isLoadingSessions }" />
              </button>
              <button
                v-if="sessions.some((s) => !(s.is_current || s.isCurrent))"
                type="button"
                data-testid="revoke-other-sessions-btn"
                :disabled="isRevokingOthers"
                @click="handleRevokeAllOthers"
                class="flex items-center gap-1.5 text-xs text-error hover:underline transition-colors cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="isRevokingOthers" size="xs" />
                <ShieldAlert v-else class="w-3.5 h-3.5 shrink-0" />
                <span>Revoke All Others</span>
              </button>
            </div>
          </div>

          <div v-if="isLoadingSessions && sessions.length === 0" class="py-6 flex justify-center">
            <LoadingSpinner size="sm" label="Loading active sessions..." />
          </div>

          <p
            v-else-if="sessionsError"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ sessionsError }}
          </p>

          <div v-else-if="sessions.length === 0" class="py-4 text-xs text-outline text-center">
            No active refresh sessions recorded.
          </div>

          <div v-else class="flex flex-col gap-2.5 pt-1">
            <div
              v-for="sess in sessions"
              :key="sess.id"
              data-testid="session-row"
              class="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant/15 flex items-center justify-between gap-3 text-xs"
            >
              <div class="flex items-center gap-3 min-w-0">
                <div class="w-8 h-8 rounded-lg bg-surface-container flex items-center justify-center text-outline shrink-0">
                  <Smartphone v-if="parseSessionDevice(sess.user_agent || sess.userAgent).isMobile" class="w-4 h-4" />
                  <Laptop v-else class="w-4 h-4" />
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span class="font-medium text-on-surface truncate">
                      {{ parseSessionDevice(sess.user_agent || sess.userAgent).title }}
                    </span>
                    <span
                      v-if="sess.is_current || sess.isCurrent"
                      class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-emerald-500/15 text-emerald-400 font-bold shrink-0"
                    >
                      CURRENT DEVICE
                    </span>
                  </div>
                  <span class="text-[11px] text-outline font-mono block truncate">
                    {{ sess.ip_address || sess.ipAddress || 'Unknown IP' }} · Created {{ formatSessionTimestamp(sess.created_at || sess.createdAt) }}
                  </span>
                </div>
              </div>

              <button
                v-if="!(sess.is_current || sess.isCurrent)"
                type="button"
                data-testid="revoke-session-btn"
                :disabled="busySessionId === sess.id"
                @click="handleRevokeSession(sess.id)"
                class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-surface-container-high hover:bg-error-container hover:text-error text-[11px] font-medium transition-colors cursor-pointer shrink-0 disabled:opacity-50"
              >
                <LoadingSpinner v-if="busySessionId === sess.id" size="xs" />
                <span>Revoke</span>
              </button>
            </div>
          </div>
        </div>

        <!-- 4. Privacy & Cookie Preferences -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div class="flex items-start gap-3">
            <div class="w-9 h-9 rounded-xl bg-primary/10 flex items-center justify-center text-primary shrink-0 mt-0.5">
              <Cookie class="w-4 h-4 shrink-0" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Privacy &amp; Cookie Preferences</h3>
              <p class="text-xs text-on-surface-variant mt-0.5">
                Current setting:
                <span class="font-mono font-semibold text-on-surface">{{ cookieConsentStore.summaryLabel }}</span>.
                Manage whether optional theme and onboarding preferences are saved locally.
              </p>
            </div>
          </div>

          <button
            type="button"
            @click="cookieConsentStore.openPreferencesModal()"
            class="px-4 py-2 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-on-surface text-xs font-semibold transition-colors cursor-pointer shrink-0 self-start sm:self-center"
          >
            Manage Preferences
          </button>
        </div>

        <!-- 5. Danger Zone: Delete Account -->
        <div class="p-6 rounded-2xl bg-error-container/10 border border-error/30 shadow-sm flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div class="flex items-start gap-3">
            <div class="w-9 h-9 rounded-xl bg-error/15 flex items-center justify-center text-error shrink-0 mt-0.5">
              <ShieldAlert class="w-4 h-4 shrink-0" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-error">Delete Account</h3>
              <p class="text-xs text-on-surface-variant mt-0.5 leading-relaxed">
                Permanently delete your account and active sessions. If you are the sole owner of any workspace, transfer ownership or delete that workspace first.
              </p>
            </div>
          </div>

          <button
            type="button"
            data-testid="delete-account-open-btn"
            @click="openDeleteModal"
            class="px-4 py-2 rounded-xl bg-error text-on-error hover:bg-error/90 text-xs font-semibold transition-colors cursor-pointer shrink-0 self-start sm:self-center"
          >
            Delete Account
          </button>
        </div>
      </div>

      <!-- Delete Account Modal -->
      <div
        v-if="isDeleteModalOpen"
        class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
      >
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Confirm Account Deletion"
          data-testid="delete-account-modal"
          class="bg-surface-container-low border border-error/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4"
        >
          <div class="flex items-start justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold text-error">Permanently Delete Account</h3>
              <p class="text-xs text-on-surface-variant mt-1">
                This action cannot be undone. Your issues will remain attributed to a deleted user placeholder, and your sessions and avatar will be removed.
              </p>
            </div>
            <button
              type="button"
              @click="isDeleteModalOpen = false"
              class="text-outline hover:text-on-surface p-1 cursor-pointer"
              title="Close dialog"
              aria-label="Close dialog"
            >
              <X class="w-4 h-4 shrink-0" />
            </button>
          </div>

          <p
            v-if="deleteAccountError"
            data-testid="delete-account-error"
            class="text-xs text-error bg-error-container/20 border border-error/30 rounded-xl px-3 py-2"
          >
            {{ deleteAccountError }}
          </p>

          <form @submit.prevent="handleDeleteAccount" class="space-y-3 text-xs">
            <div v-if="hasPassword">
              <label for="delete-account-pwd" class="block text-outline mb-1 font-medium">Current Password</label>
              <input
                id="delete-account-pwd"
                v-model="deletePassword"
                type="password"
                :disabled="isDeletingAccount"
                placeholder="Enter your password"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-error font-mono"
              />
            </div>

            <div>
              <label for="delete-account-confirm" class="block text-outline mb-1 font-medium">
                Type <span class="font-mono font-bold text-on-surface">DELETE</span> to confirm
              </label>
              <input
                id="delete-account-confirm"
                v-model="deleteConfirmation"
                type="text"
                :disabled="isDeletingAccount"
                placeholder="DELETE"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-error font-mono"
              />
            </div>

            <div class="flex gap-2 pt-2">
              <button
                type="button"
                @click="isDeleteModalOpen = false"
                :disabled="isDeletingAccount"
                class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-all cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                data-testid="confirm-delete-account-btn"
                :disabled="isDeletingAccount || deleteConfirmation.trim().toUpperCase() !== 'DELETE'"
                class="flex-1 flex items-center justify-center gap-1.5 py-2 px-3 rounded-xl bg-error text-on-error text-xs font-semibold hover:bg-error/90 transition-all cursor-pointer disabled:opacity-50"
              >
                <LoadingSpinner v-if="isDeletingAccount" size="xs" />
                <span>Delete Permanently</span>
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
