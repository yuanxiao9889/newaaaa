import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createHmac } from 'node:crypto';
import * as plugin from './plugin.js';

const model = 'happywan';
const request = { model, prompt: 'Use @图1 and @视频1', resolution: '720p', duration: 5 };
const ctx = { model, upstreamModel: model, baseUrl: 'https://api.mai-token.com', apiKey: 'fixture' };
function prepare(body) {
  const submission = plugin.protocols.openai_video.decodeRequest({ model, operation: 'create', body: { kind: 'json', value: body } });
  return { ...ctx, requestBody: submission.requestBody };
}
function meter(t, milliseconds, expected) {
  const original = globalThis.utils;
  t.after(() => {
    if (original === undefined) delete globalThis.utils;
    else globalThis.utils = original;
  });
  globalThis.utils = {
    uuid: () => '7c6d7a91-cc2e-41ad-b61d-a405854d9083',
    base64: value => Buffer.from(value).toString('base64'),
    hmacSHA256: (value, key) => createHmac('sha256', key).update(value).digest('hex'),
    fetch({ headers }) {
      assert.equal(headers.Authorization, undefined);
      const payload = Array.from({length: Number(headers['X-Meter-Parts'])}, (_, i) => headers['X-Meter-Media-' + i]).join('');
      assert.deepEqual(JSON.parse(Buffer.from(payload, 'base64').toString()), expected);
      return { status: 200, body: { milliseconds } };
    },
  };
}
test('canvas media fields map to upstream roles exactly once', t => {
  const refs = { images: ['https://media.example/i.jpg'], videos: ['https://media.example/v.mp4'], audios: ['https://media.example/a.mp3'] };
  const input = prepare({ ...request, ...refs, ratio: 'adaptive', omni_reference_task_type: 'extend', generate_audio: false, watermark: false });
  meter(t, 4670, refs.videos);
  const { body, url, action } = plugin.buildSubmitRequest(input);
  assert.equal(url, 'https://api.mai-token.com/v1/videos');
  assert.deepEqual(body.content.map(item => item.role || item.type), ['text', 'reference_image', 'reference_video', 'reference_audio']);
  assert.equal(body.omni_reference_task_type, 'extend');
  assert.equal(body.generate_audio, false);
  assert.equal(body.watermark, false);
  assert.deepEqual(plugin.extractUsage({ ...input, action }), { resolution: '720p', seconds: 10 });
  const framed = prepare({ ...request, start_frame: refs.images, end_frame: refs.images });
  assert.deepEqual(plugin.buildSubmitRequest(framed).body.content.map(item => item.role || item.type), ['text','first_frame','last_frame']);
  assert.deepEqual(plugin.extractUsage(framed), { resolution: '720p', seconds: 5 });
});
test('multiple video URLs are metered together and client estimates cannot replace the measured total', t => {
  const urls = ['https://media.example/one.mp4?' + 'a'.repeat(4096), 'https://media.example/two.mov'];
  const input = prepare({ ...request, content: urls.map(url => ({ type: 'video_url', video_url: { url } })),
    action: 'image_to_video-ref-1', input_video_duration: 1 });
  meter(t, 12500, urls);
  const { action, body } = plugin.buildSubmitRequest(input);
  assert.equal(body.input_video_duration, undefined);
  assert.equal(body.action, undefined);
  assert.deepEqual(plugin.extractUsage({ ...input, action }), { resolution: '720p', seconds: 18 });
  assert.deepEqual(plugin.extractUsage({ ...input, action, usagePurpose: 'billing_ratios' }), { seconds: 18 });
  assert.throws(() => plugin.extractUsage(input), /measured/);
  assert.throws(() => plugin.extractUsage({ ...input, action: 'image_to_video-ref-91' }), /measured/);
});
test('invalid measurements stop submission', t => {
  const videos = ['https://media.example/ref.mp4'];
  const input = prepare({ ...request, videos });
  meter(t, 5000, videos);
  for (const ms of [0, -5, 1.2, Infinity, '2000', 46000, undefined]) {
    globalThis.utils.fetch = () => ({ status: 200, body: { milliseconds: ms } });
    assert.throws(() => plugin.buildSubmitRequest(input), /Invalid parameter: .*未提交生成，未扣费/);
  }
  globalThis.utils.fetch = () => ({ status: 503, body: { milliseconds: 5000 } });
  assert.throws(() => plugin.buildSubmitRequest(input), /暂时无法检测/);
  globalThis.utils.fetch = () => { throw Error('timed out https://private.example/?token=secret'); };
  assert.throws(() => plugin.buildSubmitRequest(input), err =>
    err.message.includes('未提交生成，未扣费') && !/secret|timed out|private/.test(err.message));
  const id = 'a13a33d5-4941-43e5-92f2-956add581524';
  globalThis.utils.fetch = ({headers}) => {
    assert.equal(headers['X-Meter-Submission'], id);
    return {status:422, body:{error:'deadline'}};
  };
  assert.throws(() => plugin.buildSubmitRequest({...input, requestHeaders:{'Idempotency-Key':id}}), /耗时过长.*检测编号/);
  globalThis.utils.fetch = () => ({status:200, body:{milliseconds:45000}});
  assert.equal(plugin.buildSubmitRequest(input).action, 'image_to_video-ref-45');
});
test('invalid requests and duplicate references are rejected', () => {
  for (const patch of [{ resolution: '4k' }, { duration: 46 }, { duration: -1 }, { ratio: 'adaptive' }, { draft: true },
    { end_frame: ['https://media.example/i'] }, { audios: ['https://media.example/a'] }, { omni_reference_task_type: 'extend' },
    { images: ['https://media.example/i'], start_frame: ['https://media.example/i'] }]) assert.throws(() => prepare({ ...request,...patch }));
});
test('actual MAI usage replaces reservation, download is credentialless', () => {
  const response = { id: 'task_mock', status: 'completed', resolution: '720p', seconds: 5, video_url: 'https://cdn.example/video.mp4',
    usage: { billing_seconds: 10, output_video_duration: 5, input_video_duration: 5 } };
  const task = { ...ctx, taskId: response.id };
  assert.equal(plugin.parseTaskResult(task, response).status, 'SUCCESS');
  assert.deepEqual(plugin.extractUsageOnComplete(task, {}, response), { seconds: 10 });
  assert.deepEqual(plugin.extractUsageOnComplete(task, {}, { usage: { output_video_duration: 5, input_video_duration: 4.67 } }), { seconds: 10 });
  assert.equal(plugin.parseTaskResult(task, { ...response, usage: {} }).status, 'UNKNOWN');
  assert.equal(plugin.parseTaskResult(task, { ...response, id: 'task_other' }).status, 'UNKNOWN');
  assert.deepEqual(plugin.buildContentRequest({ ...ctx, data: response, artifactKey: 'video', clientRequest: {method: 'GET'} }),
    {url:response.video_url,method:'GET',credentialless:true});
});
