type MediaLease = { url: string; release: () => void };
type MediaClient = {
  mediaSource(value: string, signal?: AbortSignal, pageOrigin?: string): Promise<MediaLease>;
  needsMediaResolution(value: string, pageOrigin?: string): boolean;
  observeMedia(listener: () => void): () => void;
};
type MediaBinding = { value?: string | null; oldValue?: string | null };
type MediaDirective = {
  mounted(element: HTMLElement, binding: MediaBinding): void;
  updated(element: HTMLElement, binding: MediaBinding): void;
  beforeUnmount(element: HTMLElement): void;
  getSSRProps?(binding: MediaBinding): Record<string, unknown>;
};
type MediaApp = { directive(name: string, directive: MediaDirective): unknown };
type MediaState = { value: string; controller: AbortController; stop: () => void };
type Attribute = "src" | "poster" | "background" | "href";

function mediaBinding(
  paint: (element: HTMLElement, value: string, signal: AbortSignal) => Promise<void>,
  clear: (element: HTMLElement) => void,
  observe: MediaClient["observeMedia"],
  getSSRProps: MediaDirective["getSSRProps"],
  stateKey: "mediaState" | "posterState" = "mediaState",
): MediaDirective {
  const states = new WeakMap<HTMLElement, MediaState>();
  function update(element: HTMLElement, value: string) {
    const state = states.get(element);
    if (!state) return;
    state.controller.abort();
    state.controller = new AbortController();
    state.value = value;
    const { signal } = state.controller;
    element.dataset[stateKey] = value ? "loading" : "empty";
    void paint(element, value, signal).catch(() => {
      if (signal.aborted) return;
      element.dataset[stateKey] = "error";
      element.dispatchEvent(new Event("error"));
    });
  }
  return {
    mounted(element, binding) {
      const state: MediaState = { value: "", controller: new AbortController(), stop: () => {} };
      states.set(element, state);
      state.stop = observe(() => update(element, state.value));
      update(element, binding.value || "");
    },
    updated(element, binding) {
      if (binding.value !== binding.oldValue) update(element, binding.value || "");
    },
    beforeUnmount(element) {
      const state = states.get(element);
      if (!state) return;
      state.stop();
      state.controller.abort();
      states.delete(element);
      clear(element);
    },
    getSSRProps,
  };
}

// 授权媒体在设置 src 之前就要下载整个文件，原生 lazy / preload 无法延迟这一段请求。
function waitForViewport(element: HTMLElement, signal: AbortSignal) {
  return new Promise<void>(resolve => {
    const complete = () => {
      observer.disconnect();
      signal.removeEventListener("abort", complete);
      resolve();
    };
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) complete();
    }, { rootMargin: "300px" });
    signal.addEventListener("abort", complete, { once: true });
    observer.observe(element);
  });
}

async function checkImage(url: string, signal: AbortSignal) {
  // CSS 背景和视频封面都无法通过元素的原生 error 判断图片解码结果。
  const image = new Image();
  const cancel = () => image.removeAttribute("src");
  signal.addEventListener("abort", cancel, { once: true });
  try {
    image.src = url;
    await image.decode();
  } finally {
    signal.removeEventListener("abort", cancel);
  }
}

