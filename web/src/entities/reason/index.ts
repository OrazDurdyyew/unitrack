export type {
  AbsenceReason,
  CreateAbsenceReasonRequest,
  UpdateAbsenceReasonRequest,
} from './api/reasons';
export {
  useAbsenceReasonsQuery,
  useCreateAbsenceReasonMutation,
  useDeleteAbsenceReasonMutation,
  useUpdateAbsenceReasonMutation,
} from './model/use-reasons';
