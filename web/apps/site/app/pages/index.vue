<template>
  <section class="hero">
    <p class="eyebrow">AIGC STORYTELLING PLATFORM</p>
    <h1>把故事、画面和声音<br />放进同一本绘本</h1>
    <p class="hero-copy">
      这是项目的前端工程壳。后续在这里接入故事生成、分镜、画布编辑器、
      朗读、发布和社区阅读流程。
    </p>
    <div class="hero-actions">
      <a class="button button-primary" href="http://localhost:5180">进入创作台</a>
      <NuxtLink class="button button-ghost" to="/square">浏览作品广场</NuxtLink>
    </div>
  </section>

  <section class="feature-grid">
    <article>
      <span>01</span>
      <h2>故事与分镜</h2>
      <p>主题生成、格式导入、角色抽取、起承合分镜与逐页生成。</p>
    </article>
    <article>
      <span>02</span>
      <h2>画布与声音</h2>
      <p>页面画布、图层、文字、图片、TTS、背景音乐与动画。</p>
    </article>
    <article>
      <span>03</span>
      <h2>发布与社区</h2>
      <p>不可变发布快照、系列阅读、点赞收藏、审核和举报。</p>
    </article>
  </section>
</template>
