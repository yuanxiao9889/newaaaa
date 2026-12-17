import assert from 'node:assert/strict';
import { test } from 'node:test';
import * as driver from './plugin.js';

const kling = 'kling-4.5-preview', pix = 'pixverse-v7';
const photo = 'https://media.example/first.jpg', movie = 'https://media.example/video.mp4';
function prepare(model, input, upgrade = false) {
  const value = { model, ...(upgrade ? {} : { prompt: 'A boat' }), ...input };
  const intent = driver.protocols.openai_video.decodeRequest({ model, operation: 'create', body: { kind: 'json', value } });
  return { ...intent, baseUrl: 'https://api.mai-token.com', apiKey: 'fixture' };
}
test('Kling converts canvas frames and 480p to a draft, leaving audio off when requested', () => {
  const ctx = prepare(kling, { start_frame: [photo], end_frame: [photo], resolution: '480p', generate_audio: false, duration: 4 });
  assert.deepEqual(driver.buildSubmitRequest(ctx).body, { model: kling, prompt: 'A boat', first_frame: photo, last_frame: photo,
    resolution: '480p', duration: 4, ratio: '16:9', draft: true, generate_audio: false, watermark: false });
  assert.deepEqual(driver.extractUsage(ctx), { seconds: 4, resolution: '480p' });
  assert.equal(driver.buildSubmitRequest(prepare(kling, { duration: 45 })).body.draft, false);
  for (const bad of [{ duration: 46 }, { draft: true, resolution: '1080p' }, { resolution: '720p' },
    { end_frame: photo }, { videos: [movie] }, { ratio: 'adaptive' }]) assert.throws(() => prepare(kling, bad));
});
test('draft upgrade requires a resolved successful draft and inherits the original duration', () => {
  const ctx = prepare(kling, { draft_task_id: 'task_public' }, true);
  assert.deepEqual(ctx.originTaskIds, ['task_public']);
  assert.throws(() => driver.buildSubmitRequest(ctx));
  ctx.originTasks = [{ taskId: 'task_public', upstreamTaskId: 'task_private', status: 'SUCCESS',
    data: { model: kling, draft: true, seconds: '12' } }];
  assert.deepEqual(driver.buildSubmitRequest(ctx).body, { model: kling, resolution: '1080p', draft_task_id: 'task_private' });
  assert.deepEqual(driver.extractUsage(ctx), { seconds: 12, resolution: '1080p' });
  ctx.originTasks[0].data = { model: kling, resolution: '480p', usage: { output_video_duration: 4, billing_seconds: 4 } };
  assert.deepEqual(driver.extractUsage(ctx), { seconds: 4, resolution: '1080p' });
  ctx.originTasks[0].data.resolution = '1080p';
  assert.throws(() => driver.buildSubmitRequest(ctx));
  assert.throws(() => prepare(kling, { draft_task_id: 'task_public', duration: 4 }, true));
});
test('PixVerse video-v1 translates mixed references, using measured input then actual billed seconds', () => {
  const ctx = prepare(pix, { images: [photo], videos: [movie], audios: ['https://media.example/a.wav'], duration: 60, resolution: '2k', ratio: '3:2' });
  assert.equal(ctx.requestBody.contract_version, 'video-v1');
  assert.deepEqual(ctx.requestBody.references.map(r => r.role), ['reference_image', 'reference_video', 'reference_audio']);
  assert.throws(() => driver.extractUsage(ctx));
  assert.deepEqual(driver.extractUsage({ ...ctx, action: 'image_to_video-ref-7' }), { seconds: 67, resolution: '2k' });
  assert.deepEqual(driver.extractUsageOnComplete(ctx, {}, { usage: { billing_seconds: 66, output_video_duration: 59 } }), { seconds: 66 });
  for (const value of [91, -1, 0, 4.5, 'Infinity']) assert.deepEqual(driver.extractUsageOnComplete(ctx, {}, { usage: { billing_seconds: value } }), {});
  for (const bad of [{ start_frame: photo, images: [photo] }, { videos: Array(6).fill(movie) }, { audios: [movie] },
    { duration: 61 }, { end_frame: photo }, { images: ['http://example.org/img'] }]) assert.throws(() => prepare(pix, bad));
});
test('no quantity bypass or conflicting parameters', () => {
  for (const model of [kling, pix]) for (const bad of [{ n: 2 }, { duration: 4, seconds: 5 }, { metadata: { duration: 60 } },
    { seconds: -1 }, { duration: false }, { duration: 0 }, { duration: 4.1 }, { duration: 1e30 }]) assert.throws(() => prepare(model, bad));
});
test('polls stay on the accepted task and signed media is requested without credentials', () => {
  const ctx = { ...prepare(pix, {}), taskId: 'task_one' };
  const data = { task_id: ctx.taskId, status: 'completed', result: { url: movie } };
  assert.equal(driver.parseTaskResult(ctx, data).status, 'SUCCESS');
  assert.equal(driver.parseTaskResult(ctx, { ...data, id: 'task_other' }).status, 'UNKNOWN');
  assert.equal(driver.parseTaskResult(ctx, { ...data, status: 'unknown' }).status, 'UNKNOWN');
  assert.equal(driver.parseTaskResult(ctx, { ...data, status: 'failed' }).status, 'FAILURE');
  assert.deepEqual(driver.buildContentRequest({ ...ctx, data, clientRequest: { method: 'GET' }, artifactKey: 'video' }),
    { url: movie, method: 'GET', credentialless: true });
});
