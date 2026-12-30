import { api } from '../../lib/api';
import type { AdminProfile } from '../../types';

export type AccountOperation = {
  mode: 'create' | 'edit' | 'password';
  requestKey: string;
  adminId?: string;
  expectedUpdatedAt?: string;
};

type AccountReceipt = {
  requestKey: string;
  operation: 'create' | 'update';
  adminId: string;
  admin: AdminProfile;
  passwordReset: boolean;
  sessionsInvalidated: boolean;
  createdAt: string;
};

const storageKey = (actor: string) => `starpage.admin.account-operation.${actor}`;

export function rememberOperation(actor: string, command: AccountOperation | null) {
  if (!actor) return;
  try {
    if (command) {
      const { requestKey, mode, adminId, expectedUpdatedAt } = command;
      sessionStorage.setItem(storageKey(actor), JSON.stringify({ requestKey, mode, adminId, expectedUpdatedAt }));
    } else {
      sessionStorage.removeItem(storageKey(actor));
    }
  } catch { /* 禁用浏览器存储时仍可在当前页面核对。 */ }
}

export function restoreOperation(actor: string): AccountOperation | null {
  if (!actor) return null;
  try {
    const value = JSON.parse(sessionStorage.getItem(storageKey(actor)) || 'null');
    if (typeof value?.requestKey !== 'string' || !/^[a-zA-Z0-9_-]{8,100}$/.test(value.requestKey)) return null;
    const { requestKey, mode, adminId, expectedUpdatedAt } = value;
    if (mode === 'create') return { requestKey, mode };
    if (mode !== 'edit' && mode !== 'password') return null;
    if (typeof adminId !== 'string' || !/^[a-zA-Z0-9_-]{1,200}$/.test(adminId)) return null;
    if (typeof expectedUpdatedAt !== 'string' || !Number.isFinite(Date.parse(expectedUpdatedAt))) return null;
    return { requestKey, mode, adminId, expectedUpdatedAt };
  } catch {
    return null;
  }
}

export function validateAccount(account: AdminProfile, command: AccountOperation, username = '') {
  if (!account?.id || !account.username || !account.displayName || !Array.isArray(account.permissions) ||
    !Number.isFinite(Date.parse(account.updatedAt)) || !['active', 'disabled'].includes(account.status) ||
    (command.adminId && account.id !== command.adminId) || (username && account.username.toLowerCase() !== username)) {
    throw new Error('账号结果不完整或与操作对象不一致，请重新核对。');
  }
}

export async function queryAccountOperation(command: AccountOperation) {
  const result = await api.get<AccountReceipt | null>(`/api/admin/v1/admins/commands/${encodeURIComponent(command.requestKey)}`);
  if (result === null) return null;
  if (!result || result.requestKey !== command.requestKey || result.adminId !== result.admin?.id ||
    result.operation !== (command.mode === 'create' ? 'create' : 'update') ||
    result.passwordReset !== (command.mode === 'password') || typeof result.sessionsInvalidated !== 'boolean' ||
    (result.passwordReset && !result.sessionsInvalidated) || !Number.isFinite(Date.parse(result.createdAt))) {
    throw new Error('原操作回执与本次提交不匹配，请重新核对。');
  }
  validateAccount(result.admin, command);
  return result;
}
