<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query';
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { downloadBinary, postFormData, type components } from '@/shared/api';
import { buildCSV, downloadCSV } from '@/shared/lib/export';
import { UiButton, UiDialog, UiStatus } from '@/shared/ui';

type ImportKind = 'students' | 'groups' | 'users';
type ImportedUserCredential = components['schemas']['ImportedUserCredential'];
type ImportApplyResponse = components['schemas']['ImportApplyResponse'];

interface ImportRowError {
  row: number;
  field: string;
  message: string;
}

interface PreviewResponse {
  total_rows: number;
  valid_rows: number;
  errors: ImportRowError[] | null;
}

const props = withDefaults(
  defineProps<{
    kind?: ImportKind;
    defaultGroupId?: string | undefined;
    defaultGroupName?: string | undefined;
  }>(),
  { kind: 'students' },
);

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const qc = useQueryClient();

const selectedFile = ref<File | null>(null);
const preview = ref<PreviewResponse | null>(null);
const credentials = ref<ImportedUserCredential[]>([]);
const loading = ref(false);
const errorMsg = ref('');

const dialogTitle = computed(() => {
  if (credentials.value.length > 0) return t('pages.users.importCredentialsTitle');
  if (props.kind === 'groups') return t('pages.groups.importTitle');
  if (props.kind === 'users') return t('pages.users.importTitle');
  return t('pages.students.importTitle');
});

const fileAccept = computed(() => {
  if (props.kind === 'students') {
    return '.xlsx,.docx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.openxmlformats-officedocument.wordprocessingml.document,text/csv';
  }
  return '.xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv';
});

watch(open, (isOpen) => {
  if (isOpen) {
    selectedFile.value = null;
    preview.value = null;
    credentials.value = [];
    errorMsg.value = '';
  }
});

async function onDownloadTemplate(): Promise<void> {
  errorMsg.value = '';
  try {
    await downloadBinary(
      `/imports/templates/${props.kind}`,
      `unitrack-${props.kind}-template.xlsx`,
    );
  } catch {
    errorMsg.value = t('common.loadError');
  }
}

function onFileChange(ev: Event): void {
  const input = ev.target as HTMLInputElement;
  selectedFile.value = input.files?.[0] ?? null;
  preview.value = null;
  errorMsg.value = '';
}

function onDownloadCredentialsCSV(): void {
  if (credentials.value.length === 0) return;
  const csv = buildCSV(
    [
      t('pages.users.colUsername'),
      t('pages.users.colName'),
      t('pages.users.colRole'),
      t('pages.users.facultyCodeCol'),
      t('pages.users.tempPasswordCol'),
    ],
    credentials.value.map((c) => [
      c.username,
      c.full_name,
      c.role,
      c.faculty_code ?? '',
      c.temporary_password,
    ]),
  );
  const stamp = new Date().toISOString().slice(0, 10);
  downloadCSV(`unitrack-users-credentials-${stamp}.csv`, csv);
}

