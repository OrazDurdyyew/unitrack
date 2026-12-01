<script setup lang="ts">
import { useQueryClient } from '@tanstack/vue-query';
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useSessionStore } from '@/entities/session';
import { env } from '@/shared/config';
import { downloadCSV } from '@/shared/lib/export';
import { UiButton, UiDialog, UiStatus } from '@/shared/ui';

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

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const session = useSessionStore();
const qc = useQueryClient();

const csvText = ref('');
const preview = ref<PreviewResponse | null>(null);
const loading = ref(false);
const errorMsg = ref('');

function onDownloadTemplate(): void {
  const sample =
    'full_name,student_card_number,group_name,phone\nAmanow Aman,2026-001,EK-101,+99365000001\n';
  downloadCSV('unitrack-students-template.csv', sample);
}

async function onFileChange(ev: Event): Promise<void> {
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  csvText.value = await file.text();
  preview.value = null;
  errorMsg.value = '';
}

async function callImport(step: 'preview' | 'apply'): Promise<void> {
  if (!csvText.value.trim()) return;
  loading.value = true;
  errorMsg.value = '';
  try {
    const res = await globalThis.fetch(`${env.apiBaseUrl}/imports/students/${step}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(session.accessToken ? { Authorization: `Bearer ${session.accessToken}` } : {}),
      },
      credentials: 'include',
      body: JSON.stringify({ csv: csvText.value }),
    });
    if (!res.ok) {
      errorMsg.value = t('common.loadError');
      return;
    }
    if (step === 'preview') {
      preview.value = (await res.json()) as PreviewResponse;
    } else {
      await qc.invalidateQueries({ queryKey: ['students'] });
      csvText.value = '';
      preview.value = null;
      open.value = false;
    }
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.students.importTitle')">
    <div class="import-form">
      <UiButton variant="ghost" size="sm" @click="onDownloadTemplate">
        {{ t('pages.students.downloadTemplate') }}
      </UiButton>

      <label class="import-form__label">
        <span>{{ t('pages.students.uploadCsvLabel') }}</span>
        <input type="file" accept=".csv,text/csv" @change="onFileChange" />
      </label>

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
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        v-if="!preview"
        :loading="loading"
        :disabled="!csvText.trim()"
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
  </UiDialog>
</template>

<style scoped>
.import-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.import-form__label {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-700);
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
</style>
