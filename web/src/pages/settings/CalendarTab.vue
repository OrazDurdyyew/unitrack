<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useAcademicCalendarQuery,
  useDeleteCalendarDayMutation,
  useUpsertCalendarDayMutation,
  type AcademicCalendarDay,
  type CalendarDayType,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import { todayAshgabatISO } from '@/shared/lib/date';
import {
  UiButton,
  UiCheckbox,
  UiDialog,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();

const currentMonth = ref(todayAshgabatISO().slice(0, 7));

const monthBounds = computed(() => {
  const [yStr, mStr] = currentMonth.value.split('-');
  const year = Number(yStr) || new Date().getFullYear();
  const month = Number(mStr) || 1;
  const lastDay = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const pad = (n: number) => String(n).padStart(2, '0');
  return {
    year,
    month,
    lastDay,
    from: `${String(year)}-${pad(month)}-01`,
    to: `${String(year)}-${pad(month)}-${pad(lastDay)}`,
  };
});

const calendarQuery = useAcademicCalendarQuery(
  () => monthBounds.value.from,
  () => monthBounds.value.to,
);
const upsertMut = useUpsertCalendarDayMutation();
const deleteMut = useDeleteCalendarDayMutation();

interface CalendarCell {
  date: string;
  day: number;
  weekday: number;
  isSunday: boolean;
  override: AcademicCalendarDay | null;
}

const overrideByDate = computed(() => {
  const map = new Map<string, AcademicCalendarDay>();
  for (const item of calendarQuery.data.value ?? []) {
    map.set(item.date, item);
  }
  return map;
});

const cells = computed<CalendarCell[]>(() => {
  const { year, month, lastDay } = monthBounds.value;
  const pad = (n: number) => String(n).padStart(2, '0');
  const out: CalendarCell[] = [];
  for (let d = 1; d <= lastDay; d++) {
    const dt = new Date(Date.UTC(year, month - 1, d));
    const wd = dt.getUTCDay();
    const iso = `${String(year)}-${pad(month)}-${pad(d)}`;
    out.push({
      date: iso,
      day: d,
      weekday: wd,
      isSunday: wd === 0,
      override: overrideByDate.value.get(iso) ?? null,
    });
  }
  return out;
});

function shiftMonth(delta: number): void {
  const { year, month } = monthBounds.value;
  const dt = new Date(Date.UTC(year, month - 1 + delta, 1));
  const y = dt.getUTCFullYear();
  const m = String(dt.getUTCMonth() + 1).padStart(2, '0');
  currentMonth.value = `${String(y)}-${m}`;
}

const dialogOpen = ref(false);
const editingDate = ref('');
const hasOverride = ref(false);
const dayType = ref<CalendarDayType>('holiday');
const isWorkingDay = ref(false);
const title = ref('');

const dayTypeOptions = computed<{ value: CalendarDayType; label: string }[]>(() => [
  { value: 'holiday', label: t('pages.settings.dayTypeHoliday') },
  { value: 'vacation', label: t('pages.settings.dayTypeVacation') },
  { value: 'session', label: t('pages.settings.dayTypeSession') },
  { value: 'working', label: t('pages.settings.dayTypeWorking') },
]);

function openDay(c: CalendarCell): void {
  if (!can('calendar:write')) return;
  editingDate.value = c.date;
  if (c.override) {
    hasOverride.value = true;
    dayType.value = c.override.day_type;
    isWorkingDay.value = c.override.is_working_day;
    title.value = c.override.title ?? '';
  } else {
    hasOverride.value = false;
    dayType.value = c.isSunday ? 'working' : 'holiday';
    isWorkingDay.value = c.isSunday;
    title.value = '';
  }
  dialogOpen.value = true;
}

function onSave(): void {
  upsertMut.mutate(
    {
      date: editingDate.value,
      day_type: dayType.value,
      is_working_day: isWorkingDay.value,
      title: title.value.trim() ? title.value.trim() : null,
    },
    {
      onSuccess: () => {
        dialogOpen.value = false;
      },
    },
  );
}

function onDelete(): void {
  deleteMut.mutate(editingDate.value, {
    onSuccess: () => {
      dialogOpen.value = false;
    },
  });
}

function cellTone(c: CalendarCell): 'holiday' | 'working' | 'session' {
  if (c.override) {
    if (!c.override.is_working_day) return 'holiday';
    if (c.override.day_type === 'session') return 'session';
    return 'working';
  }
  return c.isSunday ? 'holiday' : 'working';
}
</script>

<template>
  <section class="calendar-tab">
    <header class="calendar-tab__head">
      <div>
        <h2 class="calendar-tab__title">{{ t('pages.settings.tabCalendar') }}</h2>
        <p class="calendar-tab__desc">{{ t('pages.settings.calendarDesc') }}</p>
      </div>
      <div class="calendar-tab__nav">
        <UiButton size="sm" variant="ghost" @click="shiftMonth(-1)">
          {{ t('common.prevPage') }}
        </UiButton>
        <strong class="calendar-tab__month">{{ currentMonth }}</strong>
        <UiButton size="sm" variant="ghost" @click="shiftMonth(1)">
          {{ t('common.nextPage') }}
        </UiButton>
      </div>
    </header>

    <div v-if="calendarQuery.isPending.value" class="calendar-tab__state">
      <UiSpinner />
    </div>
    <div v-else-if="calendarQuery.isError.value" class="calendar-tab__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <div v-else class="calendar-tab__grid">
      <button
        v-for="c in cells"
        :key="c.date"
        type="button"
        class="calendar-tab__cell"
        :class="`calendar-tab__cell--${cellTone(c)}`"
        @click="openDay(c)"
      >
        <div class="calendar-tab__cell-top">
          <strong class="calendar-tab__day">{{ c.day }}</strong>
          <span v-if="c.override" class="calendar-tab__badge">
            {{ t(`pages.settings.dayTypeShort.${c.override.day_type}`) }}
          </span>
        </div>
        <span v-if="c.override?.title" class="calendar-tab__note">{{ c.override.title }}</span>
        <span v-else-if="c.isSunday && !c.override" class="calendar-tab__note">
          {{ t('pages.settings.sundayRest') }}
        </span>
      </button>
    </div>

    <UiDialog
      v-model:open="dialogOpen"
      :title="`${t('pages.settings.editDayTitle')}: ${editingDate}`"
    >
      <form class="calendar-tab__form" @submit.prevent="onSave">
        <UiSelect
          v-model="dayType"
          :label="t('pages.settings.dayTypeLabel')"
          :options="dayTypeOptions"
        />
        <UiCheckbox v-model="isWorkingDay" :label="t('pages.settings.isWorkingDayLabel')" />
        <UiTextField v-model="title" :label="t('pages.settings.dayTitleLabel')" />
      </form>
      <template #footer>
        <UiButton
          v-if="hasOverride"
          variant="danger"
          :loading="deleteMut.isPending.value"
          @click="onDelete"
        >
          {{ t('pages.settings.resetDayButton') }}
        </UiButton>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton :loading="upsertMut.isPending.value" @click="onSave">
          {{ t('common.save') }}
        </UiButton>
      </template>
    </UiDialog>
  </section>
</template>

<style scoped>
.calendar-tab {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding: var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.calendar-tab__head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
}

.calendar-tab__title {
  margin: 0;
  font-size: var(--font-size-lg);
  font-weight: 600;
  color: var(--color-ink-900);
}

.calendar-tab__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.calendar-tab__nav {
  display: flex;
  gap: var(--space-2);
  align-items: center;
}

.calendar-tab__month {
  min-width: 84px;
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
  text-align: center;
  font-variant-numeric: tabular-nums;
}

.calendar-tab__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.calendar-tab__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(122px, 1fr));
  gap: var(--space-2);
}

.calendar-tab__cell {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-height: 74px;
  padding: var(--space-2);
  text-align: left;
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.calendar-tab__cell--holiday {
  background: var(--color-red-50);
  border-color: var(--color-line-strong);
}

.calendar-tab__cell--session {
  background: var(--color-amber-50);
  border-color: var(--color-line-strong);
}

.calendar-tab__cell-top {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
}

.calendar-tab__day {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
  font-variant-numeric: tabular-nums;
}

.calendar-tab__badge {
  padding: 0 var(--space-1);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-radius: var(--radius-xs);
}

.calendar-tab__note {
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
  white-space: nowrap;
}

.calendar-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