async function callImport(step: 'preview' | 'apply'): Promise<void> {
  if (!selectedFile.value) return;
  loading.value = true;
  errorMsg.value = '';
  try {
    const fd = new FormData();
    fd.append('file', selectedFile.value);
    if (props.kind === 'students' && props.defaultGroupId) {
      fd.append('group_id', props.defaultGroupId);
    }
    if (step === 'preview') {
      preview.value = await postFormData<PreviewResponse>(`/imports/${props.kind}/preview`, fd);
      return;
    }

    const applyRes = await postFormData<ImportApplyResponse>(`/imports/${props.kind}/apply`, fd);
    if (props.kind === 'students') {
      await qc.invalidateQueries({ queryKey: ['students'] });
    } else if (props.kind === 'groups') {
      await qc.invalidateQueries({ queryKey: ['structure'] });
    } else {
      await qc.invalidateQueries({ queryKey: ['users'] });
    }
    selectedFile.value = null;
    preview.value = null;

    if (
      props.kind === 'users' &&
      applyRes.created_credentials &&
      applyRes.created_credentials.length > 0
    ) {
      credentials.value = applyRes.created_credentials;
      return;
    }
    open.value = false;
  } catch {
    errorMsg.value = t('common.loadError');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <UiDialog v-model:open="open" :title="dialogTitle" :wide="credentials.length > 0">
    <div v-if="credentials.length > 0" class="import-form">
      <UiStatus tone="wait" :label="t('pages.users.importCredentialsWarning')" />
      <div class="import-form__creds-wrap">
        <table class="import-form__creds-table">
          <thead>
            <tr>
              <th class="import-form__creds-th">{{ t('pages.users.colUsername') }}</th>
              <th class="import-form__creds-th">{{ t('pages.users.colName') }}</th>
              <th class="import-form__creds-th">{{ t('pages.users.colRole') }}</th>
              <th class="import-form__creds-th">{{ t('pages.users.facultyCodeCol') }}</th>
              <th class="import-form__creds-th">{{ t('pages.users.tempPasswordCol') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="cred in credentials" :key="cred.username" class="import-form__creds-row">
              <td class="import-form__creds-td import-form__creds-td--mono">{{ cred.username }}</td>
              <td class="import-form__creds-td">{{ cred.full_name }}</td>
              <td class="import-form__creds-td">{{ cred.role }}</td>
              <td class="import-form__creds-td">{{ cred.faculty_code || '—' }}</td>
              <td class="import-form__creds-td import-form__creds-td--mono">
                {{ cred.temporary_password }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else class="import-form">
      <div v-if="props.kind === 'students' && props.defaultGroupName" class="import-form__target">
        {{ t('pages.students.importIntoGroupHint', { group: props.defaultGroupName }) }}
      </div>

      <UiButton variant="ghost" size="sm" @click="onDownloadTemplate">
        {{ t('pages.students.downloadTemplateXlsx') }}
      </UiButton>

      <label class="import-form__label">
        <span>
          {{
            props.kind === 'students'
              ? t('pages.students.uploadExcelWordLabel')
              : t('pages.students.uploadExcelLabel')
          }}
        </span>
        <input type="file" :accept="fileAccept" @change="onFileChange" />
      </label>

      <p v-if="props.kind === 'students'" class="import-form__hint">
        {{ t('pages.students.wordFormatHint') }}
      </p>
      <p v-else-if="props.kind === 'users'" class="import-form__hint">
        {{ t('pages.users.importAutoPasswordHint') }}
      </p>

      <UiStatus v-if="errorMsg" tone="danger" :label="errorMsg" />

      <div v-if="preview" class="import-form__preview">
        <p class="import-form__stats">
          {{
            t('pages.students.previewStats', {
              total: preview.total_rows,
              valid: preview.valid_rows,
              errors: preview.errors?.length ?? 0,
            })
          }}
        </p>
        <div v-if="preview.errors && preview.errors.length > 0" class="import-form__errors">
          <div
            v-for="(err, idx) in preview.errors.slice(0, 10)"
            :key="idx"
            class="import-form__err"
          >
            #{{ err.row }} ({{ err.field }}): {{ err.message }}
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <template v-if="credentials.length > 0">
        <UiButton variant="ghost" @click="onDownloadCredentialsCSV">
          {{ t('pages.users.downloadCredentialsCsv') }}
        </UiButton>
        <UiButton @click="open = false">{{ t('ui.close') }}</UiButton>
      </template>
      <template v-else>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          v-if="!preview"
          :loading="loading"
          :disabled="!selectedFile"
          @click="callImport('preview')"
        >
          {{ t('pages.students.previewButton') }}
        </UiButton>
        <UiButton
          v-else
          :loading="loading"
          :disabled="preview.valid_rows === 0"
          @click="callImport('apply')"
        >
          {{ t('pages.students.applyButton', { count: preview.valid_rows }) }}
        </UiButton>
      </template>
    </template>
  </UiDialog>
</template>

<style scoped>
.import-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.import-form__target {
  padding: var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-radius: var(--radius-sm);
}

.import-form__label {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-700);
}

.import-form__hint {
  margin: 0;
  font-size: var(--font-size-xs);
  line-height: 1.5;
  color: var(--color-ink-500);
}

.import-form__preview {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-radius: var(--radius-sm);
}

.import-form__stats {
  margin: 0;
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-900);
}

.import-form__errors {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.import-form__err {
  font-size: var(--font-size-xs);
  color: var(--color-red-700);
}

.import-form__creds-wrap {
  max-height: 48vh;
  overflow: auto;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.import-form__creds-table {
  width: 100%;
  font-size: var(--font-size-sm);
  border-collapse: collapse;
}

.import-form__creds-th {
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.import-form__creds-td {
  padding: var(--space-2) var(--space-3);
  color: var(--color-ink-800);
  border-bottom: 1px solid var(--color-line-default);
}

.import-form__creds-row:last-child .import-form__creds-td {
  border-bottom: 0;
}

.import-form__creds-td--mono {
  font-family: var(--font-mono);
  font-weight: 600;
}
</style>
