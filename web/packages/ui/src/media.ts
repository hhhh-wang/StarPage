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
type MediaState = { value: string; controller: AbortController; release: () => void; stop: () => void; version: number };

export function createMediaPlugin(client: MediaClient, origin?: string) {
  function directive(kind: "src" | "poster" | "background" | "href"): MediaDirective {
    const states = new WeakMap<HTMLElement, MediaState>();
    const set = (element: HTMLElement, value: string) => {
      if (kind === "background") element.style.backgroundImage = value ? `url(${JSON.stringify(value)})` : "";
      else if (value) element.setAttribute(kind, value);
      else element.removeAttribute(kind);
    };
    const update = (element: HTMLElement, value: string) => {
      const state = states.get(element);
      if (!state) return;
      state.controller.abort(); state.release(); state.controller = new AbortController(); state.release = () => {};
      state.value = value; const version = ++state.version;
      if (kind === "src" && element instanceof HTMLMediaElement) element.pause();
      set(element, ""); element.setAttribute("data-media-state", value ? "loading" : "empty");
      if (!value) return;
      void client.mediaSource(value, state.controller.signal, origin).then(lease => {
        if (state.version !== version || state.controller.signal.aborted) { lease.release(); return; }
        state.release = lease.release;
        set(element, lease.url); element.setAttribute("data-media-state", "ready");
        if (kind === "src" && element instanceof HTMLSourceElement && element.parentElement instanceof HTMLMediaElement) element.parentElement.load();
      }).catch(() => {
        if (state.version !== version || state.controller.signal.aborted) return;
        element.setAttribute("data-media-state", "error");
        element.dispatchEvent(new Event("error"));
      });
    };
    return {
      mounted(element, binding) {
        const state: MediaState = { value: "", controller: new AbortController(), release: () => {}, stop: () => {}, version: 0 };
        states.set(element, state);
        state.stop = client.observeMedia(() => update(element, state.value));
        update(element, binding.value || "");
      },
      updated(element, binding) {
        if (binding.value !== binding.oldValue) update(element, binding.value || "");
      },
      beforeUnmount(element) {
        const state = states.get(element);
        if (!state) return;
        state.version++; state.controller.abort(); state.release(); state.stop(); set(element, ""); states.delete(element);
      },
      getSSRProps(binding) {
        const value = binding.value || "";
        if (!value || client.needsMediaResolution(value, origin || "http://localhost")) return {};
        if (kind === "background") return { style: { backgroundImage: `url(${JSON.stringify(value)})` } };
        return { [kind]: value };
      },
    };
  }

  function htmlDirective(srcdoc: boolean): MediaDirective {
    const states = new WeakMap<HTMLElement, MediaState>();
    const update = (element: HTMLElement, value: string) => {
      const state = states.get(element);
      if (!state) return;
      state.controller.abort(); state.release(); state.controller = new AbortController();
      state.value = value; const version = ++state.version;
      const releases: Array<() => void> = [];
      state.release = () => { for (const release of releases.splice(0)) release(); };
      const template = document.createElement("template");
      template.innerHTML = value;
      const documentRoot = srcdoc ? new DOMParser().parseFromString(value, "text/html").documentElement : undefined;
      const content = documentRoot || template.content;
      const nodes: Array<{ node: Element; attribute: string; source: string }> = [];
      for (const node of content.querySelectorAll("img[src],audio[src],video[src],video[poster],source[src],a[href]")) {
        for (const attribute of ["src", "poster", "href"]) {
          const source = node.getAttribute(attribute);
          if (!source || !client.needsMediaResolution(source, origin)) continue;
          nodes.push({ node, attribute, source }); node.removeAttribute(attribute);
        }
      }
      const paint = () => {
        if (srcdoc) element.setAttribute("srcdoc", documentRoot!.outerHTML);
        else element.innerHTML = template.innerHTML;
      };
      paint(); element.setAttribute("data-media-state", nodes.length ? "loading" : "ready");
      if (!nodes.length) return;
      void Promise.allSettled(nodes.map(async item => {
        const lease = await client.mediaSource(item.source, state.controller.signal, origin);
        if (state.version !== version || state.controller.signal.aborted) { lease.release(); return; }
        releases.push(lease.release); item.node.setAttribute(item.attribute, lease.url);
      })).then(results => {
        if (state.version !== version || state.controller.signal.aborted) return;
        paint();
        const failed = results.some(result => result.status === "rejected");
        element.setAttribute("data-media-state", failed ? "error" : "ready");
        if (failed) element.dispatchEvent(new Event("error"));
      });
    };
    return {
      mounted(element, binding) {
        const state: MediaState = { value: "", controller: new AbortController(), release: () => {}, stop: () => {}, version: 0 };
        states.set(element, state); state.stop = client.observeMedia(() => update(element, state.value)); update(element, binding.value || "");
      },
      updated(element, binding) { if (binding.value !== binding.oldValue) update(element, binding.value || ""); },
      beforeUnmount(element) {
        const state = states.get(element); if (!state) return;
        state.version++; state.controller.abort(); state.release(); state.stop(); states.delete(element);
        if (srcdoc) element.removeAttribute("srcdoc"); else element.innerHTML = "";
      },
      getSSRProps(binding) { return srcdoc ? { srcdoc: binding.value || "" } : { innerHTML: binding.value || "" }; },
    };
  }

  return { install(app: MediaApp) {
    app.directive("media-src", directive("src"));
    app.directive("media-href", directive("href"));
    app.directive("media-poster", directive("poster"));
    app.directive("media-background", directive("background"));
    app.directive("media-html", htmlDirective(false));
    app.directive("media-srcdoc", htmlDirective(true));
  } };
}
