const assert = require("node:assert/strict");
const test = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const vue = require("vue");
const { parse, compileScript } = require("vue/compiler-sfc");
const ts = require("typescript");

const renderer = vue.createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {},
  parentNode: () => null, nextSibling: () => null,
});

function modalHarness() {
  const document = { body: { style: { overflow: "auto" } }, activeElement: null };
  const listeners = new Set();
  class Element {
    constructor(children = []) { this.children = children; this.isConnected = true; this.tabIndex = 0; this.disabled = false; }
    focus() { document.activeElement = this; }
    querySelectorAll() { return this.children; }
    getClientRects() { return [1]; }
    matches() { return this.disabled; }
    contains(element) { return element === this || this.children.includes(element); }
  }
  const filename = path.join(__dirname, "../src/components/AppModal.vue");
  const { descriptor } = parse(fs.readFileSync(filename, "utf8"), { filename });
  const script = compileScript(descriptor, { id: "modal" });
  const code = ts.transpileModule(script.content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
  const exports = {};
  vm.runInNewContext(code, {
    exports, document, HTMLElement: Element,
    require: (name) => name === "vue" ? vue : { default: {} },
    window: { addEventListener: (_name, handler) => listeners.add(handler), removeEventListener: (_name, handler) => listeners.delete(handler) },
  });
  const component = exports.default;
  function mount() {
    const props = vue.reactive({ open: false, closable: true, closeOnBackdrop: true });
    let state;
    let closes = 0;
    const wrapped = { ...component, setup(p, context) { state = component.setup(p, context); return () => null; } };
    const app = renderer.createApp({ setup: () => () => vue.h(wrapped, { ...props, onClose: () => { closes += 1; props.open = false; } }) });
    app.mount({});
    const first = new Element();
    const disabled = new Element(); disabled.disabled = true;
    const last = new Element();
    const dialog = vue.markRaw(new Element([first, disabled, last]));
    state.dialog.value = dialog;
    return { state, props, dialog, first, last, get closes() { return closes; }, unmount: () => app.unmount() };
  }
  async function key(key, shiftKey = false) {
    const event = { key, shiftKey, defaultPrevented: false, stopped: false, preventDefault() { this.defaultPrevented = true; }, stopImmediatePropagation() { this.stopped = true; } };
    for (const handler of listeners) { handler(event); if (event.stopped) break; }
    await vue.nextTick();
    return event;
  }
  async function open(modal) { modal.props.open = true; await vue.nextTick(); await vue.nextTick(); }
  return { mount, key, open, document, Element, listeners };
}

test("弹窗：打开聚焦对话框，Tab/Shift+Tab 循环，关闭还原焦点和滚动", async (t) => {
  const harness = modalHarness();
  const trigger = new harness.Element(); trigger.focus();
  const modal = harness.mount(); t.after(modal.unmount);
  await harness.open(modal);
  assert.equal(harness.document.activeElement, modal.dialog);
  assert.equal(harness.document.body.style.overflow, "hidden");
  await harness.key("Tab");
  assert.equal(harness.document.activeElement, modal.first);
  await harness.key("Tab", true);
  assert.equal(harness.document.activeElement, modal.last);
  await harness.key("Tab");
  assert.equal(harness.document.activeElement, modal.first);
  await harness.key("Escape");
  assert.equal(modal.closes, 1);
  assert.equal(harness.document.activeElement, trigger);
  assert.equal(harness.document.body.style.overflow, "auto");
});

test("弹窗：只关闭最上层，提交期间阻止关闭，最后卸载才解除滚动锁", async (t) => {
  const harness = modalHarness();
  const first = harness.mount(); const second = harness.mount();
  let firstUnmounted = false;
  t.after(() => { second.unmount(); if (!firstUnmounted) first.unmount(); });
  await harness.open(first);
  first.last.focus();
  await harness.open(second);
  assert.ok(second.state.layer.value > first.state.layer.value);
  second.props.closable = false; await vue.nextTick();
  await harness.key("Escape");
  assert.equal(second.closes, 0);
  assert.equal(first.closes, 0);
  second.props.closable = true; await vue.nextTick();
  await harness.key("Escape");
  assert.equal(second.closes, 1);
  assert.equal(first.closes, 0);
  assert.equal(harness.document.activeElement, first.last);
  assert.equal(harness.document.body.style.overflow, "hidden");
  first.unmount();
  firstUnmounted = true;
  assert.equal(harness.document.body.style.overflow, "auto");
});
