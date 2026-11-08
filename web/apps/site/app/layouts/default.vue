<template>
  <div class="site-shell">
    <header class="site-header">
      <NuxtLink class="brand" to="/">
        <span class="brand-mark">S</span>
        <span>星页 StarPage</span>
      </NuxtLink>
      <nav class="site-nav" aria-label="主导航">
        <NuxtLink to="/">首页</NuxtLink>
        <NuxtLink to="/square">广场</NuxtLink>
        <NuxtLink to="/blog">博客</NuxtLink>
        <NuxtLink to="/membership">会员</NuxtLink>
      </nav>
      <a class="button button-ghost" href="http://localhost:5180">工作台</a>
    </header>

    <main>
      <slot />
    </main>

    <footer class="site-footer">
      <span>星页 StarPage</span>
      <span>功能复刻，使用自有设计与素材</span>
    </footer>
  </div>
</template>
