<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useAuthStore } from '@/stores/authStore';
import { useBoardStore } from '@/stores/boardStore';
import { useCookieConsentStore } from '@/stores/cookieConsentStore';
import { useToast } from '@/composables/useToast';
import { TERMS_OF_SERVICE, PRIVACY_POLICY } from '@/terms/legalContent';
import AuthLayout from '@/layouts/AuthLayout.vue';
import TracelineIcon from '@/components/TracelineIcon.vue';
import LoadingSpinner from '@/components/LoadingSpinner.vue';
import {
  LogIn,
  UserPlus,
  Lock,
  AlertCircle,
  X,
  IdCard,
  Mail,
  Eye,
  EyeOff,
  CheckCircle2,
  ArrowRight,
  MailCheck,
  Send,
  KeyRound,
  Check,
} from 'lucide-vue-next';

const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();
const boardStore = useBoardStore();
const cookieConsentStore = useCookieConsentStore();
const toast = useToast();

const isSignedIn = computed(() => authStore.isAuthenticated && authStore.isSessionVerified);
const isOAuthInFlight = ref(route.query.oauth_success === 'true');

// State
const currentTab = ref<'login' | 'signup'>('login');
const fullName = ref('');
const email = ref('');
const password = ref('');
const rememberMe = ref(true);
const isPasswordVisible = ref(false);

// Inline error state
const errorMessage = ref('');
const errorTitle = ref('Authentication failed');
const hasError = ref(false);

// Modals
const showForgotModal = ref(false);
const forgotEmail = ref('');
const forgotError = ref('');
const isForgotLoading = ref(false);

const showResetModal = ref(false);
const resetToken = ref('');
const resetNewPassword = ref('');
const resetConfirmPassword = ref('');
const resetError = ref('');
const isResetLoading = ref(false);
const isResetPasswordVisible = ref(false);
const isResetConfirmVisible = ref(false);

const showTermsModal = ref(false);
const showPrivacyModal = ref(false);

// Password strength calculation
interface PasswordStrength {
  score: number;
  hasLength: boolean;
  hasSymbol: boolean;
  hasMixedCase: boolean;
  widthPercent: string;
  barColorClass: string;
}

