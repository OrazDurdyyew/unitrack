import { requestJson } from '@/shared/api';

export type DormitoryCheckMode = 'by_group' | 'by_room';

export interface InstitutionSettings {
  institution_name: string;
  institution_short_name: string;
  default_locale: 'tk' | 'ru';
  timezone: string;
  max_backdate_days: number;
  risk_absences_threshold: number;
  allow_adhoc_reports: boolean;
  dormitory_check_mode: DormitoryCheckMode;
  updated_at?: string;
}

export type UpdateInstitutionRequest = Partial<Omit<InstitutionSettings, 'updated_at'>>;

export type CustomFieldEntityType = 'student' | 'study_group';
export type CustomFieldType = 'text' | 'number' | 'date' | 'boolean' | 'select';

export interface CustomField {
  id: string;
  entity_type: CustomFieldEntityType;
  code: string;
  label: string;
  field_type: CustomFieldType;
  options: string[];
  is_required: boolean;
  sort_order: number;
  is_active: boolean;
}

export interface CreateCustomFieldRequest {
  entity_type: CustomFieldEntityType;
  code: string;
  label: string;
  field_type: CustomFieldType;
  options?: string[];
  is_required?: boolean;
  sort_order?: number;
}

export interface UpdateCustomFieldRequest {
  label?: string;
  options?: string[];
  is_required?: boolean;
  sort_order?: number;
  is_active?: boolean;
}

export interface RolePermissionsItem {
  role: string;
  permissions: string[];
  is_custom: boolean;
}

export interface RolePermissionsResponse {
  items: RolePermissionsItem[];
  all_permissions: string[];
}

export interface ManageReportType {
  id: string;
  code: string;
  name: string;
  faculty_id: string | null;
  by_shift: boolean;
  dormitory_only: boolean;
  requires_title: boolean;
  expected_daily: boolean;
  due_time: string | null;
  weekdays: number[];
  sort_order: number;
  allow_multiple_per_day: boolean;
  is_active: boolean;
}

export interface CreateReportTypePayload {
  code: string;
  name: string;
  faculty_id?: string | null;
  by_shift?: boolean;
  dormitory_only?: boolean;
  requires_title?: boolean;
  expected_daily?: boolean;
  due_time?: string | null;
  weekdays?: number[];
  sort_order?: number;
  allow_multiple_per_day?: boolean;
}

export interface UpdateReportTypePayload {
  name?: string;
  faculty_id?: string | null;
  by_shift?: boolean;
  dormitory_only?: boolean;
  requires_title?: boolean;
  expected_daily?: boolean;
  due_time?: string | null;
  weekdays?: number[];
  sort_order?: number;
  allow_multiple_per_day?: boolean;
  is_active?: boolean;
}

export function getInstitutionSettings(): Promise<InstitutionSettings> {
  return requestJson<InstitutionSettings>('/settings/institution');
}

export function updateInstitutionSettings(
  body: UpdateInstitutionRequest,
): Promise<InstitutionSettings> {
  return requestJson<InstitutionSettings>('/settings/institution', { method: 'PATCH', body });
}

export async function listCustomFields(params?: {
  entity_type?: CustomFieldEntityType;
  include_inactive?: boolean;
}): Promise<CustomField[]> {
  const qs = new URLSearchParams();
  if (params?.entity_type) qs.set('entity_type', params.entity_type);
  if (params?.include_inactive) qs.set('include_inactive', 'true');
  const suffix = qs.toString() ? `?${qs.toString()}` : '';
  const data = await requestJson<{ items: CustomField[] }>(`/settings/custom-fields${suffix}`);
  return data.items;
}

export function createCustomField(body: CreateCustomFieldRequest): Promise<CustomField> {
  return requestJson<CustomField>('/settings/custom-fields', { method: 'POST', body });
}

export function updateCustomField(
  id: string,
  body: UpdateCustomFieldRequest,
): Promise<CustomField> {
  return requestJson<CustomField>(`/settings/custom-fields/${id}`, { method: 'PATCH', body });
}

export function listRolePermissions(): Promise<RolePermissionsResponse> {
  return requestJson<RolePermissionsResponse>('/settings/role-permissions');
}

export function updateRolePermissions(
  role: string,
  permissions: string[],
): Promise<RolePermissionsItem> {
  return requestJson<RolePermissionsItem>(`/settings/role-permissions/${role}`, {
    method: 'PUT',
    body: { permissions },
  });
}

export async function listManageReportTypes(params?: {
  faculty_id?: string;
  include_inactive?: boolean;
}): Promise<ManageReportType[]> {
  const qs = new URLSearchParams();
  if (params?.faculty_id) qs.set('faculty_id', params.faculty_id);
  if (params?.include_inactive) qs.set('include_inactive', 'true');
  const suffix = qs.toString() ? `?${qs.toString()}` : '';
  const data = await requestJson<{ items: ManageReportType[] }>(`/report-types/manage${suffix}`);
  return data.items;
}

export function createReportType(body: CreateReportTypePayload): Promise<ManageReportType> {
  return requestJson<ManageReportType>('/report-types', { method: 'POST', body });
}

export function updateReportType(
  id: string,
  body: UpdateReportTypePayload,
): Promise<ManageReportType> {
  return requestJson<ManageReportType>(`/report-types/${id}`, { method: 'PATCH', body });
}
