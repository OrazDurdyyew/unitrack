<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

import { type CustomFieldEntityType } from '../api/settings';
import { formatCustomFieldValue } from '../model/format-custom-field';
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
  return defs.map((def) => ({
    id: def.id,
    label: def.label,
    display: formatCustomFieldValue(def, vals[def.code], t('common.yes'), t('common.no')),
  }));
});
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
