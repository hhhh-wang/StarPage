<template>
  <div class="admin-shell">
    <aside class="admin-sidebar">
      <div class="admin-brand">
        <span class="brand-mark">S</span>
        <div>
          <strong>星页 StarPage</strong>
          <small>Platform Admin</small>
        </div>
      </div>

      <nav>
        <RouterLink to="/dashboard">运营概览</RouterLink>
        <RouterLink to="/users">用户管理</RouterLink>
        <RouterLink to="/reviews">内容审核</RouterLink>
        <RouterLink to="/billing">计费与订单</RouterLink>
        <RouterLink to="/ai">模型与任务</RouterLink>
        <RouterLink to="/system">系统设置</RouterLink>
      </nav>

      <div class="sidebar-footer">
        <span>管理员未接入认证</span>
        <a href="http://localhost:3000">返回站点</a>
      </div>
    </aside>

    <section class="admin-main">
      <header class="admin-topbar">
        <span>Platform operations</span>
        <span class="status">Skeleton</span>
      </header>
      <RouterView />
    </section>
  </div>
</template>
