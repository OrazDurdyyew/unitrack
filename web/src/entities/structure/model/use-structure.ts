import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createAcademicYear,
  createDormitory,
  createFaculty,
  createStudyGroup,
  deleteAcademicCalendarDay,
  deleteAcademicYear,
  deleteDormitory,
  getAcademicCalendar,
  getStudyGroup,
  listAcademicYears,
  listDormitories,
  listFaculties,
  listStudyGroupNameHistory,
  listStudyGroups,
  previewRolloverAcademicYear,
  rolloverAcademicYear,
  transferDormitoryStudents,
  updateAcademicYear,
  updateDormitory,
  updateFaculty,
  updateStudyGroup,
  upsertAcademicCalendarDay,
  type CreateAcademicYearRequest,
  type CreateDormitoryRequest,
  type CreateFacultyRequest,
  type CreateStudyGroupRequest,
  type RolloverAcademicYearRequest,
  type RolloverPreviewRequest,
  type TransferDormitoryStudentsRequest,
  type UpdateAcademicYearRequest,
  type UpdateDormitoryRequest,
  type UpdateFacultyRequest,
  type UpdateStudyGroupRequest,
  type UpsertAcademicCalendarDayRequest,
} from '../api/structure';

export const structureKeys = {
  faculties: ['structure', 'faculties'] as const,
  groups: (facultyId?: string, q?: string) =>
    ['structure', 'groups', facultyId ?? '', q ?? ''] as const,
};

export function useFacultiesQuery() {
  return useQuery({
    queryKey: structureKeys.faculties,
    queryFn: listFaculties,
  });
}

export function useCreateFacultyMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateFacultyRequest) => createFaculty(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: structureKeys.faculties });
    },
  });
}

export function useUpdateFacultyMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateFacultyRequest }) =>
      updateFaculty(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: structureKeys.faculties });
    },
  });
}

export function useStudyGroupsQuery(
  facultyId?: MaybeRefOrGetter<string | undefined>,
  q?: MaybeRefOrGetter<string | undefined>,
) {
  return useQuery({
    queryKey: ['structure', 'groups', () => toValue(facultyId) ?? '', () => toValue(q) ?? ''],
    queryFn: () => {
      const fid = toValue(facultyId);
      const search = toValue(q);
      const params: { faculty_id?: string; q?: string } = {};
      if (fid) params.faculty_id = fid;
      if (search) params.q = search;
      return listStudyGroups(params);
    },
  });
}

export function useStudyGroupQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['structure', 'groups', 'detail', () => toValue(id)],
    queryFn: () => getStudyGroup(toValue(id)),
    enabled: () => Boolean(toValue(id)),
  });
}

export function useStudyGroupNameHistoryQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['structure', 'groups', 'name-history', () => toValue(id)],
    queryFn: () => listStudyGroupNameHistory(toValue(id)),
    enabled: () => Boolean(toValue(id)),
  });
}

export function useCreateStudyGroupMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateStudyGroupRequest) => createStudyGroup(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'groups'] });
    },
  });
}

export function useUpdateStudyGroupMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateStudyGroupRequest }) =>
      updateStudyGroup(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'groups'] });
    },
  });
}

export function useDormitoriesQuery() {
  return useQuery({
    queryKey: ['structure', 'dormitories'],
    queryFn: listDormitories,
  });
}

export function useCreateDormitoryMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateDormitoryRequest) => createDormitory(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'dormitories'] });
    },
  });
}

export function useUpdateDormitoryMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateDormitoryRequest }) =>
      updateDormitory(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'dormitories'] });
    },
  });
}

export function useDeleteDormitoryMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteDormitory(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'dormitories'] });
    },
  });
}

export function useTransferDormitoryStudentsMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: TransferDormitoryStudentsRequest }) =>
      transferDormitoryStudents(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'dormitories'] });
      void qc.invalidateQueries({ queryKey: ['students'] });
    },
  });
}

export function useAcademicYearsQuery() {
  return useQuery({
    queryKey: ['structure', 'academic-years'],
    queryFn: listAcademicYears,
  });
}

export function useCreateAcademicYearMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateAcademicYearRequest) => createAcademicYear(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure'] });
    },
  });
}

export function useUpdateAcademicYearMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAcademicYearRequest }) =>
      updateAcademicYear(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure'] });
    },
  });
}

export function useDeleteAcademicYearMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteAcademicYear(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure'] });
    },
  });
}

export function usePreviewRolloverMutation() {
  return useMutation({
    mutationFn: (body: RolloverPreviewRequest) => previewRolloverAcademicYear(body),
  });
}

export function useRolloverAcademicYearMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: RolloverAcademicYearRequest) => rolloverAcademicYear(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure'] });
      void qc.invalidateQueries({ queryKey: ['students'] });
    },
  });
}

export function useAcademicCalendarQuery(
  from: MaybeRefOrGetter<string>,
  to: MaybeRefOrGetter<string>,
) {
  return useQuery({
    queryKey: ['structure', 'calendar', () => toValue(from), () => toValue(to)],
    queryFn: () => getAcademicCalendar(toValue(from), toValue(to)),
  });
}

export function useUpsertCalendarDayMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: UpsertAcademicCalendarDayRequest) => upsertAcademicCalendarDay(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'calendar'] });
      void qc.invalidateQueries({ queryKey: ['analytics'] });
    },
  });
}

export function useDeleteCalendarDayMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (date: string) => deleteAcademicCalendarDay(date),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['structure', 'calendar'] });
      void qc.invalidateQueries({ queryKey: ['analytics'] });
    },
  });
}
