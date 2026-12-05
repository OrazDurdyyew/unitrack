<script setup lang="ts">
defineProps<{ title: string; subtitle?: string }>();
</script>

<template>
  <header class="ui-page-header">
    <div class="ui-page-header__text">
      <h1 class="ui-page-header__title">{{ title }}</h1>
      <p v-if="subtitle" class="ui-page-header__subtitle">{{ subtitle }}</p>
    </div>
    <div v-if="$slots.actions" class="ui-page-header__actions"><slot name="actions" /></div>
  </header>
</template>

<style scoped>
.ui-page-header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-4);
  align-items: flex-end;
  justify-content: space-between;
  margin-bottom: var(--space-5);
}

.ui-page-header__text {
  min-width: 0;
}

.ui-page-header__title {
  font-size: var(--font-size-2xl);
  font-weight: 600;
  color: var(--color-ink-900);
  letter-spacing: -0.015em;
  overflow-wrap: anywhere;
}

.ui-page-header__subtitle {
  margin-top: var(--space-1);
  font-size: var(--font-size-md);
  color: var(--color-ink-500);
}

.ui-page-header__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

@media (width <= 640px) {
  .ui-page-header {
    gap: var(--space-3);
    margin-bottom: var(--space-4);
  }

  .ui-page-header__title {
    font-size: var(--font-size-xl);
  }
}
</style>