export function createMediaPlugin(client: MediaClient, origin?: string) {
  async function resolve(value: string, signal: AbortSignal) {
    const lease = await client.mediaSource(value, signal, origin);
    if (signal.aborted) {
      lease.release();
      return;
    }
    signal.addEventListener("abort", lease.release, { once: true });
    return lease;
  }

  function directive(kind: Attribute): MediaDirective {
    const stateKey = kind === "poster" ? "posterState" : "mediaState";
    function clear(element: HTMLElement) {
      if (kind === "background") element.style.backgroundImage = "";
      else element.removeAttribute(kind);
    }
    return mediaBinding(async (element, value, signal) => {
      if (kind === "src" && element instanceof HTMLMediaElement) element.pause();
      clear(element);
      if (!value) return;
      const lazyImage = element instanceof HTMLImageElement && element.loading === "lazy";
      const lazyPlayer = element instanceof HTMLMediaElement && element.preload === "none" && !element.autoplay;
      if ((lazyImage || lazyPlayer) && typeof IntersectionObserver !== "undefined" &&
          !element.hidden && client.needsMediaResolution(value, origin)) {
        await waitForViewport(element, signal);
        if (signal.aborted) return;
      }
      const lease = await resolve(value, signal);
      if (!lease || signal.aborted) return;
      const releaseFailed = () => {
        signal.removeEventListener("abort", lease.release);
        lease.release();
      };
      if (kind === "background" || kind === "poster") {
        try {
          await checkImage(lease.url, signal);
        } catch (error) {
          if (!signal.aborted) releaseFailed();
          throw error;
        }
        if (signal.aborted) return;
        if (kind === "poster") element.setAttribute("poster", lease.url);
        else element.style.backgroundImage = `url(${JSON.stringify(lease.url)})`;
      } else {
        if (kind === "src" && element instanceof HTMLImageElement) {
          element.addEventListener("load", () => {
            if (element.naturalWidth) element.dataset.mediaState = "ready";
          }, { signal, once: true });
          element.addEventListener("error", () => {
            if (element.complete && !element.naturalWidth) {
              element.dataset.mediaState = "error";
              releaseFailed();
            }
          }, { signal, once: true });
          element.src = lease.url;
          return;
        }
        if (kind === "src" && element instanceof HTMLMediaElement) {
          element.addEventListener("error", () => {
            // 封面下载失败也会触发 error，只有播放器本身出错才释放音视频。
            if (!element.error) return;
            element.dataset.mediaState = "error";
            releaseFailed();
          }, { signal });
        }
        element.setAttribute(kind, lease.url);
        if (kind === "src" && element instanceof HTMLSourceElement && element.parentElement instanceof HTMLMediaElement) {
          element.parentElement.load();
        }
      }
      element.dataset[stateKey] = "ready";
    }, clear, client.observeMedia, binding => {
      const value = binding.value || "";
      if (!value || client.needsMediaResolution(value, origin || "http://localhost")) return {};
      if (kind === "background") return { style: { backgroundImage: `url(${JSON.stringify(value)})` } };
      return { [kind]: value };
    }, stateKey);
  }

  function htmlDirective(srcdoc: boolean): MediaDirective {
    return mediaBinding(async (element, value, signal) => {
      const template = document.createElement("template");
      template.innerHTML = value;
      const documentRoot = srcdoc ? new DOMParser().parseFromString(value, "text/html").documentElement : undefined;
      const content = documentRoot || template.content;
      const nodes: Array<{ node: Element; attribute: string; source: string }> = [];
      for (const node of content.querySelectorAll("img[src],audio[src],video[src],video[poster],source[src],a[href]")) {
        for (const attribute of ["src", "poster", "href"]) {
          const source = node.getAttribute(attribute);
          if (!source || !client.needsMediaResolution(source, origin)) continue;
          nodes.push({ node, attribute, source });
          node.removeAttribute(attribute);
        }
      }
      // 正文只挂载一次，后续逐个补齐地址，保持标题锚点、选区和已加载的图片。
      if (documentRoot) element.setAttribute("srcdoc", documentRoot.outerHTML);
      else if (nodes.length || element.innerHTML !== template.innerHTML) element.replaceChildren(template.content);
      if (nodes.length) {
        const results = await Promise.allSettled(nodes.map(async ({ node, attribute, source }) => {
          const lease = await resolve(source, signal);
          if (!lease || signal.aborted) return;
          node.setAttribute(attribute, lease.url);
          if (!documentRoot && node instanceof HTMLSourceElement && node.parentElement instanceof HTMLMediaElement) {
            node.parentElement.load();
          }
        }));
        if (signal.aborted) return;
        if (documentRoot) element.setAttribute("srcdoc", documentRoot.outerHTML);
        const failed = results.find(result => result.status === "rejected");
        if (failed) throw failed.reason;
      }
      element.dataset.mediaState = "ready";
    }, element => {
      if (srcdoc) element.removeAttribute("srcdoc");
      else element.replaceChildren();
    }, client.observeMedia, binding =>
      srcdoc ? { srcdoc: binding.value || "" } : { innerHTML: binding.value || "" });
  }

  return {
    install(app: MediaApp) {
      app.directive("media-src", directive("src"));
      app.directive("media-href", directive("href"));
      app.directive("media-poster", directive("poster"));
      app.directive("media-background", directive("background"));
      app.directive("media-html", htmlDirective(false));
      app.directive("media-srcdoc", htmlDirective(true));
    },
  };
}
