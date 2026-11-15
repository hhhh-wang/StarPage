let pending: Promise<void> | undefined;

export function loadDocumentFonts(): Promise<void> {
  if (typeof document === "undefined") return Promise.resolve();
  if (pending) return pending;
  pending = new Promise(resolve => {
    const stylesheet = document.createElement("link");
    stylesheet.rel = "stylesheet";
    stylesheet.href = "https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@400;500;600;700;800&family=Noto+Serif+SC:wght@400;500;600;700;900&display=swap";
    const finish = () => { window.clearTimeout(timer); resolve(); };
    const timer = window.setTimeout(finish, 8000);
    stylesheet.addEventListener("load", finish, { once: true });
    stylesheet.addEventListener("error", finish, { once: true });
    document.head.appendChild(stylesheet);
  });
  return pending;
}
