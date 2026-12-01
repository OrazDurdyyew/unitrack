import { api, type components } from '@/shared/api';

export type Notification = components['schemas']['Notification'];
export type NotificationListResponse = components['schemas']['NotificationListResponse'];

export async function listNotifications(unreadOnly = false): Promise<NotificationListResponse> {
  const { data, response } = await api.GET('/notifications', {
    params: { query: { unread_only: unreadOnly } },
  });
  if (data === undefined) throw new Error(`notifications_failed:${String(response.status)}`);
  return data;
}

export async function markNotificationRead(id: string): Promise<void> {
  const { response } = await api.POST('/notifications/{id}/read', { params: { path: { id } } });
  if (!response.ok) throw new Error(`notification_read_failed:${String(response.status)}`);
}

export async function markAllNotificationsRead(): Promise<void> {
  const { response } = await api.POST('/notifications/read-all');
  if (!response.ok) throw new Error(`notifications_read_all_failed:${String(response.status)}`);
}
