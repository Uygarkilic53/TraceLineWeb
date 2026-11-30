<script setup lang="ts">
import { ref } from 'vue';
import { useAuthStore } from '@/stores/authStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { useToast, getErrorMessage } from '@/composables/useToast';
import AppLayout from '@/layouts/AppLayout.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import type { SessionInfo } from '@/types/schema';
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
} from 'lucide-vue-next';

const authStore = useAuthStore();
const cookieConsentStore = useCookieConsentStore();
const toast = useToast();

const fileInputRef = ref<HTMLInputElement | null>(null);
const isAvatarLoading = ref(false);

const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');

const sessions = ref<SessionInfo[]>([
  {
    id: 'sess-1',
    familyId: 'fam-1',
    tokenHashPreview: '8f2a1b9c3d4e5f60',
    device: 'Desktop Mac / Chrome',
    browser: 'Chrome 122.0',
    os: 'macOS Sonoma',
    ipAddress: '192.168.1.42',
    region: 'San Francisco, US',
    createdAt: 'Today at 09:14',
    expiresAt: 'In 14 days',
    revokedAt: null,
    isCurrent: true,
  },
  {
    id: 'sess-2',
    familyId: 'fam-2',
    tokenHashPreview: '3c7d1e9f0a2b4c6e',
    device: 'Mobile iPhone / Safari',
    browser: 'Mobile Safari 17.2',
    os: 'iOS 17.4',
    ipAddress: '172.56.21.9',
    region: 'San Jose, US',
    createdAt: 'Yesterday at 18:22',
    expiresAt: 'In 13 days',
    revokedAt: null,
    isCurrent: false,
  },
]);

function handleSaveProfile(): void {
  toast.success('Profile preferences updated successfully.');
}

function handleUpdatePassword(): void {
  if (!newPassword.value || !confirmPassword.value) {
    toast.error('Please enter a new password.');
    return;
  }
  if (newPassword.value !== confirmPassword.value) {
    toast.error('Passwords do not match.');
    return;
  }
  toast.success('Password updated successfully.');
  currentPassword.value = '';
  newPassword.value = '';
  confirmPassword.value = '';
}

function handleRevokeSession(id: string): void {
  sessions.value = sessions.value.filter((s) => s.id !== id);
  toast.info('Session revoked successfully.');
}

function handleRevokeAllOthers(): void {
  sessions.value = sessions.value.filter((s) => s.isCurrent);
  toast.info('All other device sessions have been revoked.');
}

function triggerFileInput(): void {
  fileInputRef.value?.click();
}

async function onFileSelected(event: Event): Promise<void> {
  const target = event.target as HTMLInputElement;
  const file = target.files?.[0];
  if (!file) return;

  // Clear input value so selecting the same file triggers change if desired
  target.value = '';

  const validTypes = ['image/jpeg', 'image/png', 'image/webp'];
  if (!validTypes.includes(file.type)) {
    toast.error('Only JPEG, PNG, and WebP images are supported.');
    return;
  }

  const maxSize = 5 * 1024 * 1024; // 5MB
  if (file.size > maxSize) {
    toast.error('Avatar image must be smaller than 5MB.');
    return;
  }

  isAvatarLoading.value = true;
  try {
    await authStore.uploadAvatar(file);
    toast.success('Avatar updated successfully.');
  } catch (err: unknown) {
    const message = getErrorMessage(err, 'Failed to upload avatar.');
    toast.error(message);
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
    const message = getErrorMessage(err, 'Failed to remove avatar.');
    toast.error(message);
  } finally {
    isAvatarLoading.value = false;
  }
}
</script>

