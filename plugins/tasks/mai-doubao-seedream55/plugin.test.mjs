import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('./plugin.js', import.meta.url));
const plugin = await import('data:text/javascript;base64,' + source.toString('base64'));
const protocol = plugin.protocols.openai_image;
const ctx = { model: plugin.meta.models[0], upstreamModel: 'doubao-seedream-5.5',
  publicTaskId: 'task_recovery', apiKey: 'fixture', baseUrl: 'https://upstream.example/v1' };
function decode(fields) {
  return protocol.decodeRequest({ ...ctx, body: { kind: 'json', value: { prompt: 'test', ...fields } } });
}

test('billing tiers use requested pixel area, with inclusive upper boundaries', () => {
  for (const [size, tier] of [
    ['1.5K', 'small'], ['2K', 'medium'], ['3K', 'large'], ['auto', 'medium'],
    ['1800x1450', 'small'], ['1801x1450', 'medium'], ['3000x2000', 'medium'],
    ['3001x2000', 'large'], ['4096x4096', 'large'],
  ]) {
    const { requestBody } = decode({ size });
    assert.deepEqual(plugin.extractUsage({ requestBody }), { size_tier: tier, image_count: 1 });
  }
  assert.equal(decode({ ratio: '16:9' }).requestBody.tier, 'medium');
  assert.equal(decode({ size: '16:9', resolution: '3K' }).requestBody.tier, 'large');
});

test('references keep their order, use the same price, and submissions retain the task identity', () => {
  const refs = [...Array.from({ length: 9 }, (_, i) => `https://images.example/${i}.png`), 'data:image/png;base64,AA=='];
  const decoded = decode({ size: '2048x2048', reference_images: refs });
  assert.equal(decoded.action, 'image_edit');
  const request = plugin.buildSubmitRequest({ ...ctx, requestBody: decoded.requestBody });
  assert.equal(request.url, 'https://upstream.example/v1/images/generations');
  assert.equal(request.body.async, true);
  assert.deepEqual(request.body.image_urls, refs);
  assert.equal(request.headers['Idempotency-Key'], ctx.publicTaskId);
  assert.deepEqual(plugin.extractUsage(decoded), plugin.extractUsage(decode({ size: '2048x2048' })));
  const files = [{ field: 'image[]', ref: 'request_file:image[]', filename: 'a.png', size: 1024 }];
  const upload = protocol.decodeRequest({ ...ctx, body: { kind: 'multipart', files, fields: { prompt: ['test'], size: ['3K'] } } });
  const multipart = plugin.buildSubmitRequest({ ...ctx, requestBody: upload.requestBody });
  assert.equal(multipart.url, 'https://upstream.example/v1/images/edits');
  assert.equal(multipart.parts.at(-1).fileRef, files[0].ref);
});

test('unsupported requests fail before submission and results are only rendered on success', () => {
  for (const args of [{ size: '4K' }, { size: '8193x1000' }, { size: '4096x4097' }, { size: '1x17' },
    { size: '2:1' }, { size: '3840x2160', resolution: '1K' }, { n: 2 }, { background: 'transparent' },
    { mask: 'test' }, { prompt: 'x'.repeat(5001) }, { reference_images: Array(11).fill('https://example.org/in.png') }]) {
    assert.throws(() => decode(args));
  }
  const accepted = plugin.parseSubmitResponse(ctx, { body: { task_id: 'remote-1', status: 'queued' } });
  assert.equal(accepted.taskId, 'remote-1');
  assert.equal(plugin.buildQueryRequest({ ...ctx, taskId: accepted.taskId }).url, 'https://upstream.example/v1/images/generations/remote-1');
  const item = { url: 'https://cdn.example/result.png' };
  assert.deepEqual(protocol.render(ctx, { data: { status: 'completed', data: [item] } }).data, [item]);
  assert.equal(plugin.parseTaskResult(ctx, { status: 'completed', data: [] }).status, 'FAILURE');
  assert.equal(plugin.parseTaskResult(ctx, { status: 'failed' }).status, 'FAILURE');
});