function calculateStrength(pwd: string): PasswordStrength {
  const hasLength = pwd.length >= 8;
  const hasSymbol = /[\d!@#$%^&*(),.?":{}|<>]/.test(pwd);
  const hasMixedCase = /[a-z]/.test(pwd) && /[A-Z]/.test(pwd);

  let score = 0;
  if (hasLength) score++;
  if (hasSymbol) score++;
  if (hasMixedCase) score++;

  let widthPercent = '10%';
  let barColorClass = 'bg-error';

  if (pwd.length === 0 || score <= 1) {
    widthPercent = pwd.length === 0 ? '10%' : '35%';
    barColorClass = 'bg-error';
  } else if (score === 2) {
    widthPercent = '70%';
    barColorClass = 'bg-tertiary';
  } else {
    widthPercent = '100%';
    barColorClass = 'bg-primary';
  }

  return { score, hasLength, hasSymbol, hasMixedCase, widthPercent, barColorClass };
}

const mainPasswordStrength = computed(() => calculateStrength(password.value));
const resetPasswordStrength = computed(() => calculateStrength(resetNewPassword.value));

function setTab(tab: 'login' | 'signup'): void {
  currentTab.value = tab;
  dismissError();
}

function dismissError(): void {
  hasError.value = false;
  errorMessage.value = '';
  authStore.clearError();
}

function triggerError(title: string, msg: string): void {
  errorTitle.value = title;
  errorMessage.value = msg;
  hasError.value = true;
}

// Main Submit (Login / Register)
async function handleSubmit(): Promise<void> {
  dismissError();

  const trimmedEmail = email.value.trim();
  const rawPassword = password.value;
  const trimmedName = fullName.value.trim();

  if (!trimmedEmail || !rawPassword) {
    triggerError('Missing Information', 'Please provide both email and password.');
    return;
  }

  try {
    if (currentTab.value === 'login') {
      await authStore.login({
        email: trimmedEmail,
        password: rawPassword,
        rememberMe: rememberMe.value,
      });
      toast.success(`Welcome back, ${authStore.displayName}!`, { title: 'Signed In' });
      await router.push('/board');
    } else {
      if (!trimmedName) {
        triggerError('Missing Name', 'Please enter your full name to create an account.');
        return;
      }
      await authStore.register({
        email: trimmedEmail,
        password: rawPassword,
        fullName: trimmedName,
        rememberMe: rememberMe.value,
      });
      toast.success(`Account created! Welcome, ${authStore.displayName}.`, {
        title: 'Registered Successfully',
      });
      await router.push('/board');
    }
  } catch (err: unknown) {
    const fallback = currentTab.value === 'login' ? 'Invalid email or password.' : 'Could not complete registration.';
    const msg = err instanceof Error ? err.message : fallback;
    triggerError(currentTab.value === 'login' ? 'Authentication Failed' : 'Registration Failed', msg);
  }
}

// OAuth Handshake
function handleOAuth(provider: 'google' | 'github'): void {
  toast.info(`Redirecting to ${provider === 'github' ? 'GitHub' : 'Google'}...`, {
    title: 'OAuth Sign In',
  });
  window.location.href = `/api/v1/auth/oauth/${provider}`;
}

// Forgot Password
function openForgotPasswordModal(): void {
  forgotError.value = '';
  if (email.value) {
    forgotEmail.value = email.value;
  }
  showForgotModal.value = true;
}

function closeForgotPasswordModal(): void {
  showForgotModal.value = false;
  forgotError.value = '';
}

async function handleForgotPasswordSubmit(): Promise<void> {
  forgotError.value = '';
  const targetEmail = forgotEmail.value.trim();
  if (!targetEmail) {
    forgotError.value = 'Email address is required.';
    return;
  }

  isForgotLoading.value = true;
  try {
    await authStore.forgotPassword(targetEmail);
    closeForgotPasswordModal();
    toast.success(
      `Recovery link sent via Maildog sandbox to ${targetEmail}. Please check your inbox.`,
      { title: 'Password Reset Dispatched' }
    );
  } catch (err: unknown) {
    forgotError.value = err instanceof Error ? err.message : 'Could not dispatch password recovery.';
  } finally {
    isForgotLoading.value = false;
  }
}

// Reset Password
function openResetPasswordModal(token: string): void {
  resetError.value = '';
  resetToken.value = token;
  showResetModal.value = true;
}

function closeResetPasswordModal(): void {
  showResetModal.value = false;
  resetError.value = '';
}

async function handleResetPasswordSubmit(): Promise<void> {
  resetError.value = '';
  if (resetNewPassword.value !== resetConfirmPassword.value) {
    resetError.value = 'Passwords do not match. Please verify.';
    return;
  }

  isResetLoading.value = true;
  try {
    await authStore.resetPassword({
      token: resetToken.value,
      newPassword: resetNewPassword.value,
    });
    closeResetPasswordModal();
    toast.success('Your password was updated successfully. You can now log in.', {
      title: 'Password Updated',
    });
    setTab('login');
    router.replace({ query: {} });
  } catch (err: unknown) {
    resetError.value = err instanceof Error ? err.message : 'Password reset failed.';
  } finally {
    isResetLoading.value = false;
  }
}

// Theme Toggle
function toggleTheme(): void {
  boardStore.toggleTheme();
  toast.info(`Switched to ${boardStore.currentTheme} theme`, {
    title: 'Theme Changed',
    duration: 2000,
  });
}

function handleKeydown(e: KeyboardEvent): void {
  if (e.shiftKey && (e.key === 'T' || e.key === 't')) {
    e.preventDefault();
    toggleTheme();
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown);

  // Check URL query parameters for resetToken or token
  const queryToken = (route.query.resetToken || route.query.token) as string | undefined;
  if (queryToken) {
    openResetPasswordModal(queryToken);
  }

  // Check URL query parameters for registration tab
  if (route.query.tab === 'signup' || route.query.mode === 'register' || route.query.mode === 'signup') {
    currentTab.value = 'signup';
  } else if (route.query.tab === 'login' || route.query.mode === 'login') {
    currentTab.value = 'login';
  }

  // Watch for dynamic route query changes
  watch(
    () => [route.query.tab, route.query.mode],
    ([tab, mode]) => {
      if (tab === 'signup' || mode === 'register' || mode === 'signup') {
        currentTab.value = 'signup';
      } else if (tab === 'login' || mode === 'login') {
        currentTab.value = 'login';
      }
    }
  );

  // Fetch OAuth provider status to dim/disable unconfigured buttons
  authStore.fetchConfiguredProviders();

  // Check URL query parameters for OAuth provider callback error
  const oauthError = route.query.oauth_error as string | undefined;
  if (oauthError) {
    triggerError('OAuth Authentication Failed', decodeURIComponent(oauthError));
    router.replace({ query: {} });
  }

  // Check URL query parameters for OAuth provider callback success
  const oauthSuccess = route.query.oauth_success as string | undefined;
  if (oauthSuccess === 'true') {
    isOAuthInFlight.value = true;
    authStore
      .refreshSession({ forceRefresh: true })
      .then(async (success) => {
        if (success) {
          toast.success(`Welcome back, ${authStore.displayName}!`, {
            title: 'SSO Signed In',
          });
          await router.replace('/board');
        } else {
          isOAuthInFlight.value = false;
          await router.replace({ query: {} });
          triggerError('Session Restoration Failed', 'Could not establish authenticated session. Please try again.');
        }
      })
      .catch(async () => {
        isOAuthInFlight.value = false;
        await router.replace({ query: {} });
        triggerError('Session Restoration Failed', 'Could not establish authenticated session. Please try again.');
      });
    return;
  }

  // Attempt session restoration if token/cookie exists and redirect if already signed in
  authStore.ensureAuthenticated().then((authenticated) => {
    if (authenticated) {
      router.replace('/board');
    }
  });
});

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown);
});
</script>

