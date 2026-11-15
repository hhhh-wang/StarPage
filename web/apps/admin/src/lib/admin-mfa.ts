import { ApiError, createApiClient } from '@starpage/api-client';
import { API_BASE_URL } from './api';
import type { AdminMFASetup, AdminMFAStatus } from '../types';

export function createEnrollmentClient(setup: AdminMFASetup) {
  let token = setup.token;
  const enrollmentId = setup.enrollmentId;
  const controller = new AbortController();
  const client = createApiClient({ baseUrl: API_BASE_URL, getToken: () => token });
  const endpoint = `/api/admin/v1/auth/mfa/enrollments/${encodeURIComponent(enrollmentId)}`;
  const options = { signal: controller.signal, credentials: 'omit' as const, redirect: 'error' as const };
  function active() {
    if (!token || controller.signal.aborted) throw new ApiError('绑定流程已关闭，请重新登录或开始绑定。', 401, 1002);
  }
  return {
    getStatus() { active(); return client.get<AdminMFAStatus>(endpoint, undefined, options); },
    confirm(code: string, requestKey: string) { active(); return client.post<AdminMFAStatus>(`${endpoint}/confirm`, { code, requestKey }, options); },
    dispose() { token = ''; controller.abort(); client.resetSession(); },
  };
}
