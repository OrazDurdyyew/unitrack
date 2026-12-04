import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createAcademicYear,
  createDormitory,
  createFaculty,
  createStudyGroup,
  listAcademicYears,
  listDormitories,
  listFaculties,
  listStudyGroups,
  rolloverAcademicYear,
  updateFaculty,
  updateStudyGroup,
  type CreateAcademicYearRequest,
  type CreateDormitoryRequest,
  type CreateFacultyRequest,
  type CreateStudyGroupRequest,
  type RolloverAcademicYearRequest,
  type UpdateFacultyRequest,
  type UpdateStudyGroupRequest,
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
      void qc.invalidateQueries({ queryKey: ['structure', 'academic-years'] });
    },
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
