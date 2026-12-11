<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query';
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useStudyGroupsQuery } from '@/entities/structure';
import { downloadBinary, postFormData, type components } from '@/shared/api';
import { todayAshgabatISO } from '@/shared/lib/date';
import { buildCSV, downloadCSV } from '@/shared/lib/export';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

type ImportKind = 'students' | 'groups' | 'users';
type ImportedUserCredential = components['schemas']['ImportedUserCredential'];
type ImportApplyResponse = components['schemas']['ImportApplyResponse'];
type PreviewResponse = components['schemas']['ImportPreviewResponse'];

const props = withDefaults(
  defineProps<{
    kind?: ImportKind;
    defaultGroupId?: string | undefined;
    defaultGroupName?: string | undefined;
    defaultDormitoryId?: string | undefined;
    defaultDormitoryName?: string | undefined;
  }>(),
  { kind: 'students' },
);

const emit = defineEmits<{
  applied: [summary: { createdCount: number; updatedCount: number; skippedCount: number }];
}>();

const open = defineModel<boolean>('open', { required: true });

const i18n = useI18n();
const { t } = i18n;
const { localizeImportError, localizeImportField } = useLocalizer();
const qc = useQueryClient();

function roleLabel(role: string): string {
  return i18n.te(`roles.${role}`) ? t(`roles.${role}`) : role;
}

const filesInputRef = ref<HTMLInputElement | null>(null);
const folderInputRef = ref<HTMLInputElement | null>(null);
const selectedFiles = ref<File[]>([]);
const ignoredCount = ref(0);
const selectedGroupId = ref('');
const defaultRoom = ref('');
const preview = ref<PreviewResponse | null>(null);
const credentials = ref<ImportedUserCredential[]>([]);
const loading = ref(false);
const errorMsg = ref('');

const groupsQuery = useStudyGroupsQuery();
const groupOptions = computed(() => [
  { value: '', label: t('pages.students.importTargetGroupAuto') },
  ...(groupsQuery.data.value ?? []).map((g) => ({ value: g.id, label: g.name })),
]);

watch([selectedGroupId, defaultRoom], () => {
  preview.value = null;
});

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
    selectedFiles.value = [];
    ignoredCount.value = 0;
    selectedGroupId.value = '';
    defaultRoom.value = '';
    preview.value = null;
    credentials.value = [];
    errorMsg.value = '';
  }
});

function isSupportedImportFile(file: File): boolean {
  const name = file.name.trim();
  if (
    !name ||
    name.startsWith('~$') ||
    name.startsWith('.') ||
    name.toLowerCase() === 'thumbs.db'
  ) {
    return false;
  }
  const lower = name.toLowerCase();
  if (props.kind === 'students') {
    return lower.endsWith('.xlsx') || lower.endsWith('.docx') || lower.endsWith('.csv');
  }
  return lower.endsWith('.xlsx') || lower.endsWith('.csv');
}

function fileDisplayPath(file: File): string {
  const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath;
  return rel && rel.length > 0 ? rel : file.name;
}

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

function onFilesChange(ev: Event): void {
  const input = ev.target as HTMLInputElement;
  const raw = Array.from(input.files ?? []);
  const valid = raw.filter(isSupportedImportFile);
  selectedFiles.value = valid;
  ignoredCount.value = raw.length - valid.length;
  preview.value = null;
  errorMsg.value =
    raw.length > 0 && valid.length === 0 ? t('pages.students.noSupportedFilesError') : '';
  try {
    input.value = '';
  } catch {
    // Повторный выбор того же пути в некоторых окружениях тестирования не перезаписывается.
  }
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
      roleLabel(c.role),
      c.faculty_code ?? '',
      c.temporary_password,
    ]),
  );
  const stamp = todayAshgabatISO();
  downloadCSV(`unitrack-users-credentials-${stamp}.csv`, csv);
}

