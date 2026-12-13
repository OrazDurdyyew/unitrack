<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import { useCreateReportMutation } from '@/entities/report';
import { useInstitutionSettingsQuery, useManageReportTypesQuery } from '@/entities/settings';
import { useStudyGroupsQuery } from '@/entities/structure';
import { todayAshgabatISO } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeReportType, localizeServerError } = useLocalizer();
const router = useRouter();
const institution = useInstitutionSettingsQuery();
const manageReportTypes = useManageReportTypesQuery(false);
const groups = useStudyGroupsQuery();
const createMut = useCreateReportMutation();

const reportTypeId = ref('');
const groupId = ref('');
const reportDate = ref(todayAshgabatISO());
const title = ref('');

const activeGroups = computed(() =>
  (groups.data.value ?? []).filter((g) => g.status === 'active'),
);

const selectedGroup = computed(() => activeGroups.value.find((g) => g.id === groupId.value));

const availableTypes = computed(() => {
  const allowAdhoc = institution.data.value?.allow_adhoc_reports ?? true;
  const facId = selectedGroup.value?.faculty_id;
  return (manageReportTypes.data.value ?? []).filter((rt) => {
    if (!rt.is_active) return false;
    if (!allowAdhoc && !rt.expected_daily) return false;
    if (rt.faculty_id && facId && rt.faculty_id !== facId) return false;
    return true;
  });
});

const selectedType = computed(() =>
  availableTypes.value.find((rt) => rt.id === reportTypeId.value),
);
const requiresTitle = computed(() => Boolean(selectedType.value?.requires_title));

const existingReportId = computed(() => {
  const msg = createMut.error.value instanceof Error ? createMut.error.value.message : '';
  if (msg.startsWith('report_exists:')) {
    return msg.slice('report_exists:'.length).trim();
  }
  return '';
});

const validationErrorText = computed(() => {
  const msg = createMut.error.value instanceof Error ? createMut.error.value.message : '';
  if (msg.startsWith('report_validation:')) {
    return localizeServerError(msg.slice('report_validation:'.length).trim());
  }
  return '';
});

const typeOptions = computed(() =>
  availableTypes.value.map((rt) => ({
    value: rt.id,
    label: localizeReportType(rt.code || rt.name),
  })),
);
const groupOptions = computed(() =>
  activeGroups.value.map((g) => ({ value: g.id, label: g.name })),
);

watch(
  () => [open.value, availableTypes.value, activeGroups.value] as const,
  ([isOpen, types, grpList]) => {
    if (!isOpen) return;
    createMut.reset();
    if (!grpList.some((g) => g.id === groupId.value)) {
      groupId.value = grpList[0]?.id ?? '';
    }
    if (!types.some((rt) => rt.id === reportTypeId.value)) {
      reportTypeId.value = types[0]?.id ?? '';
    }
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!reportTypeId.value || !groupId.value || !reportDate.value) return;
  if (requiresTitle.value && !title.value.trim()) return;
  createMut.mutate(
    {
      report_type_id: reportTypeId.value,
      group_id: groupId.value,
      report_date: reportDate.value,
      title: requiresTitle.value ? title.value.trim() : null,
    },
    {
      onSuccess: (created) => {
        title.value = '';
        open.value = false;
        void router.push(`/reports/${created.report.id}`);
      },
    },
  );
}

function openExisting(): void {
  if (!existingReportId.value) return;
  const id = existingReportId.value;
  open.value = false;
  void router.push(`/reports/${id}`);
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.reports.createTitle')">
    <form class="create-report-form" @submit.prevent="onSubmit">
      <UiSelect
        v-model="reportTypeId"
        :label="t('pages.reports.typeLabel')"
        :options="typeOptions"
      />
      <UiSelect v-model="groupId" :label="t('pages.reports.groupLabel')" :options="groupOptions" />
      <UiTextField v-model="reportDate" :label="t('pages.reports.dateLabel')" />
      <UiTextField
        v-if="requiresTitle"
        v-model="title"
        :label="t('pages.reports.titleLabel')"
        :placeholder="t('pages.reports.titlePlaceholder')"
      />
      <div v-if="existingReportId" class="create-report-form__dup">
        <UiStatus tone="wait" :label="t('pages.reports.duplicateError')" />
        <UiButton size="sm" variant="ghost" @click="openExisting">
          {{ t('pages.reports.openExisting') }}
        </UiButton>
      </div>
      <UiStatus v-else-if="validationErrorText" tone="danger" :label="validationErrorText" />
      <UiStatus v-else-if="createMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="!reportTypeId || !groupId || (requiresTitle && !title.trim())"
        @click="onSubmit"
      >
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-report-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.create-report-form__dup {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
}
</style>
