<script setup lang="ts" generic="T extends string | number">
import {
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectItemText,
  SelectPortal,
  SelectRoot,
  SelectScrollDownButton,
  SelectScrollUpButton,
  SelectTrigger,
  SelectValue,
  SelectViewport,
} from 'reka-ui';
import { computed, useId } from 'vue';

const props = defineProps<{
  label: string;
  options: { value: T; label: string }[];
  placeholder?: string;
  disabled?: boolean;
}>();

const model = defineModel<T>({ required: true });
const id = useId();

// Reka UI считает пустую строку "" отсутствием выбора; используем маркер для пустого значения ("Все").
const EMPTY_SENTINEL = '__UI_SELECT_EMPTY__';
const toReka = (v: T): string => {
  const s = String(v);
  return s === '' ? EMPTY_SENTINEL : s;
};
const byReka = computed(() => new Map(props.options.map((o) => [toReka(o.value), o.value])));
const stringModel = computed({
  get: () => toReka(model.value),
  set: (s: string) => {
    const v = byReka.value.get(s);
    if (v !== undefined) model.value = v;
  },
});
</script>

<template>
  <div class="ui-select">
    <label class="ui-select__label" :for="id">{{ label }}</label>
    <SelectRoot v-model="stringModel" :disabled="disabled">
      <SelectTrigger :id="id" class="ui-select__trigger">
        <SelectValue class="ui-select__value" :placeholder="placeholder ?? ''" />
        <svg viewBox="0 0 16 16" aria-hidden="true" class="ui-select__chevron">
          <path d="M4 6l4 4 4-4" />
        </svg>
      </SelectTrigger>
      <SelectPortal>
        <SelectContent
          class="ui-select__content"
          position="popper"
          side="bottom"
          :side-offset="4"
          :collision-padding="12"
          :body-lock="false"
        >
          <SelectScrollUpButton class="ui-select__scroll-btn" aria-hidden="true">
            <svg viewBox="0 0 16 16">
              <path d="M4 10l4-4 4 4" />
            </svg>
          </SelectScrollUpButton>
          <SelectViewport class="ui-select__viewport">
            <SelectItem
              v-for="o in options"
              :key="toReka(o.value)"
              :value="toReka(o.value)"
              class="ui-select__item"
            >
              <SelectItemText>{{ o.label }}</SelectItemText>
              <SelectItemIndicator class="ui-select__check">
                <svg viewBox="0 0 16 16" aria-hidden="true">
                  <path d="M3.5 8.5l2.8 2.8L12.5 5" />
                </svg>
              </SelectItemIndicator>
            </SelectItem>
          </SelectViewport>
          <SelectScrollDownButton class="ui-select__scroll-btn" aria-hidden="true">
            <svg viewBox="0 0 16 16">
              <path d="M4 6l4 4 4-4" />
            </svg>
          </SelectScrollDownButton>
        </SelectContent>
      </SelectPortal>
    </SelectRoot>
  </div>
</template>

<style scoped>
.ui-select {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.ui-select__label {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-700);
}

.ui-select__trigger {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  width: 100%;
  min-width: 0;
  height: 36px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
  text-align: left;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.ui-select__value {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-select__trigger[data-placeholder] {
  color: var(--color-ink-400);
}

.ui-select__trigger:focus-visible {
  border-color: var(--color-green-600);
  outline: none;
  box-shadow: var(--shadow-focus);
}

.ui-select__chevron {
  flex: none;
  width: 14px;
  height: 14px;
  fill: none;
  stroke: var(--color-ink-400);
  stroke-width: 1.8;
}
</style>

<style>
.ui-select__content {
  z-index: 100;
  display: flex;
  flex-direction: column;
  min-width: var(--reka-select-trigger-width);
  max-width: min(calc(100vw - var(--space-6)), 420px);
  max-height: min(260px, var(--reka-select-content-available-height, 260px));
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-md);
}

.ui-select__scroll-btn {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  height: 24px;
  color: var(--color-ink-500);
  cursor: pointer;
  background: var(--color-surface-default);
}

.ui-select__scroll-btn svg {
  width: 14px;
  height: 14px;
  fill: none;
  stroke: currentcolor;
  stroke-width: 1.8;
}

.ui-select__viewport {
  flex: 1 1 auto;
  min-height: 0;
  padding: var(--space-1);
  overflow-y: auto;
  overscroll-behavior: contain;
}

.ui-select__item {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
  text-align: left;
  cursor: pointer;
  border-radius: var(--radius-sm);
  outline: none;
}

.ui-select__item[data-highlighted] {
  background: var(--color-green-50);
}

.ui-select__check {
  flex: none;
}

.ui-select__check svg {
  width: 12px;
  height: 12px;
  fill: none;
  stroke: var(--color-green-700);
  stroke-width: 2.2;
}
</style>