async function callImport(step: 'preview' | 'apply'): Promise<void> {
  if (selectedFiles.value.length === 0) return;
  loading.value = true;
  errorMsg.value = '';
  try {
    const fd = new FormData();
    for (const f of selectedFiles.value) {
      fd.append('file', f);
      fd.append('file_path', fileDisplayPath(f));
    }
    if (props.kind === 'students') {
      const effectiveGroupId = props.defaultGroupId?.length
        ? props.defaultGroupId
        : selectedGroupId.value;
      if (effectiveGroupId) {
        fd.append('group_id', effectiveGroupId);
      }
      if (props.defaultDormitoryId) {
        fd.append('dormitory_id', props.defaultDormitoryId);
      }
      const trimmedRoom = defaultRoom.value.trim();
      if (props.defaultDormitoryId && trimmedRoom) {
        fd.append('default_room', trimmedRoom);
      }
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

    emit('applied', {
      createdCount: applyRes.created_count,
      updatedCount: applyRes.updated_count ?? 0,
      skippedCount: applyRes.skipped_count,
    });

    selectedFiles.value = [];
    ignoredCount.value = 0;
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
  <UiDialog
    v-model:open="open"
    :title="dialogTitle"
    :wide="credentials.length > 0 || props.kind === 'students'"
  >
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
              <td class="import-form__creds-td">{{ roleLabel(cred.role) }}</td>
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
      <div
        v-if="props.kind === 'students' && props.defaultDormitoryName"
        class="import-form__target"
      >
        {{ t('pages.students.importIntoDormitoryHint', { dormitory: props.defaultDormitoryName }) }}
      </div>

      <UiSelect
        v-if="props.kind === 'students' && !props.defaultGroupId"
        v-model="selectedGroupId"
        :label="t('pages.students.importTargetGroupLabel')"
        :options="groupOptions"
      />

      <UiTextField
        v-if="props.kind === 'students' && props.defaultDormitoryId"
        v-model="defaultRoom"
        :label="t('pages.students.defaultRoomLabel')"
        :placeholder="t('pages.students.defaultRoomPlaceholder')"
      />

      <UiButton variant="ghost" size="sm" @click="onDownloadTemplate">
        {{ t('pages.students.downloadTemplateXlsx') }}
      </UiButton>

      <div v-if="props.kind === 'students'" class="import-form__pickers">
        <div class="import-form__picker-buttons">
          <UiButton variant="ghost" size="sm" @click="filesInputRef?.click()">
            {{ t('pages.students.selectFilesButton') }}
          </UiButton>
          <UiButton variant="ghost" size="sm" @click="folderInputRef?.click()">
            {{ t('pages.students.selectFolderButton') }}
          </UiButton>
        </div>

        <input
          ref="filesInputRef"
          type="file"
          class="import-form__hidden-input"
          multiple
          :accept="fileAccept"
          @change="onFilesChange"
        />
        <input
          ref="folderInputRef"
          type="file"
          class="import-form__hidden-input"
          webkitdirectory
          multiple
          @change="onFilesChange"
        />

        <div v-if="selectedFiles.length > 0" class="import-form__files-box">
          <p class="import-form__files-count">
            {{ t('pages.students.selectedFilesCount', { count: selectedFiles.length }) }}
            <span v-if="ignoredCount > 0" class="import-form__ignored">
              {{ `(${t('pages.students.ignoredFilesHint', { count: ignoredCount })})` }}
            </span>
          </p>
          <ul class="import-form__files-list">
            <li
              v-for="(file, idx) in selectedFiles.slice(0, 6)"
              :key="`${file.name}-${idx}`"
              class="import-form__file-item"
            >
              {{ fileDisplayPath(file) }}
            </li>
            <li v-if="selectedFiles.length > 6" class="import-form__file-more">
              {{ t('pages.students.moreFilesCount', { count: selectedFiles.length - 6 }) }}
            </li>
          </ul>
        </div>
      </div>

      <label v-else class="import-form__label">
        <span>{{ t('pages.students.uploadExcelLabel') }}</span>
        <input type="file" :accept="fileAccept" @change="onFilesChange" />
      </label>

      <p v-if="props.kind === 'students'" class="import-form__hint">
        {{ t('pages.students.folderUniversalHint') }}
      </p>
      <p v-else-if="props.kind === 'users'" class="import-form__hint">
        {{ t('pages.users.importAutoPasswordHint') }}
      </p>

      <UiStatus v-if="errorMsg" tone="danger" :label="errorMsg" />

      <div v-if="preview" class="import-form__preview">
        <p class="import-form__stats">
          {{
            props.kind === 'students' && (preview.files_processed || preview.update_rows)
              ? t('pages.students.previewStatsWithUpdates', {
                  files: preview.files_processed ?? selectedFiles.length,
                  total: preview.total_rows,
                  valid: preview.valid_rows,
                  updates: preview.update_rows ?? 0,
                  errors: preview.errors.length,
                })
              : t('pages.students.previewStats', {
                  total: preview.total_rows,
                  valid: preview.valid_rows,
                  errors: preview.errors.length,
                })
          }}
        </p>
        <div v-if="preview.errors.length > 0" class="import-form__errors">
          <div
            v-for="(err, idx) in preview.errors.slice(0, 10)"
            :key="idx"
            class="import-form__err"
          >
            {{
              `#${String(err.row)} (${localizeImportField(err.field)}): ${localizeImportError(err.message)}`
            }}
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
          :disabled="selectedFiles.length === 0"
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

.import-form__pickers {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.import-form__picker-buttons {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.import-form__hidden-input {
  display: none;
}

.import-form__files-box {
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.import-form__files-count {
  margin: 0 0 var(--space-2);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-800);
}

.import-form__ignored {
  font-weight: 400;
  color: var(--color-ink-500);
}

.import-form__files-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: 0;
  margin: 0;
  list-style: none;
}

.import-form__file-item {
  overflow: hidden;
  text-overflow: ellipsis;
  font-family: var(--font-mono);
  font-size: var(--font-size-xs);
  color: var(--color-ink-700);
  white-space: nowrap;
}

.import-form__file-more {
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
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
