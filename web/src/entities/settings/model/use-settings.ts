import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createCustomField,
  createReportType,
  getInstitutionSettings,
  listCustomFields,
  listManageReportTypes,
  listRolePermissions,
  updateCustomField,
  updateInstitutionSettings,
  updateReportType,
  updateRolePermissions,
  type CreateCustomFieldRequest,
  type CreateReportTypePayload,
  type CustomFieldEntityType,
  type UpdateCustomFieldRequest,
  type UpdateInstitutionRequest,
  type UpdateReportTypePayload,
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