<template>
  <AppLayout>
    <div class="flex flex-col w-full pb-16">
      <!-- Header: Breadcrumb removed, keeping clean title -->
      <div class="py-5 border-b border-outline-variant/10 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 class="text-xl font-bold text-on-surface">User Profile & Account Security</h1>
          <p class="text-xs text-on-surface-variant mt-0.5">Manage your personal information, login credentials, and active device sessions.</p>
        </div>

        <button
          @click="handleSaveProfile"
          class="flex items-center gap-2 px-3.5 py-2 rounded-xl bg-primary-container hover:bg-primary text-on-primary-container text-xs font-semibold shadow-sm transition-all cursor-pointer"
        >
          <Save class="w-3.5 h-3.5" />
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

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-xs">
            <div>
              <label class="block text-outline mb-1.5 font-medium">Full Name</label>
              <input
                :value="authStore.displayName"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors"
              />
            </div>
            <div>
              <label class="block text-outline mb-1.5 font-medium">Primary Email</label>
              <input
                :value="authStore.userEmail"
                disabled
                class="w-full bg-surface-container-low text-outline font-mono px-3 py-2 rounded-xl border border-outline-variant/20 cursor-not-allowed"
              />
            </div>
            <div>
              <label class="block text-outline mb-1.5 font-medium">Role Title</label>
              <input
                value="Product Engineer"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors"
              />
            </div>
            <div>
              <label class="block text-outline mb-1.5 font-medium">Timezone</label>
              <input
                value="UTC-08:00 (Pacific Time)"
                class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary transition-colors"
              />
            </div>
          </div>
        </div>

        <!-- 2. Security & Password Reset -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-start gap-3">
            <div class="w-9 h-9 rounded-xl bg-primary/10 flex items-center justify-center text-primary shrink-0 mt-0.5">
              <ShieldCheck class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Security & Password Management</h3>
              <p class="text-xs text-on-surface-variant mt-0.5 leading-relaxed">
                Your password is protected by Argon2id, an industry-standard strong salted hashing method that protects your account against password guessing and brute-force attacks.
              </p>
            </div>
          </div>

          <form @submit.prevent="handleUpdatePassword" class="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs pt-2">
            <div>
              <label class="block text-outline mb-1.5 font-medium">Current Password</label>
              <div class="relative">
                <input
                  v-model="currentPassword"
                  type="password"
                  placeholder="••••••••••••"
                  class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
                />
              </div>
            </div>
            <div>
              <label class="block text-outline mb-1.5 font-medium">New Password</label>
              <div class="relative">
                <input
                  v-model="newPassword"
                  type="password"
                  placeholder="••••••••••••"
                  class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
                />
              </div>
            </div>
            <div>
              <label class="block text-outline mb-1.5 font-medium">Confirm Password</label>
              <div class="relative">
                <input
                  v-model="confirmPassword"
                  type="password"
                  placeholder="••••••••••••"
                  class="w-full bg-surface-container text-on-surface px-3 py-2 rounded-xl border border-outline-variant/30 focus:outline-none focus:border-primary font-mono"
                />
              </div>
            </div>

            <div class="sm:col-span-3 flex justify-end pt-2">
              <button
                type="submit"
                class="flex items-center gap-2 px-4 py-2 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-on-surface text-xs font-semibold transition-all cursor-pointer"
              >
                <Key class="w-3.5 h-3.5" />
                <span>Update Password</span>
              </button>
            </div>
          </form>
        </div>

        <!-- 3. Active Sessions -->
        <div class="p-6 rounded-2xl bg-surface-container-lowest border border-outline-variant/20 shadow-sm flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <div class="flex items-start gap-3">
              <div class="w-9 h-9 rounded-xl bg-surface-container flex items-center justify-center text-on-surface-variant shrink-0 mt-0.5">
                <Lock class="w-4 h-4" />
              </div>
              <div>
                <h3 class="text-sm font-semibold text-on-surface">Active Sessions</h3>
                <p class="text-xs text-on-surface-variant mt-0.5">Manage your authenticated devices with automatic token rotation.</p>
              </div>
            </div>
            <button
              @click="handleRevokeAllOthers"
              class="flex items-center gap-1.5 text-xs text-error hover:underline transition-colors cursor-pointer"
            >
              <ShieldAlert class="w-3.5 h-3.5" />
              <span>Revoke All Others</span>
            </button>
          </div>

          <div class="flex flex-col gap-2.5 pt-1">
            <div
              v-for="sess in sessions"
              :key="sess.id"
              class="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant/15 flex items-center justify-between text-xs"
            >
              <div class="flex items-center gap-3">
                <div class="w-8 h-8 rounded-lg bg-surface-container flex items-center justify-center text-outline">
                  <Laptop v-if="sess.device.includes('Desktop') || sess.device.includes('Mac')" class="w-4 h-4" />
                  <Smartphone v-else class="w-4 h-4" />
                </div>
                <div>
                  <div class="flex items-center gap-2">
                    <span class="font-medium text-on-surface">{{ sess.device }}</span>
                    <span
                      v-if="sess.isCurrent"
                      class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-emerald-500/15 text-emerald-400 font-bold"
                    >
                      CURRENT DEVICE
                    </span>
                  </div>
                  <span class="text-[11px] text-outline font-mono">
                    {{ sess.ipAddress }} • {{ sess.region }} • {{ sess.createdAt }}
                  </span>
                </div>
              </div>

              <button
                v-if="!sess.isCurrent"
                @click="handleRevokeSession(sess.id)"
                class="px-2.5 py-1 rounded-lg bg-surface-container-high hover:bg-error-container hover:text-error text-[11px] font-medium transition-colors cursor-pointer"
              >
                Revoke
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
      </div>
    </div>
  </AppLayout>
</template>
