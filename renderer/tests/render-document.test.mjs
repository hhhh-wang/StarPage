import test from 'node:test';
import assert from 'node:assert/strict';
import { renderLayout } from '../src/render-document.mjs';

test('拒绝不完整的页面尺寸与超大渲染请求', async () => {
  await assert.rejects(renderLayout({ html: '<html></html>', pages: [{ id: 'render-page-0001', width: -1, height: 100 }] }), /render-request-invalid/);
  await assert.rejects(renderLayout({ html: '<html></html>', pages: Array.from({ length: 200 }, (_, index) => ({ id: `render-page-${String(index + 1).padStart(4, '0')}`, width: 8000, height: 8000 })) }), /render-size-limit/);
});

test('未知作者字体不会被静默降级', { skip: !process.env.CHROME_PATH }, async () => {
  const request = { html: '<!doctype html><html><body><section id="render-page-0001" style="width:300px;height:200px"><span data-font-family="StarPage Missing Fixture Font" style="font-family:StarPage Missing Fixture Font">星页</span></section></body></html>', pages: [{ id: 'render-page-0001', width: 300, height: 200 }] };
  await assert.rejects(renderLayout(request, { pdf: false }), /render-font-unavailable/);
});
