import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createCustomField,
  createReportType,
  createStudentRemovalReason,
  deleteCustomField,
  deleteInstitutionLogo,
  deleteReportType,
  deleteStudentRemovalReason,
  getInstitutionSettings,
  listCustomFields,
  listManageReportTypes,
  listRolePermissions,
  listStudentRemovalReasons,
  updateCustomField,
  updateInstitutionSettings,
  updateReportType,
  updateRolePermissions,
  updateStudentRemovalReason,
  uploadInstitutionLogo,
  type CreateCustomFieldRequest,
  type CreateReportTypePayload,
  type CreateStudentRemovalReasonRequest,
  type CustomFieldEntityType,
  type UpdateCustomFieldRequest,
  type UpdateInstitutionRequest,
  type UpdateReportTypePayload,
  type UpdateStudentRemovalReasonRequest,
} from '../api/settings';

export function useInstitutionSettingsQuery() {
  return useQuery({
    queryKey: ['settings', 'institution'],
    queryFn: getInstitutionSettings,
    staleTime: 60_000,
  });
}

export function useUpdateInstitutionMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: UpdateInstitutionRequest) => updateInstitutionSettings(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'institution'] });
    },
  });
}

export function useUploadInstitutionLogoMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => uploadInstitutionLogo(file),
    onSuccess: (data) => {
      qc.setQueryData(['settings', 'institution'], data);
      void qc.invalidateQueries({ queryKey: ['settings', 'institution'] });
    },
  });
}

export function useDeleteInstitutionLogoMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => deleteInstitutionLogo(),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'institution'] });
    },
  });
}

export function useCustomFieldsQuery(
  entityType?: MaybeRefOrGetter<CustomFieldEntityType | undefined>,
  includeInactive = true,
) {
  return useQuery({
    queryKey: ['settings', 'custom-fields', () => toValue(entityType) ?? '', includeInactive],
    queryFn: () => {
      const et = toValue(entityType);
      return listCustomFields(
        et
          ? { entity_type: et, include_inactive: includeInactive }
          : { include_inactive: includeInactive },
      );
    },
  });
}

export function useCreateCustomFieldMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateCustomFieldRequest) => createCustomField(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'custom-fields'] });
    },
  });
}

export function useUpdateCustomFieldMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateCustomFieldRequest }) =>
      updateCustomField(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'custom-fields'] });
    },
  });
}

export function useDeleteCustomFieldMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteCustomField(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'custom-fields'] });
    },
  });
}

export function useRolePermissionsQuery() {
  return useQuery({
    queryKey: ['settings', 'role-permissions'],
    queryFn: listRolePermissions,
  });
}

export function useUpdateRolePermissionsMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ role, permissions }: { role: string; permissions: string[] }) =>
      updateRolePermissions(role, permissions),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'role-permissions'] });
    },
  });
}

export function useManageReportTypesQuery(includeInactive = true) {
  return useQuery({
    queryKey: ['report-types', 'manage', includeInactive],
    queryFn: () => listManageReportTypes({ include_inactive: includeInactive }),
  });
}

export function useCreateReportTypeMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateReportTypePayload) => createReportType(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['report-types'] });
    },
  });
}

export function useUpdateReportTypeMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateReportTypePayload }) =>
      updateReportType(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['report-types'] });
    },
  });
}

export function useDeleteReportTypeMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteReportType(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['report-types'] });
    },
  });
}

export function useStudentRemovalReasonsQuery() {
  return useQuery({
    queryKey: ['settings', 'student-removal-reasons'],
    queryFn: listStudentRemovalReasons,
  });
}

export function useCreateStudentRemovalReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateStudentRemovalReasonRequest) => createStudentRemovalReason(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'student-removal-reasons'] });
    },
  });
}

export function useUpdateStudentRemovalReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateStudentRemovalReasonRequest }) =>
      updateStudentRemovalReason(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'student-removal-reasons'] });
    },
  });
}

export function useDeleteStudentRemovalReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteStudentRemovalReason(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['settings', 'student-removal-reasons'] });
    },
  });
}
