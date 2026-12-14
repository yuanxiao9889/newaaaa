import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('./plugin.js', import.meta.url));
const plugin = await import('data:text/javascript;base64,' + source.toString('base64'));
const channel = { baseUrl: 'https://www.v6k.top/v1', apiKey: 'fixture' };
const images = Array.from({ length: 9 }, (_, index) => 'https://media.example/' + index + '.jpg');
function decode(model, patch = {}) {
  const value = { model, prompt: 'Camera moves forward', ...patch };
  return plugin.protocols.openai_video.decodeRequest({ model, operation: 'create', body: { kind: 'json', value } }).requestBody;
}

for (const version of ['2.0', '2.5']) {
  const model = 'DD' + version;
  test(model + ' charges once for text and nine-image requests', () => {
    for (const patch of [{}, { duration: 15, ratio: '9:16', images }]) {
      const requestBody = decode(model, patch);
      const ctx = { ...channel, model, upstreamModel: 'dola' + version, requestBody };
      const request = plugin.buildSubmitRequest(ctx);
      assert.equal(request.url, 'https://www.v6k.top/v1/videos');
      assert.equal(request.method, 'POST');
      assert.deepEqual(request.body, { prompt: 'Camera moves forward', model: ctx.upstreamModel,
        resolution: '720p', seconds: patch.duration ?? 5, ratio: patch.ratio ?? '16:9', ...(patch.images ? { images } : {}) });
      assert.equal(requestBody.model, model);
      assert.deepEqual(plugin.extractUsage(ctx), { video_count: 1 });
    }
  });
  test(model + ' rejects unsupported parameters before relay', () => {
    for (const patch of [{ resolution: '1080p' }, { duration: 4 }, { seconds: 16 }, { duration: 5.1 },
      { duration: 8, seconds: 9 }, { n: 2 }, { n: 0 }, { ratio: 'adaptive' }, { images: [...images, images[0]] },
      { audios: images }, { videos: images }, { images: ['file:///tmp/local.png'] }, { video_count: 0 }, { start_frame: images }]) {
      assert.throws(() => decode(model, patch));
    }
  });
}

test('query and authenticated download retain the accepted task identity after a remap', t => {
  const model = 'DD2.0';
  const ctx = { ...channel, model, upstreamModel: 'old', requestBody: decode(model) };
  const { taskId } = plugin.parseSubmitResponse(ctx, { statusCode: 202, body: { id: 'task_one', status: 'queued' } });
  const query = { ...channel, taskId, upstreamModel: 'new' };
  assert.equal(plugin.buildQueryRequest(query).url, channel.baseUrl + '/videos/task_one');
  assert.equal(plugin.parseTaskResult(query, { id: 'other', status: 'completed' }).status, 'UNKNOWN');
  assert.equal(plugin.parseTaskResult(query, { id: taskId, status: 'completed' }).status, 'SUCCESS');
  assert.equal(plugin.parseTaskResult(query, { id: taskId, status: 'failed', error: { message: 'Invalid reference' } }).reason, 'Invalid reference');
  const download = { ...query, upstreamTaskId: taskId, artifactKey: 'video', clientRequest: { method: 'GET' } };
  t.after(() => { delete globalThis.utils; });
  globalThis.utils = { fetch: () => ({ status: 206, headers: {} }) };
  assert.deepEqual(plugin.buildContentRequest(download), { method: 'GET', url: channel.baseUrl + '/videos/task_one/content',
    headers: { Authorization: 'Bearer fixture' } });
  const url = 'https://cdn.example/result.mp4';
  globalThis.utils.fetch = () => ({ status: 302, headers: { Location: url } });
  assert.deepEqual(plugin.buildContentRequest(download), { method: 'GET', url, credentialless: true });
});
