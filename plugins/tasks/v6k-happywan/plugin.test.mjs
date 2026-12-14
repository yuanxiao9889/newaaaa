import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('./plugin.js', import.meta.url));
const plugin = await import('data:text/javascript;base64,' + source.toString('base64'));
const channel = { baseUrl: 'https://www.v6k.top/v1', apiKey: 'fixture' };
const media = { images: ['https://media.example/a.jpg'], videos: ['https://media.example/v.mp4'], audios: ['https://media.example/a.mp3'] };
function decode(model, patch = {}) {
  const value = { model, prompt: 'Camera moves forward', ...patch };
  return plugin.protocols.openai_video.decodeRequest({ model, operation: 'create', body: { kind: 'json', value } }).requestBody;
}

for (const height of ['1080', '720']) {
  const model = 'HappyWan-' + height + '-c';
  const resolution = height + 'p';
  test(model + ' keeps a single billable video across durations and channel remaps', () => {
    for (const upstreamModel of ['按条HappyWan-' + height, 'alternative-upstream-id']) {
      for (const patch of [{}, { seconds: '45', ratio: '9:16', ...media }]) {
        const requestBody = decode(model, patch);
        const ctx = { ...channel, model, upstreamModel, requestBody };
        const request = plugin.buildSubmitRequest(ctx);
        assert.equal(request.url, 'https://www.v6k.top/v1/videos');
        assert.equal(request.method, 'POST');
        assert.deepEqual(request.body, { prompt: 'Camera moves forward', model: upstreamModel, resolution,
          seconds: Number(patch.seconds || 5), ratio: patch.ratio || '16:9', ...(patch.images ? media : {}) });
        assert.equal(requestBody.model, model);
        assert.deepEqual(plugin.extractUsage(ctx), { video_count: 1 });
      }
    }
  });
  test(model + ' rejects out-of-range or inconsistent parameters before relay', () => {
    const max = { images: Array(50).fill(media.images[0]), videos: Array(10).fill(media.videos[0]), audios: Array(10).fill(media.audios[0]) };
    assert.equal(decode(model, max).images.length, 50);
    for (const patch of [{ resolution: height === '720' ? '1080p' : '720p' }, { duration: 4 }, { seconds: 46 },
      { duration: 5.1 }, { duration: 8, seconds: 9 }, { n: 2 }, { n: 0 }, { ratio: 'adaptive' },
      { audios: media.audios }, { images: ['file:///tmp/local.png'] }, { video_count: 0 }, { start_frame: media.images }]) {
      assert.throws(() => decode(model, patch));
    }
    for (const kind of Object.keys(max)) assert.throws(() => decode(model, { ...max, [kind]: [...max[kind], ...media[kind]] }));
  });
}

test('query and authenticated download retain the accepted task identity after a remap', t => {
  const model = 'HappyWan-720-c';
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
