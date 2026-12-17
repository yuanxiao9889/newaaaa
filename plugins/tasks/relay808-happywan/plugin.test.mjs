import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createHmac } from 'node:crypto';
import * as plugin from './plugin.js';
import * as mai from '../mai-happywan/plugin.js';

const model = 'happywan';
const upstreamModel = 'happywan-官key';
const baseUrl = 'https://api.808relay.com';
const video = 'https://media.example/video.mp4';
const image = 'https://media.example/first.jpg';
const audio = 'https://media.example/audio.wav';
const ctx = { model, upstreamModel, baseUrl, apiKey: 'test-key' };
function prepare(input, driver = plugin) {
  const value = { model, prompt: 'Use @图1', ...input };
  const intent = driver.protocols.openai_video.decodeRequest({ model, operation: 'create', body: { kind: 'json', value } });
  return { ...ctx, requestBody: intent.requestBody, action: intent.action };
}

test('maps only the upstream identity and preserves public defaults, frames and explicit false', () => {
  const input = prepare({ start_frame: [image], end_frame: image, generate_audio: false, watermark: false });
  const request = plugin.buildSubmitRequest(input);
  assert.equal(request.url, baseUrl + '/v1/videos');
  assert.deepEqual(request.body, { model: upstreamModel, prompt: 'Use @图1', first_frame_url: image,
    last_frame_url: image, seconds: 5, resolution: '720p', aspect_ratio: '16:9', generate_audio: false });
  assert.deepEqual(plugin.extractUsage(input), { seconds: 5, resolution: '720p' });
  assert.throws(() => plugin.buildSubmitRequest({ ...input, upstreamModel: model }), /mapping/);
  for (const duration of [2, '45']) {
    const task = prepare({ duration, ratio: '9:16', resolution: '480p' });
    assert.equal(plugin.buildSubmitRequest(task).body.seconds, +duration);
    assert.equal(plugin.extractUsage(task).seconds, +duration);
  }
});

test('bounds quantities, aliases and reference combinations before sending', () => {
  for (const input of [{ seconds: 1 }, { duration: -1 }, { seconds: 46 }, { seconds: 1.5 }, { seconds: [4] },
    { duration: 4, seconds: 5 }, { n: 2 }, { resolution: '4k' }, { images: Array(50).fill(image), videos: [video] },
    { videos: Array(11).fill(video) }, { images: [image], image_url: image }, { end_frame: image },
    { first_frame_url: image, audios: [audio] }, { audio_urls: [audio] }, { image_url: 'http://example.org/a' }]) {
    assert.throws(() => prepare(input));
  }
  for (const input of [{ videos: [video], ratio: 'adaptive' }, { videos: [video], omni_reference_task_type: 'extend' },
    { videos: [video], omni_reference_task_type: 'edit' }, { seed: 0 }, { watermark: true }]) {
    assert.throws(() => prepare(input));
    assert.doesNotThrow(() => prepare(input, mai));
  }
});

test('measures the exact video list once and checks 30s before rounding', t => {
  const prior = globalThis.utils;
  t.after(() => { if (prior === undefined) delete globalThis.utils; else globalThis.utils = prior; });
  let milliseconds = 12500;
  globalThis.utils = {
    uuid: () => 'fixture', base64: text => Buffer.from(text).toString('base64'),
    hmacSHA256: (value, key) => createHmac('sha256', key).update(value).digest('hex'),
    fetch({ headers }) {
      assert.equal(headers.Authorization, undefined);
      assert.deepEqual(JSON.parse(Buffer.from(headers['X-Meter-Media-0'], 'base64').toString()), [video, video]);
      return { status: 200, body: { milliseconds } };
    },
  };
  const task = prepare({ content: [{ type: 'text', text: ' @视频1' },
    { type: 'image_url', role: 'reference_image', image_url: { url: image } }],
    reference_videos: [video, video], audios: [audio], duration: 45, input_video_duration: 1, action: 'image_to_video-ref-1' });
  const { body, action } = plugin.buildSubmitRequest(task);
  assert.deepEqual(body, { model: upstreamModel, prompt: 'Use @图1 @视频1', image_urls: [image], video_urls: [video, video],
    audio_urls: [audio], seconds: 45, resolution: '720p', aspect_ratio: '16:9' });
  assert.deepEqual(plugin.extractUsage({ ...task, action }), { seconds: 58, resolution: '720p' });
  assert.throws(() => plugin.extractUsage(task), /measured/);
  milliseconds = 30000;
  assert.equal(plugin.extractUsage({ ...task, action: plugin.buildSubmitRequest(task).action }).seconds, 75);
  for (milliseconds of [30001, Infinity, 0, -1, '2500']) assert.throws(() => plugin.buildSubmitRequest(task), /未扣费/);
});

test('808 queued receipt and URL-only completion work without MAI usage or CDN credentials', () => {
  const id = 'task_realistic';
  const receipt = { id, task_id: id, status: 'queued', object: 'video', model: upstreamModel, progress: 0 };
  const parsed = plugin.parseSubmitResponse(ctx, { statusCode: 200, body: receipt });
  assert.equal(parsed.taskId, id);
  const task = { ...ctx, taskId: id };
  assert.equal(plugin.buildQueryRequest(task).url, baseUrl + '/v1/videos/' + id);
  assert.equal(plugin.parseTaskResult(task, { id, status: 'in_progress', progress: 30 }).progress, '30%');
  const done = { id, model: upstreamModel, status: 'completed', progress: 100, url: video };
  assert.equal(plugin.parseTaskResult(task, done).status, 'SUCCESS');
  assert.equal(mai.parseTaskResult(task, done).status, 'UNKNOWN');
  for (const patch of [{ id: 'task_other' }, { task_id: 'task_other' }, { status: 'maybe' }, { url: undefined },
    { url: video + '?key=test-key' }, { url: 'https://user@cdn.example/file' }]) {
    assert.equal(plugin.parseTaskResult(task, { ...done, ...patch }).status, 'UNKNOWN');
  }
  assert.equal(plugin.parseTaskResult(task, { id, status: 'failed', error: { message: 'failed test-key' } }).reason, 'failed [redacted]');
  assert.deepEqual(plugin.buildContentRequest({ ...task, data: done, artifactKey: 'video', clientRequest: { method: 'GET' } }),
    { url: video, method: 'GET', credentialless: true });
  assert.deepEqual(plugin.protocols.openai_video.render({}, { status: 'SUCCESS', data: done }), {});
});
