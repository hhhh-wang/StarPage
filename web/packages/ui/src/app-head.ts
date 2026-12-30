import mark from "./starpage.png";

export const tabIcon = { rel: "icon", type: "image/png", href: mark } as const;

type PageChange = (to: { meta: Record<string, unknown> }, from: unknown, failure?: unknown) => void;

export function installAppHead(router: { afterEach(hook: PageChange): unknown }) {
  const application = document.title;
  document.head.append(Object.assign(document.createElement("link"), tabIcon));
  router.afterEach((to, _from, failure) => {
    if (failure) return;
    const title = to.meta.title;
    document.title = typeof title === "string" && title ? `${title} · ${application}` : application;
  });
}
