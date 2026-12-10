import { api, type components } from '@/shared/api';

export type Faculty = components['schemas']['Faculty'];
export type CreateFacultyRequest = components['schemas']['CreateFacultyRequest'];
export type UpdateFacultyRequest = components['schemas']['UpdateFacultyRequest'];
export type Dormitory = components['schemas']['Dormitory'];
export type CreateDormitoryRequest = components['schemas']['CreateDormitoryRequest'];
export type UpdateDormitoryRequest = components['schemas']['UpdateDormitoryRequest'];
export type TransferDormitoryStudentsRequest =
  components['schemas']['TransferDormitoryStudentsRequest'];
export type TransferDormitoryStudentsResponse =
  components['schemas']['TransferDormitoryStudentsResponse'];
export type AcademicYear = components['schemas']['AcademicYear'];
export type CreateAcademicYearRequest = components['schemas']['CreateAcademicYearRequest'];
export type UpdateAcademicYearRequest = components['schemas']['UpdateAcademicYearRequest'];
export type RolloverAction = components['schemas']['RolloverAction'];
export type RolloverActionOverride = components['schemas']['RolloverActionOverride'];
export type RolloverNameOverride = components['schemas']['RolloverNameOverride'];
export type RolloverPreviewRequest = components['schemas']['RolloverPreviewRequest'];
export type RolloverPreviewItem = components['schemas']['RolloverPreviewItem'];
export type RolloverPreviewResponse = components['schemas']['RolloverPreviewResponse'];
export type RolloverAcademicYearRequest = components['schemas']['RolloverAcademicYearRequest'];
export type RolloverAcademicYearResponse = components['schemas']['RolloverAcademicYearResponse'];
export type GroupNameHistoryEntry = components['schemas']['GroupNameHistoryEntry'];
export type AcademicCalendarDay = components['schemas']['AcademicCalendarDay'];
export type CalendarDayType = components['schemas']['CalendarDayType'];
export type UpsertAcademicCalendarDayRequest =
  components['schemas']['UpsertAcademicCalendarDayRequest'];
export type StudyGroup = components['schemas']['StudyGroup'];
export type StudyGroupStatus = components['schemas']['StudyGroupStatus'];
export type CreateStudyGroupRequest = components['schemas']['CreateStudyGroupRequest'];
export type UpdateStudyGroupRequest = components['schemas']['UpdateStudyGroupRequest'];
export type StudyShift = components['schemas']['StudyShift'];