<template>
  <AuthLayout>
    <main class="w-full flex flex-col items-center justify-center py-8 px-4 select-none relative z-10">
    <!-- Focused Center Card -->
    <div class="relative w-full max-w-[460px] bg-surface-container-lowest/90 backdrop-blur-xl shadow-2xl rounded-2xl p-7 sm:p-8 transition-all duration-300 border border-outline-variant/20">
      
      <!-- Header Section -->
      <div class="relative flex flex-col items-center text-center">
        <!-- Logo Container with Ambient Backglow -->
        <div
          class="relative mb-3 group cursor-pointer"
          @click="router.push('/')"
          title="Return to homepage"
        >
          <div class="absolute inset-0 bg-primary-container/40 blur-xl rounded-full scale-125 transition-transform duration-500 group-hover:scale-150"></div>
          <TracelineIcon :size="40" :badge="true" />
        </div>

        <div class="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-surface-container-high text-on-surface-variant text-[11px] font-medium tracking-wide uppercase mb-2">
          <span class="w-1.5 h-1.5 rounded-full bg-emerald-400"></span>
          Real-Time Issue Tracker
        </div>

        <h1 class="text-2xl font-bold tracking-tight text-on-surface">Traceline</h1>
        <p class="text-xs text-on-surface-variant mt-1 leading-relaxed max-w-[340px]">
          The unified real-time issue tracker for high-velocity software engineering
        </p>

        <!-- Segmented Pill Toggle (hidden when authenticated or during OAuth exchange) -->
        <div
          v-if="!isSignedIn && !isOAuthInFlight"
          id="tab-controls"
          class="w-full grid grid-cols-2 p-1 bg-surface-container-low rounded-xl mt-5 relative shadow-inner"
        >
          <button
            id="tab-login"
            @click="setTab('login')"
            type="button"
            :class="[
              currentTab === 'login'
                ? 'text-on-primary-container bg-primary-container shadow-md font-semibold'
                : 'text-on-surface-variant hover:text-on-surface font-medium'
            ]"
            class="relative z-10 py-1.5 text-xs rounded-lg transition-all duration-200 flex items-center justify-center gap-1.5 cursor-pointer"
          >
            <LogIn class="w-4 h-4 shrink-0" />
            Log In
          </button>
          <button
            id="tab-signup"
            @click="setTab('signup')"
            type="button"
            :class="[
              currentTab === 'signup'
                ? 'text-on-primary-container bg-primary-container shadow-md font-semibold'
                : 'text-on-surface-variant hover:text-on-surface font-medium'
            ]"
            class="relative z-10 py-1.5 text-xs rounded-lg transition-all duration-200 flex items-center justify-center gap-1.5 cursor-pointer"
          >
            <UserPlus class="w-4 h-4 shrink-0" />
            Create Account
          </button>
        </div>
      </div>

      <!-- OAuth Verification Loading State (Prevents form flash while exchanging cookie) -->
      <div
        v-if="isOAuthInFlight && !isSignedIn"
        id="oauth-loading-state"
        class="mt-6 py-8 flex flex-col items-center justify-center text-center"
      >
        <LoadingSpinner size="md" label="Completing sign in..." />
      </div>

      <!-- Redirecting State (Shown briefly while navigating to board after verification) -->
      <div
        v-if="isSignedIn"
        id="auth-redirecting-state"
        class="mt-6 py-8 flex flex-col items-center justify-center text-center"
      >
        <LoadingSpinner size="md" label="Redirecting to your board..." />
      </div>

      <!-- Inline Error Banner (Prohibited as toast by frontend/AGENTS.md) -->
      <div
        v-if="hasError && !isSignedIn && !isOAuthInFlight"
        id="error-banner"
        class="mt-4 p-3 rounded-xl bg-error-container/20 text-error text-xs flex items-start gap-2.5 transition-all duration-200 shadow-sm border border-error/20"
      >
        <AlertCircle class="w-4 h-4 shrink-0 text-error mt-0.5" />
        <div class="flex-1 leading-snug">
          <span class="font-medium text-error" id="error-title">{{ errorTitle }}:</span>
          <span class="text-on-surface-variant block mt-0.5" id="error-message">{{ errorMessage }}</span>
        </div>
        <button
          type="button"
          @click="dismissError"
          title="Dismiss error"
          aria-label="Dismiss error"
          class="text-on-surface-variant hover:text-on-surface transition-colors p-0.5 -mr-1 cursor-pointer"
        >
          <X class="w-3.5 h-3.5 shrink-0" />
        </button>
      </div>

      <!-- Main Form Section (Hidden when logged in or during OAuth exchange) -->
      <form
        v-if="!isSignedIn && !isOAuthInFlight"
        id="auth-form"
        @submit.prevent="handleSubmit"
        class="mt-5 space-y-3.5"
      >
        <!-- Full Name Field (Sign Up Only) -->
        <div id="full-name-group" :class="{ hidden: currentTab !== 'signup' }">
          <div class="flex items-center justify-between mb-1.5">
            <label class="text-xs font-medium text-on-surface" for="full-name">Full Name</label>
            <span class="text-[10px] text-outline font-mono">Display</span>
          </div>
          <div class="relative flex items-center">
            <IdCard class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
            <input
              id="full-name"
              v-model="fullName"
              class="w-full bg-surface-container-low text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-3.5 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container focus:bg-surface-container transition-all"
              placeholder="Alex Mercer"
              type="text"
            />
          </div>
        </div>

        <!-- Email Field -->
        <div>
          <div class="flex items-center justify-between mb-1.5">
            <label class="text-xs font-medium text-on-surface" for="email">Email Address</label>
          </div>
          <div class="relative flex items-center">
            <Mail class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
            <input
              id="email"
              v-model="email"
              class="w-full bg-surface-container-low text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-3.5 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container focus:bg-surface-container transition-all"
              placeholder="name@company.com"
              required
              type="email"
            />
          </div>
        </div>

        <!-- Password Field -->
        <div>
          <div class="flex items-center justify-between mb-1.5">
            <label class="text-xs font-medium text-on-surface" for="password">Password</label>
            <button
              v-if="currentTab === 'login'"
              id="forgot-password-link"
              type="button"
              @click="openForgotPasswordModal"
              class="text-[11px] text-primary hover:underline transition-colors cursor-pointer"
            >
              Forgot password?
            </button>
          </div>
          <div class="relative flex items-center">
            <Lock class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
            <input
              id="password"
              v-model="password"
              :type="isPasswordVisible ? 'text' : 'password'"
              class="w-full bg-surface-container-low text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-10 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container focus:bg-surface-container transition-all font-mono"
              placeholder="••••••••••••"
              required
            />
            <button
              type="button"
              @click="isPasswordVisible = !isPasswordVisible"
              class="absolute right-2.5 text-outline hover:text-on-surface transition-colors p-1 flex items-center justify-center cursor-pointer"
              :title="isPasswordVisible ? 'Hide password' : 'Show password'"
              :aria-label="isPasswordVisible ? 'Hide password' : 'Show password'"
            >
              <EyeOff v-if="isPasswordVisible" id="eye-icon" class="w-4 h-4 shrink-0" />
              <Eye v-else id="eye-icon" class="w-4 h-4 shrink-0" />
            </button>
          </div>

          <!-- Password Strength Meter & Interactive Checklist (Sign-up only) -->
          <div
            id="password-feedback"
            :class="{ hidden: currentTab !== 'signup' }"
            class="mt-2.5 space-y-2"
          >
            <div class="w-full bg-surface-container-high h-1 rounded-full overflow-hidden flex">
              <div
                id="strength-bar"
                :style="{ width: mainPasswordStrength.widthPercent }"
                :class="mainPasswordStrength.barColorClass"
                class="h-full transition-all duration-300"
              ></div>
            </div>
            <div class="flex items-center justify-between text-[10px] text-outline px-0.5">
              <span
                id="req-length"
                :class="mainPasswordStrength.hasLength ? 'text-primary' : 'text-outline'"
                class="flex items-center gap-1 transition-colors duration-200"
              >
                <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> 8+ chars
              </span>
              <span
                id="req-symbol"
                :class="mainPasswordStrength.hasSymbol ? 'text-primary' : 'text-outline'"
                class="flex items-center gap-1 transition-colors duration-200"
              >
                <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> 1+ num/symbol
              </span>
              <span
                id="req-case"
                :class="mainPasswordStrength.hasMixedCase ? 'text-primary' : 'text-outline'"
                class="flex items-center gap-1 transition-colors duration-200"
              >
                <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> Mixed case
              </span>
            </div>
          </div>
        </div>

        <!-- Remember Me Checkbox -->
        <div class="flex items-center justify-between pt-1">
          <label class="flex items-center gap-2 cursor-pointer select-none group">
            <input
              id="remember"
              v-model="rememberMe"
              class="w-4 h-4 rounded bg-surface-container-low text-primary-container focus:ring-0 focus:ring-offset-0 cursor-pointer accent-primary-container"
              type="checkbox"
            />
            <span class="text-xs text-on-surface-variant group-hover:text-on-surface transition-colors">
              Remember me for 14 days
            </span>
          </label>
          <span class="text-[10px] font-mono text-outline uppercase tracking-wider">Fast Auth</span>
        </div>

        <!-- Primary Submit CTA Button -->
        <button
          id="submit-btn"
          type="submit"
          :disabled="authStore.isLoading"
          class="w-full bg-primary-container hover:bg-primary text-on-primary-container font-semibold py-2.5 px-4 rounded-xl shadow-lg shadow-primary-container/25 transition-all duration-200 flex items-center justify-center gap-2 text-xs group cursor-pointer mt-2 active:scale-[0.99] disabled:opacity-50"
        >
          <span id="cta-label">
            {{ currentTab === 'login' ? 'Continue to Traceline' : 'Create Free Workspace' }}
          </span>
          <ArrowRight id="cta-icon" class="w-4 h-4 shrink-0 group-hover:translate-x-0.5 transition-transform duration-200" />
        </button>

        <!-- Keyboard Shortcut Cue -->
        <div class="flex items-center justify-center gap-1.5 pt-0.5">
          <span class="text-[11px] text-outline">Press</span>
          <kbd class="px-1.5 py-0.5 text-[10px] font-mono bg-surface-container text-on-surface-variant rounded shadow-sm">↵ Return</kbd>
          <span class="text-[11px] text-outline">to submit</span>
        </div>
      </form>

      <!-- Divider & OAuth Section (Hidden when logged in or during OAuth exchange) -->
      <div v-if="!isSignedIn && !isOAuthInFlight">
        <div id="oauth-divider" class="relative my-4 flex items-center justify-center">
          <div class="w-full h-px bg-surface-container-highest"></div>
          <span class="absolute bg-surface-container-lowest px-3 text-[11px] uppercase tracking-wider text-outline font-medium">
            or continue with
          </span>
        </div>

        <!-- SSO Buttons -->
        <div id="oauth-buttons" class="grid grid-cols-2 gap-2.5">
          <button
            @click="handleOAuth('github')"
            type="button"
            class="flex items-center justify-center gap-2 py-2 px-3 rounded-xl bg-surface-container-low hover:bg-surface-container text-xs font-medium text-on-surface transition-all duration-150 shadow-sm hover:shadow cursor-pointer"
          >
            <svg class="w-4 h-4 fill-current text-on-surface" viewBox="0 0 24 24">
              <path clip-rule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z" fill-rule="evenodd"></path>
            </svg>
            <span>GitHub</span>
          </button>

          <button
            @click="handleOAuth('google')"
            type="button"
            class="flex items-center justify-center gap-2 py-2 px-3 rounded-xl bg-surface-container-low hover:bg-surface-container text-xs font-medium text-on-surface transition-all duration-150 shadow-sm hover:shadow cursor-pointer"
          >
            <svg class="w-4 h-4" viewBox="0 0 24 24">
              <path d="M23.745 12.27c0-.7-.06-1.4-.19-2.07H12v4.51h6.6c-.29 1.52-1.14 2.82-2.4 3.68v3.05h3.88c2.27-2.09 3.665-5.17 3.665-9.17z" fill="#4285F4"></path>
              <path d="M12 24c3.24 0 5.95-1.08 7.93-2.91l-3.88-3.05c-1.08.72-2.45 1.16-4.05 1.16-3.12 0-5.77-2.1-6.72-4.93H1.25v3.15C3.26 21.36 7.36 24 12 24z" fill="#34A853"></path>
              <path d="M5.28 14.27c-.25-.72-.38-1.49-.38-2.27s.13-1.55.38-2.27V6.58H1.25C.45 8.18 0 10.03 0 12s.45 3.82 1.25 5.42l4.03-3.15z" fill="#FBBC05"></path>
              <path d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.19 15.24 0 12 0 7.36 0 3.26 2.64 1.25 6.58l4.03 3.15c.95-2.83 3.6-4.98 6.72-4.98z" fill="#EA4335"></path>
            </svg>
            <span>Google</span>
          </button>
        </div>
      </div>

      <!-- Security & Portfolio Footer -->
      <div class="mt-5 pt-3 text-center border-t border-outline-variant/15">
        <div class="flex items-center justify-center gap-1.5 text-[11px] text-outline">
          <Lock class="w-3.5 h-3.5 shrink-0 text-primary" />
          <span>Enterprise-Grade Encryption • Secure Session Protection</span>
        </div>
        <div class="mt-2 text-[10px] text-outline flex items-center justify-center gap-3">
          <button
            @click="showTermsModal = true"
            class="hover:text-primary transition-colors underline decoration-outline-variant underline-offset-2 cursor-pointer"
            type="button"
          >
            Terms of Service
          </button>
          <span>•</span>
          <button
            @click="showPrivacyModal = true"
            class="hover:text-primary transition-colors underline decoration-outline-variant underline-offset-2 cursor-pointer"
            type="button"
          >
            Privacy Policy
          </button>
          <span>•</span>
          <button
            @click="cookieConsentStore.openPreferencesModal()"
            class="hover:text-primary transition-colors underline decoration-outline-variant underline-offset-2 cursor-pointer"
            type="button"
          >
            Cookie Preferences
          </button>
        </div>
      </div>
    </div>

    <!-- 1. Forgot Password Modal -->
    <div
      v-if="showForgotModal"
      id="forgot-password-modal"
      class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
    >
      <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4">
        <div class="flex items-start justify-between">
          <div class="flex items-center gap-2.5">
            <div class="w-9 h-9 rounded-xl bg-primary-container/20 border border-primary-container/40 flex items-center justify-center text-primary">
              <MailCheck class="w-5 h-5 shrink-0" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Forgot your password?</h3>
              <p class="text-[11px] text-on-surface-variant">We'll dispatch a recovery link via Maildog Sandbox</p>
            </div>
          </div>
          <button
            type="button"
            @click="closeForgotPasswordModal"
            title="Close modal"
            aria-label="Close modal"
            class="text-outline hover:text-on-surface p-1 cursor-pointer"
          >
            <X class="w-5 h-5 shrink-0" />
          </button>
        </div>

        <!-- Inline Error Banner for Forgot Password -->
        <div
          v-if="forgotError"
          id="forgot-error-banner"
          class="p-2.5 rounded-xl bg-error-container/20 text-error text-xs flex items-center gap-2 border border-error/20"
        >
          <AlertCircle class="w-4 h-4 shrink-0 text-error" />
          <span id="forgot-error-message" class="flex-1">{{ forgotError }}</span>
        </div>

        <form @submit.prevent="handleForgotPasswordSubmit" class="space-y-3.5">
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5" for="forgot-email">Account Email</label>
            <div class="relative flex items-center">
              <Mail class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
              <input
                id="forgot-email"
                v-model="forgotEmail"
                type="email"
                required
                placeholder="developer@company.com"
                class="w-full bg-surface-container text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-3.5 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container"
              />
            </div>
          </div>
          <div class="flex gap-2 pt-2">
            <button
              type="button"
              @click="closeForgotPasswordModal"
              class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-all"
            >
              Cancel
            </button>
            <button
              id="forgot-submit-btn"
              type="submit"
              :disabled="isForgotLoading"
              class="flex-1 py-2 px-3 rounded-xl bg-primary-container hover:bg-primary text-on-primary-container text-xs font-semibold flex items-center justify-center gap-1.5 shadow-md transition-all disabled:opacity-50"
            >
              <span>Send Reset Link</span>
              <Send class="w-4 h-4 shrink-0" />
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- 2. Reset Password Modal -->
    <div
      v-if="showResetModal"
      id="reset-password-modal"
      class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
    >
      <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-md w-full shadow-2xl space-y-4">
        <div class="flex items-start justify-between">
          <div class="flex items-center gap-2.5">
            <div class="w-9 h-9 rounded-xl bg-primary-container/20 border border-primary-container/40 flex items-center justify-center text-primary">
              <KeyRound class="w-5 h-5 shrink-0" />
            </div>
            <div>
              <h3 class="text-sm font-semibold text-on-surface">Set New Password</h3>
              <p class="text-[11px] text-on-surface-variant">Choose a new Argon2id secured password</p>
            </div>
          </div>
          <button
            type="button"
            @click="closeResetPasswordModal"
            title="Close modal"
            aria-label="Close modal"
            class="text-outline hover:text-on-surface p-1 cursor-pointer"
          >
            <X class="w-5 h-5 shrink-0" />
          </button>
        </div>

        <!-- Inline Error Banner for Reset Password -->
        <div
          v-if="resetError"
          id="reset-error-banner"
          class="p-2.5 rounded-xl bg-error-container/20 text-error text-xs flex items-center gap-2 border border-error/20"
        >
          <AlertCircle class="w-4 h-4 shrink-0 text-error" />
          <span id="reset-error-message" class="flex-1">{{ resetError }}</span>
        </div>

        <form @submit.prevent="handleResetPasswordSubmit" class="space-y-3.5">
          <input type="hidden" id="reset-token-input" :value="resetToken" />
          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5" for="reset-new-password">New Password</label>
            <div class="relative flex items-center">
              <Lock class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
              <input
                id="reset-new-password"
                v-model="resetNewPassword"
                :type="isResetPasswordVisible ? 'text' : 'password'"
                required
                placeholder="••••••••••••"
                class="w-full bg-surface-container text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-10 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container font-mono"
              />
              <button
                type="button"
                @click="isResetPasswordVisible = !isResetPasswordVisible"
                :title="isResetPasswordVisible ? 'Hide password' : 'Show password'"
                :aria-label="isResetPasswordVisible ? 'Hide password' : 'Show password'"
                class="absolute right-2.5 text-outline hover:text-on-surface p-1 flex items-center justify-center cursor-pointer"
              >
                <EyeOff v-if="isResetPasswordVisible" id="reset-eye-icon" class="w-4 h-4 shrink-0" />
                <Eye v-else id="reset-eye-icon" class="w-4 h-4 shrink-0" />
              </button>
            </div>

            <!-- Password Strength Feedback inside Reset Modal -->
            <div class="mt-2 space-y-1.5" id="reset-password-feedback">
              <div class="w-full bg-surface-container-high h-1 rounded-full overflow-hidden flex">
                <div
                  id="reset-strength-bar"
                  :style="{ width: resetPasswordStrength.widthPercent }"
                  :class="resetPasswordStrength.barColorClass"
                  class="h-full transition-all duration-300"
                ></div>
              </div>
              <div class="flex items-center justify-between text-[10px] text-outline px-0.5">
                <span
                  id="reset-req-length"
                  :class="resetPasswordStrength.hasLength ? 'text-primary' : 'text-outline'"
                  class="flex items-center gap-1 transition-colors duration-200"
                >
                  <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> 8+ chars
                </span>
                <span
                  id="reset-req-symbol"
                  :class="resetPasswordStrength.hasSymbol ? 'text-primary' : 'text-outline'"
                  class="flex items-center gap-1 transition-colors duration-200"
                >
                  <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> 1+ num/symbol
                </span>
                <span
                  id="reset-req-case"
                  :class="resetPasswordStrength.hasMixedCase ? 'text-primary' : 'text-outline'"
                  class="flex items-center gap-1 transition-colors duration-200"
                >
                  <CheckCircle2 class="w-3.5 h-3.5 shrink-0" /> Mixed case
                </span>
              </div>
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-on-surface mb-1.5" for="reset-confirm-password">Confirm Password</label>
            <div class="relative flex items-center">
              <Lock class="w-4 h-4 absolute left-3 text-outline pointer-events-none" />
              <input
                id="reset-confirm-password"
                v-model="resetConfirmPassword"
                :type="isResetConfirmVisible ? 'text' : 'password'"
                required
                placeholder="••••••••••••"
                class="w-full bg-surface-container text-on-surface placeholder:text-outline text-xs rounded-xl pl-9 pr-10 py-2.5 focus:outline-none focus:ring-2 focus:ring-primary-container font-mono"
              />
              <button
                type="button"
                @click="isResetConfirmVisible = !isResetConfirmVisible"
                :title="isResetConfirmVisible ? 'Hide confirm password' : 'Show confirm password'"
                :aria-label="isResetConfirmVisible ? 'Hide confirm password' : 'Show confirm password'"
                class="absolute right-2.5 text-outline hover:text-on-surface p-1 flex items-center justify-center cursor-pointer"
              >
                <EyeOff v-if="isResetConfirmVisible" id="reset-confirm-eye-icon" class="w-4 h-4 shrink-0" />
                <Eye v-else id="reset-confirm-eye-icon" class="w-4 h-4 shrink-0" />
              </button>
            </div>
          </div>

          <div class="flex gap-2 pt-2">
            <button
              type="button"
              @click="closeResetPasswordModal"
              class="flex-1 py-2 px-3 rounded-xl bg-surface-container-high hover:bg-surface-container-highest text-xs font-medium text-on-surface transition-all"
            >
              Cancel
            </button>
            <button
              id="reset-submit-btn"
              type="submit"
              :disabled="isResetLoading"
              class="flex-1 py-2 px-3 rounded-xl bg-primary-container hover:bg-primary text-on-primary-container text-xs font-semibold flex items-center justify-center gap-1.5 shadow-md transition-all disabled:opacity-50"
            >
              <span>Update Password</span>
              <Check class="w-4 h-4 shrink-0" />
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- 3. Terms of Service Modal -->
    <div
      v-if="showTermsModal"
      id="terms-modal"
      class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
    >
      <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-lg w-full shadow-2xl flex flex-col max-h-[85vh]">
        <div class="flex items-center justify-between pb-3 border-b border-outline-variant/20">
          <div>
            <h3 class="text-sm font-bold text-on-surface">{{ TERMS_OF_SERVICE.title }}</h3>
            <p class="text-[11px] text-on-surface-variant">{{ TERMS_OF_SERVICE.subtitle }}</p>
          </div>
          <button
            type="button"
            @click="showTermsModal = false"
            title="Close Terms of Service"
            aria-label="Close Terms of Service"
            class="text-outline hover:text-on-surface p-1 cursor-pointer"
          >
            <X class="w-5 h-5 shrink-0" />
          </button>
        </div>
        <div class="overflow-y-auto py-4 space-y-4 text-xs text-on-surface-variant pr-2 leading-relaxed">
          <div v-for="sec in TERMS_OF_SERVICE.sections" :key="sec.title">
            <h4 class="font-semibold text-on-surface mb-1">{{ sec.title }}</h4>
            <p>{{ sec.content }}</p>
          </div>
        </div>
        <div class="pt-3 border-t border-outline-variant/20 flex justify-end">
          <button
            @click="showTermsModal = false"
            class="py-2 px-4 rounded-xl bg-primary-container text-on-primary-container text-xs font-semibold hover:bg-primary transition-all"
          >
            I Understand & Agree
          </button>
        </div>
      </div>
    </div>

    <!-- 4. Privacy Policy Modal -->
    <div
      v-if="showPrivacyModal"
      id="privacy-modal"
      class="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
    >
      <div class="bg-surface-container-low border border-outline-variant/30 rounded-2xl p-6 max-w-lg w-full shadow-2xl flex flex-col max-h-[85vh]">
        <div class="flex items-center justify-between pb-3 border-b border-outline-variant/20">
          <div>
            <h3 class="text-sm font-bold text-on-surface">{{ PRIVACY_POLICY.title }}</h3>
            <p class="text-[11px] text-on-surface-variant">{{ PRIVACY_POLICY.subtitle }}</p>
          </div>
          <button
            type="button"
            @click="showPrivacyModal = false"
            title="Close Privacy Policy"
            aria-label="Close Privacy Policy"
            class="text-outline hover:text-on-surface p-1 cursor-pointer"
          >
            <X class="w-5 h-5 shrink-0" />
          </button>
        </div>
        <div class="overflow-y-auto py-4 space-y-4 text-xs text-on-surface-variant pr-2 leading-relaxed">
          <div v-for="sec in PRIVACY_POLICY.sections" :key="sec.title">
            <h4 class="font-semibold text-on-surface mb-1">{{ sec.title }}</h4>
            <p>{{ sec.content }}</p>
          </div>
        </div>
        <div class="pt-3 border-t border-outline-variant/20 flex justify-end">
          <button
            @click="showPrivacyModal = false"
            class="py-2 px-4 rounded-xl bg-primary-container text-on-primary-container text-xs font-semibold hover:bg-primary transition-all"
          >
            Got It
          </button>
        </div>
      </div>
    </div>
  </main>
  </AuthLayout>
</template>
