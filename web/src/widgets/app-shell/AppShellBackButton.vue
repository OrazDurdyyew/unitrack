<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

const props = defineProps<{
  targetLabel?: string;
  compact?: boolean;
}>();

const emit = defineEmits<{
  click: [];
}>();

const { t } = useI18n();

const ariaLabel = computed(() =>
  props.targetLabel ? t('common.backTo', { target: props.targetLabel }) : t('common.back'),
);
</script>

<template>
  <button
    type="button"
    class="app-back-btn"
    :class="{ 'app-back-btn--compact': compact }"
    :aria-label="ariaLabel"
    :title="ariaLabel"
    @click="emit('click')"
  >
    <svg
      class="app-back-btn__icon"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d="M12.5 5L7.5 10l5 5" />
    </svg>
    <span class="app-back-btn__label">{{ t('common.back') }}</span>
    <span v-if="!compact && targetLabel" class="app-back-btn__dot" aria-hidden="true" />
    <span v-if="!compact && targetLabel" class="app-back-btn__target">{{ targetLabel }}</span>
  </button>
</template>

<style scoped>
.app-back-btn {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
  max-width: 100%;
  min-height: 36px;
  padding: var(--space-1) var(--space-3);
  font-family: inherit;
  font-size: var(--font-size-md);
  font-weight: 500;
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-full);
  box-shadow: var(--shadow-sm);
  transition:
    color 0.14s ease,
    background-color 0.14s ease,
    border-color 0.14s ease,
    transform 0.14s ease;
}

.app-back-btn:hover {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.app-back-btn:active {
  transform: translateY(1px);
}

.app-back-btn:focus-visible {
  outline: none;
  border-color: var(--color-green-600);
  box-shadow: var(--shadow-focus);
}

.app-back-btn--compact {
  flex: none;
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-sm);
}

.app-back-btn__icon {
  flex: none;
  width: 16px;
  height: 16px;
}

.app-back-btn__label {
  flex: none;
}

.app-back-btn__dot {
  flex: none;
  width: 3px;
  height: 3px;
  background: var(--color-ink-400);
  border-radius: var(--radius-full);
}

.app-back-btn__target {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  font-weight: 400;
  color: var(--color-ink-500);
  white-space: nowrap;
}
</style>
