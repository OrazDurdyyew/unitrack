<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { formatAshgabatDate } from '@/shared/lib/date';

import { type CustomField, type CustomFieldEntityType } from '../api/settings';
import { useCustomFieldsQuery } from '../model/use-settings';

const props = defineProps<{
  entityType: CustomFieldEntityType;
  values?: Record<string, unknown> | undefined;
}>();

const { t } = useI18n();
const fieldsQuery = useCustomFieldsQuery(props.entityType, false);

const entries = computed(() => {
  const vals = props.values ?? {};
  const defs = (fieldsQuery.data.value ?? []).filter((f) => f.is_active);
  return defs
    .map((def) => ({
      id: def.id,
      label: def.label,
      display: formatValue(def, vals[def.code]),
    }))
    .filter((item) => item.display !== '');
});

function formatValue(def: CustomField, raw: unknown): string {
  if (raw === undefined || raw === null) return '';
  if (def.field_type === 'boolean') {
    return typeof raw === 'boolean' && raw ? t('common.yes') : t('common.no');
  }
  if (def.field_type === 'date' && typeof raw === 'string' && raw.trim() !== '') {
    return formatAshgabatDate(raw);
  }
  if (typeof raw === 'string') return raw.trim();
  if (typeof raw === 'number' || typeof raw === 'boolean') return String(raw);
  return '';
}
</script>

<template>
  <div v-for="entry in entries" :key="entry.id" class="custom-field-item">
    <span class="custom-field-item__label">{{ entry.label }}</span>
    <strong class="custom-field-item__value">{{ entry.display }}</strong>
  </div>
</template>

<style scoped>
.custom-field-item {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.custom-field-item__label {
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.custom-field-item__value {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
}
</style>
