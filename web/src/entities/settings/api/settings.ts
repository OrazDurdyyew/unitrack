import { api, postFormData, type components, type paths } from '@/shared/api';
import { env } from '@/shared/config';

export type DormitoryCheckMode = components['schemas']['DormitoryCheckMode'];
export type InstitutionSettings = components['schemas']['InstitutionSettings'];
export type UpdateInstitutionRequest = components['schemas']['UpdateInstitutionRequest'];
export type CustomFieldEntityType = components['schemas']['CustomFieldEntityType'];
export type CustomFieldType = components['schemas']['CustomFieldType'];
export type CustomField = components['schemas']['CustomField'];
export type CreateCustomFieldRequest = components['schemas']['CreateCustomFieldRequest'];
export type UpdateCustomFieldRequest = components['schemas']['UpdateCustomFieldRequest'];
export type RolePermissionsItem = components['schemas']['RolePermissionsItem'];
export type RolePermissionsResponse = components['schemas']['RolePermissionsResponse'];
export type ManageReportType = components['schemas']['ManageReportType'];
export type CreateReportTypePayload = components['schemas']['CreateReportTypeRequest'];
export type UpdateReportTypePayload = components['schemas']['UpdateReportTypeRequest'];
export type StudentRemovalReason = components['schemas']['StudentRemovalReason'];
export type CreateStudentRemovalReasonRequest =
  components['schemas']['CreateStudentRemovalReasonRequest'];
export type UpdateStudentRemovalReasonRequest =
  components['schemas']['UpdateStudentRemovalReasonRequest'];

type ListCustomFieldsQuery = NonNullable<
  paths['/settings/custom-fields']['get']['parameters']['query']
>;
type ListManageReportTypesQuery = NonNullable<
  paths['/report-types/manage']['get']['parameters']['query']
>;
type UserRole = components['schemas']['UserRole'];

export async function getInstitutionSettings(): Promise<InstitutionSettings> {
  const { data, response } = await api.GET('/settings/institution');
  if (data === undefined) {
    throw new Error(`institution_settings_load_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateInstitutionSettings(
  body: UpdateInstitutionRequest,
): Promise<InstitutionSettings> {
  const { data, response } = await api.PATCH('/settings/institution', { body });
  if (data === undefined) {
    throw new Error(`institution_settings_save_failed:${String(response.status)}`);
  }
  return data;
}

export function resolveInstitutionLogoUrl(logoUrl: string | null | undefined): string | null {
  if (!logoUrl) return null;
  if (logoUrl.startsWith('/api/v1/') && env.apiBaseUrl !== '/api/v1') {
    return `${env.apiBaseUrl.replace(/\/$/, '')}${logoUrl.slice('/api/v1'.length)}`;
  }
  return logoUrl;
}

export async function uploadInstitutionLogo(file: File): Promise<InstitutionSettings> {
  const fd = new FormData();
  fd.append('file', file);
  return postFormData<InstitutionSettings>('/settings/institution/logo', fd);
}

export async function deleteInstitutionLogo(): Promise<void> {
  const { response } = await api.DELETE('/settings/institution/logo');
  if (!response.ok) {
    throw new Error(`institution_logo_delete_failed:${String(response.status)}`);
  }
}

export async function listCustomFields(params?: {
  entity_type?: CustomFieldEntityType;
  include_inactive?: boolean;
}): Promise<CustomField[]> {
  const query: ListCustomFieldsQuery = {};
  if (params?.entity_type) query.entity_type = params.entity_type;
  if (params?.include_inactive !== undefined) query.include_inactive = params.include_inactive;
  const { data, response } = await api.GET('/settings/custom-fields', {
    params: Object.keys(query).length > 0 ? { query } : {},
  });
  if (data === undefined) {
    throw new Error(`custom_fields_load_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createCustomField(body: CreateCustomFieldRequest): Promise<CustomField> {
  const { data, response } = await api.POST('/settings/custom-fields', { body });
  if (data === undefined) {
    throw new Error(`custom_field_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateCustomField(
  id: string,
  body: UpdateCustomFieldRequest,
): Promise<CustomField> {
  const { data, response } = await api.PATCH('/settings/custom-fields/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`custom_field_update_failed:${String(response.status)}`);
  }
  return data;
}

export async function deleteCustomField(id: string): Promise<void> {
  const { response } = await api.DELETE('/settings/custom-fields/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) {
    throw new Error(`custom_field_delete_failed:${String(response.status)}`);
  }
}

export async function listRolePermissions(): Promise<RolePermissionsResponse> {
  const { data, response } = await api.GET('/settings/role-permissions');
  if (data === undefined) {
    throw new Error(`role_permissions_load_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateRolePermissions(
  role: string,
  permissions: string[],
): Promise<RolePermissionsItem> {
  const { data, response } = await api.PUT('/settings/role-permissions/{role}', {
    params: { path: { role: role as UserRole } },
    body: { permissions },
  });
  if (data === undefined) {
    throw new Error(`role_permissions_save_failed:${String(response.status)}`);
  }
  return data;
}

export async function listManageReportTypes(params?: {
  faculty_id?: string;
  include_inactive?: boolean;
}): Promise<ManageReportType[]> {
  const query: ListManageReportTypesQuery = {};
  if (params?.faculty_id) query.faculty_id = params.faculty_id;
  if (params?.include_inactive !== undefined) query.include_inactive = params.include_inactive;
  const { data, response } = await api.GET('/report-types/manage', {
    params: Object.keys(query).length > 0 ? { query } : {},
  });
  if (data === undefined) {
    throw new Error(`manage_report_types_load_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createReportType(body: CreateReportTypePayload): Promise<ManageReportType> {
  const { data, response } = await api.POST('/report-types', { body });
  if (data === undefined) {
    throw new Error(`report_type_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateReportType(
  id: string,
  body: UpdateReportTypePayload,
): Promise<ManageReportType> {
  const { data, response } = await api.PATCH('/report-types/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`report_type_update_failed:${String(response.status)}`);
  }
  return data;
}

export async function deleteReportType(id: string): Promise<void> {
  const { response } = await api.DELETE('/report-types/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) {
    throw new Error(`report_type_delete_failed:${String(response.status)}`);
  }
}

export async function listStudentRemovalReasons(): Promise<StudentRemovalReason[]> {
  const { data, response } = await api.GET('/settings/student-removal-reasons');
  if (data === undefined) {
    throw new Error(`removal_reasons_load_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createStudentRemovalReason(
  body: CreateStudentRemovalReasonRequest,
): Promise<StudentRemovalReason> {
  const { data, response } = await api.POST('/settings/student-removal-reasons', { body });
  if (data === undefined) {
    throw new Error(`removal_reason_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateStudentRemovalReason(
  id: string,
  body: UpdateStudentRemovalReasonRequest,
): Promise<StudentRemovalReason> {
  const { data, response } = await api.PATCH('/settings/student-removal-reasons/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`removal_reason_update_failed:${String(response.status)}`);
  }
  return data;
}

export async function deleteStudentRemovalReason(id: string): Promise<void> {
  const { response } = await api.DELETE('/settings/student-removal-reasons/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) {
    throw new Error(`removal_reason_delete_failed:${String(response.status)}`);
  }
}
