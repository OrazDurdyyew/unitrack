export type {
  CreateCustomFieldRequest,
  CreateReportTypePayload,
  CreateStudentRemovalReasonRequest,
  CustomField,
  CustomFieldEntityType,
  CustomFieldType,
  DormitoryCheckMode,
  InstitutionSettings,
  ManageReportType,
  RolePermissionsItem,
  RolePermissionsResponse,
  StudentRemovalReason,
  UpdateCustomFieldRequest,
  UpdateInstitutionRequest,
  UpdateReportTypePayload,
  UpdateStudentRemovalReasonRequest,
} from './api/settings';
export { resolveInstitutionLogoUrl } from './api/settings';
export {
  useCreateCustomFieldMutation,
  useCreateReportTypeMutation,
  useCreateStudentRemovalReasonMutation,
  useCustomFieldsQuery,
  useDeleteCustomFieldMutation,
  useDeleteInstitutionLogoMutation,
  useDeleteReportTypeMutation,
  useDeleteStudentRemovalReasonMutation,
  useInstitutionSettingsQuery,
  useManageReportTypesQuery,
  useRolePermissionsQuery,
  useStudentRemovalReasonsQuery,
  useUpdateCustomFieldMutation,
  useUpdateInstitutionMutation,
  useUpdateReportTypeMutation,
  useUpdateRolePermissionsMutation,
  useUpdateStudentRemovalReasonMutation,
  useUploadInstitutionLogoMutation,
} from './model/use-settings';
export { formatCustomFieldValue } from './model/format-custom-field';
export { default as CustomFieldsInputs } from './ui/CustomFieldsInputs.vue';
export { default as CustomFieldsView } from './ui/CustomFieldsView.vue';
