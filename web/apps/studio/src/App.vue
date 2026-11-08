<template>
  <div class="studio-shell">
    <aside class="studio-sidebar">
      <RouterLink class="studio-brand" to="/">
        <span class="brand-mark">S</span>
        <span>星页 Studio</span>
      </RouterLink>

      <nav>
        <RouterLink to="/">工作台</RouterLink>
        <RouterLink to="/works">我的作品</RouterLink>
        <RouterLink to="/create/book">绘本创作</RouterLink>
        <RouterLink to="/tools">AI 工具</RouterLink>
      </nav>

      <div class="sidebar-footer">
        <a href="http://localhost:3000">返回公共站</a>
        <a href="http://localhost:5181">管理后台</a>
      </div>
    </aside>

    <section class="studio-main">
      <RouterView />
    </section>
  </div>
</template>
