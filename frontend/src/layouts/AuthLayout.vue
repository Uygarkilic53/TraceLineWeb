<script setup lang="ts">
import ToastContainer from '@/components/ToastContainer.vue';
</script>

<template>
  <div class="bg-surface font-body text-on-surface antialiased min-h-screen relative flex flex-col justify-center items-center overflow-x-hidden">
    <ToastContainer />

    <!-- Ambient background glow elements -->
    <div class="absolute w-[520px] h-[520px] rounded-full bg-primary-container/10 blur-[130px] pointer-events-none -top-24 -left-20"></div>
    <div class="absolute w-[440px] h-[440px] rounded-full bg-secondary-container/15 blur-[120px] pointer-events-none -bottom-20 -right-16"></div>

    <slot />
  </div>
</template>
