<script setup lang="ts">
import { computed, watch } from 'vue';

import { UiCheckbox, UiSelect, UiTextField } from '@/shared/ui';

import { type CustomField, type CustomFieldEntityType } from '../api/settings';
import { useCustomFieldsQuery } from '../model/use-settings';

const props = defineProps<{
  entityType: CustomFieldEntityType;
}>();

const model = defineModel<Record<string, unknown>>({ default: () => ({}) });

const fieldsQuery = useCustomFieldsQuery(props.entityType, false);
const fields = computed(() => (fieldsQuery.data.value ?? []).filter((f) => f.is_active));

watch(
  fields,
  (defs) => {
    const next = { ...model.value };
    let changed = false;
    for (const def of defs) {
      if (def.field_type === 'boolean' && next[def.code] === undefined) {
        next[def.code] = false;
        changed = true;
      }
    }
    if (changed) {
      model.value = next;
    }
  },
  { immediate: true },
);

function getString(code: string): string {
  const val = model.value[code];
  if (val === undefined || val === null) return '';
  if (typeof val === 'string' || typeof val === 'number') return String(val);
  return '';
}

function getBool(code: string): boolean {
  return Boolean(model.value[code]);
}

function setField(field: CustomField, raw: unknown): void {
  let valueToSet: unknown;
  let remove = false;
  if (field.field_type === 'number') {
    const s = typeof raw === 'string' ? raw.trim() : '';
    if (s === '') {
      remove = true;
    } else {
      const n = Number(s);
      valueToSet = Number.isNaN(n) ? s : n;
    }
  } else if (field.field_type === 'boolean') {
    valueToSet = Boolean(raw);
  } else {
    const s = typeof raw === 'string' ? raw : '';
    if (s === '') {
      remove = true;
    } else {
      valueToSet = s;
    }
  }
  const filtered = Object.entries(model.value).filter(([k]) => k !== field.code);
  model.value = remove
    ? Object.fromEntries(filtered)
    : { ...Object.fromEntries(filtered), [field.code]: valueToSet };
}

function selectOptions(field: CustomField): { value: string; label: string }[] {
  return [{ value: '', label: '—' }, ...field.options.map((o) => ({ value: o, label: o }))];
}
</script>

<template>
  <template v-for="field in fields" :key="field.id">
    <UiCheckbox
      v-if="field.field_type === 'boolean'"
      :model-value="getBool(field.code)"
      :label="field.is_required ? `${field.label} *` : field.label"
      @update:model-value="(val) => setField(field, val)"
    />
    <UiSelect
      v-else-if="field.field_type === 'select'"
      :model-value="getString(field.code)"
      :label="field.is_required ? `${field.label} *` : field.label"
      :options="selectOptions(field)"
      @update:model-value="(val) => setField(field, val)"
    />
    <UiTextField
      v-else
      :model-value="getString(field.code)"
      :type="
        field.field_type === 'number' ? 'number' : field.field_type === 'date' ? 'date' : 'text'
      "
      :label="field.is_required ? `${field.label} *` : field.label"
      @update:model-value="(val) => setField(field, val)"
    />
  </template>
</template>