export async function listFaculties(): Promise<Faculty[]> {
  const { data, response } = await api.GET('/faculties');
  if (data === undefined) {
    throw new Error(`faculties_load_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createFaculty(body: CreateFacultyRequest): Promise<Faculty> {
  const { data, response } = await api.POST('/faculties', { body });
  if (data === undefined) {
    throw new Error(`faculty_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateFaculty(id: string, body: UpdateFacultyRequest): Promise<Faculty> {
  const { data, response } = await api.PATCH('/faculties/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`faculty_update_failed:${String(response.status)}`);
  }
  return data;
}

const MAX_GROUP_PAGES = 50;

export async function listStudyGroups(params?: {
  faculty_id?: string;
  q?: string;
}): Promise<StudyGroup[]> {
  const out: StudyGroup[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < MAX_GROUP_PAGES; i++) {
    const query: { faculty_id?: string; q?: string; limit: number; cursor?: string } = {
      ...params,
      limit: 100,
    };
    if (cursor) query.cursor = cursor;
    const { data, response } = await api.GET('/study-groups', {
      params: { query },
    });
    if (data === undefined) {
      throw new Error(`groups_load_failed:${String(response.status)}`);
    }
    out.push(...data.items);
    if (!data.page.has_more || !data.page.next_cursor) break;
    cursor = data.page.next_cursor;
  }
  return out;
}

export async function getStudyGroup(id: string): Promise<StudyGroup> {
  const { data, response } = await api.GET('/study-groups/{id}', {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new Error(`group_load_failed:${String(response.status)}`);
  }
  return data;
}

export async function listStudyGroupNameHistory(id: string): Promise<GroupNameHistoryEntry[]> {
  const { data, response } = await api.GET('/study-groups/{id}/name-history', {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new Error(`group_name_history_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createStudyGroup(body: CreateStudyGroupRequest): Promise<StudyGroup> {
  const { data, response } = await api.POST('/study-groups', { body });
  if (data === undefined) {
    throw new Error(`group_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateStudyGroup(
  id: string,
  body: UpdateStudyGroupRequest,
): Promise<StudyGroup> {
  const { data, response } = await api.PATCH('/study-groups/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`group_update_failed:${String(response.status)}`);
  }
  return data;
}

export async function listDormitories(): Promise<Dormitory[]> {
  const { data, response } = await api.GET('/dormitories');
  if (data === undefined) throw new Error(`dormitories_load_failed:${String(response.status)}`);
  return data.items;
}

export async function createDormitory(body: CreateDormitoryRequest): Promise<Dormitory> {
  const { data, response } = await api.POST('/dormitories', { body });
  if (data === undefined) throw new Error(`dormitory_create_failed:${String(response.status)}`);
  return data;
}

export async function updateDormitory(
  id: string,
  body: UpdateDormitoryRequest,
): Promise<Dormitory> {
  const { data, response } = await api.PATCH('/dormitories/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) throw new Error(`dormitory_update_failed:${String(response.status)}`);
  return data;
}

export async function deleteDormitory(id: string): Promise<void> {
  const { response } = await api.DELETE('/dormitories/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) throw new Error(`dormitory_delete_failed:${String(response.status)}`);
}

export async function transferDormitoryStudents(
  id: string,
  body: TransferDormitoryStudentsRequest,
): Promise<TransferDormitoryStudentsResponse> {
  const { data, response } = await api.POST('/dormitories/{id}/transfer-students', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) throw new Error(`dormitory_transfer_failed:${String(response.status)}`);
  return data;
}

export async function listAcademicYears(): Promise<AcademicYear[]> {
  const { data, response } = await api.GET('/academic-years');
  if (data === undefined) throw new Error(`academic_years_load_failed:${String(response.status)}`);
  return data.items;
}

export async function createAcademicYear(body: CreateAcademicYearRequest): Promise<AcademicYear> {
  const { data, response } = await api.POST('/academic-years', { body });
  if (data === undefined) throw new Error(`academic_year_create_failed:${String(response.status)}`);
  return data;
}

export async function updateAcademicYear(
  id: string,
  body: UpdateAcademicYearRequest,
): Promise<AcademicYear> {
  const { data, response } = await api.PATCH('/academic-years/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) throw new Error(`academic_year_update_failed:${String(response.status)}`);
  return data;
}

export async function deleteAcademicYear(id: string): Promise<void> {
  const { response } = await api.DELETE('/academic-years/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) throw new Error(`academic_year_delete_failed:${String(response.status)}`);
}

export async function previewRolloverAcademicYear(
  body: RolloverPreviewRequest,
): Promise<RolloverPreviewResponse> {
  const { data, response } = await api.POST('/academic-years/rollover/preview', { body });
  if (data === undefined)
    throw new Error(`academic_year_rollover_preview_failed:${String(response.status)}`);
  return data;
}

export async function rolloverAcademicYear(
  body: RolloverAcademicYearRequest,
): Promise<RolloverAcademicYearResponse> {
  const { data, response } = await api.POST('/academic-years/rollover', { body });
  if (data === undefined)
    throw new Error(`academic_year_rollover_failed:${String(response.status)}`);
  return data;
}

export async function getAcademicCalendar(
  from: string,
  to: string,
): Promise<AcademicCalendarDay[]> {
  const { data, response } = await api.GET('/academic-calendar', {
    params: { query: { from, to } },
  });
  if (data === undefined) throw new Error(`calendar_load_failed:${String(response.status)}`);
  return data.items;
}

export async function upsertAcademicCalendarDay(
  body: UpsertAcademicCalendarDayRequest,
): Promise<AcademicCalendarDay> {
  const { data, response } = await api.POST('/academic-calendar/days', { body });
  if (data === undefined) throw new Error(`calendar_save_failed:${String(response.status)}`);
  return data;
}

export async function deleteAcademicCalendarDay(date: string): Promise<void> {
  const { response } = await api.DELETE('/academic-calendar/days/{date}', {
    params: { path: { date } },
  });
  if (!response.ok) throw new Error(`calendar_delete_failed:${String(response.status)}`);
}
