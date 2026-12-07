<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import { useBoardStore } from '@/stores/boardStore';
import { useAuthStore } from '@/stores/authStore';
import {
  useCookieConsentStore,
  COOKIE_CONSENT_STORAGE_KEY,
} from '@/stores/cookieConsentStore';
import CookieConsentModal from '@/components/CookieConsentModal.vue';
import ContactWidget from '@/components/ContactWidget.vue';

const router = useRouter();
const boardStore = useBoardStore();
const authStore = useAuthStore();
const cookieConsentStore = useCookieConsentStore();

async function handleStorageChange(e: StorageEvent): Promise<void> {
  if (e.key === null || e.key === COOKIE_CONSENT_STORAGE_KEY) {
    cookieConsentStore.hydrateFromStorage();
  }

  if (e.key !== null && e.key !== 'traceline_access_token') return;

  const token =
    typeof localStorage !== 'undefined' ? localStorage.getItem('traceline_access_token') : null;

  if (!token) {
    authStore.clearSession();
    if (router.currentRoute.value.meta?.requiresAuth !== false) {
      await router.replace('/auth');
    }
    return;
  }

  const authenticated = await authStore.ensureAuthenticated();
  if (authenticated && router.currentRoute.value.meta?.guestOnly === true) {
    await router.replace('/board');
  } else if (!authenticated && !authStore.isAuthenticated && router.currentRoute.value.meta?.requiresAuth !== false) {
    await router.replace('/auth');
  }
}

onMounted(() => {
  boardStore.setTheme(boardStore.currentTheme);
  const current = router.currentRoute.value;
  const isOAuthCallback =
    current.matched.length > 0
      ? current.path === '/auth' && current.query?.oauth_success === 'true'
      : typeof window !== 'undefined' &&
        window.location.pathname === '/auth' &&
        new URLSearchParams(window.location.search).get('oauth_success') === 'true';
  if (!isOAuthCallback) {
    authStore.ensureAuthenticated();
  }
  window.addEventListener('storage', handleStorageChange);
});

onUnmounted(() => {
  window.removeEventListener('storage', handleStorageChange);
});
</script>

<template>
  <div class="min-h-screen bg-surface text-on-surface">
    <router-view />
    <CookieConsentModal />
    <ContactWidget />
  </div>
</template>
