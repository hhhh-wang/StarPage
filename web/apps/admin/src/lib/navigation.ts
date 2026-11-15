export const adminNavigation = [
  { to: '/dashboard', label: '运营概览', icon: 'dashboard', permission: 'dashboard.view' },
  { to: '/users', label: '用户管理', icon: 'users', permission: 'users.read' },
  { to: '/admins', label: '管理员账号', icon: 'shield', permission: 'admins.read' },
  { to: '/works', label: '作品管理', icon: 'book', permission: 'works.read' },
  { to: '/reviews', label: '审核与举报', icon: 'shield', permission: 'reviews.read' },
  { to: '/billing', label: '计费与订单', icon: 'billing', permission: 'billing.read' },
  { to: '/ai', label: 'AI 与模型', icon: 'ai', permission: 'ai.read' },
  { to: '/jobs', label: '生成任务', icon: 'jobs', permission: 'jobs.read' },
  { to: '/cms', label: '内容运营', icon: 'cms', permission: 'cms.read' },
  { to: '/courses', label: '课程管理', icon: 'book', permission: 'courses.read' },
  { to: '/system', label: '系统与审计', icon: 'settings', permission: 'audit.read' },
];
export function adminLanding(can: (permission: string) => boolean) { return adminNavigation.find(item => can(item.permission))?.to || '/access'; }
export function adminRedirect(value: unknown, can: (permission: string) => boolean) {
  if (typeof value !== 'string' || !/^\/(?!\/)/.test(value) || /[\\\u0000-\u001f]/.test(value)) return adminLanding(can);
  const path = value.split(/[?#]/)[0];
  if (path === '/security') return value;
  return adminNavigation.some(item => path === item.to && can(item.permission)) ? value : adminLanding(can);
}
