import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { test } from 'node:test';
import * as plugin from './plugin.js';

const model = 'seed-audio-1.5';
const tokenmeiModel = 'doubao-seed-audio-1.5-261128';
const reading = { model, scenario: 'text-reading', prompt: '你好', voice_id: '6954271730848240136' };
const dub = { model, scenario: 'omni-dubbing', prompt: 'Narrate the scene' };
const ctx = { model, upstreamModel: model, baseUrl: 'https://api.mai-token.com/v1', apiKey: 'fixture', taskId: 'upstream-1' };
const completed = { code: 200, data: { task_id: ctx.taskId, status: 'completed', result: {
  audios: [{ url: 'https://cdn.example/audio.mp3', duration: 13.06 }],
} } };

test('retains the MAI validation reason in the task log and native status response', () => {
  const message = 'The request parameters are invalid. An audio input is 1.501 seconds long; the minimum allowed duration is 2 seconds.';
  const failed = { code: 200, data: { task_id: ctx.taskId, status: 'failed', error: { message } } };
  const result = plugin.parseTaskResult(ctx, failed, { status: 200 });
  assert.deepEqual(result, { status: 'FAILURE', reason: message });
  assert.equal(plugin.native.status({}, { task_id: 'local', status: result.status, fail_reason: result.reason }).error.message, message);
  assert.equal(plugin.parseTaskResult(ctx, { code: 200, data: { task_id: ctx.taskId, status: 'failed' } }).reason, 'Seed Audio generation failed');
  assert.equal(plugin.parseTaskResult(ctx, failed, { status: 503 }).status, 'UNKNOWN');
  assert.equal(plugin.parseTaskResult({ ...ctx, taskId: 'different' }, failed).status, 'UNKNOWN');
  const reject = error => plugin.parseSubmitResponse(ctx, { statusCode: 200, body: { code: 400, error } });
  assert.throws(() => reject({ message }), { message });
  assert.throws(() => reject({ message: 'Invalid https://cdn.example/a?token=secret for Bearer fixture' }),
    { message: 'Invalid [redacted] for Bearer [redacted]' });
});

test('both scenarios preserve strings, media combinations and Unicode budgets', () => {
  const submit = input => plugin.buildSubmitRequest({ ...ctx, requestBody: input });
  const first = submit(reading);
  assert.deepEqual(first.body, reading);
  assert.equal(first.headers.Authorization, 'Bearer fixture');
  assert.equal(first.url, 'https://api.mai-token.com/v1/audio/generations');
  const media = { ...dub, audio_urls: Array(6).fill('https://public.example/a.mp3'), video_urls: ['https://public.example/v.mp4'] };
  for (const input of [{ ...reading, voice_id: 123 }, { ...reading, prompt: '😀'.repeat(301) },
    { ...reading, image_urls: ['https://public.example/i'] }, { ...dub, audio_urls: ['file:///x'] },
    { ...media, image_urls: ['https://public.example/i'] }, { ...media, video_urls: Array(2).fill(media.video_urls[0]) },
    { ...media, audio_urls: Array(7).fill(media.audio_urls[0]) }, { ...dub, prompt: '😀'.repeat(10001) }]) {
    assert.throws(() => submit(input));
  }
  assert.equal(submit({ ...reading, prompt: '😀'.repeat(300) }).body.prompt.length, 600);
  assert.equal(submit({ ...dub, prompt: '声'.repeat(10000) }).body.prompt.length, 10000);
  for (const body of [reading, dub]) {
    const intent = plugin.native.generate({ body: { kind: 'json', value: body } });
    const estimate = plugin.extractUsage({ requestBody: intent.requestBody });
    const actual = plugin.extractUsageOnComplete(ctx, { status: 'SUCCESS' }, completed);
    assert.deepEqual(estimate, { seconds: Math.ceil(body.prompt.length / 4), has_video: false });
    assert.deepEqual({ ...estimate, ...actual }, { seconds: 14, has_video: false });
  }
});

test('video dubbing reserves measured reference seconds and settles measured audio seconds', (t) => {
  const video = 'https://public.example/video.mp4';
  const sign = (data, key) => createHmac('sha256', key).update(data).digest('hex');
  let milliseconds = 3201;
  let status = 200;
  let probes = 0;
  const previous = globalThis.utils;
  t.after(() => { if (previous === undefined) delete globalThis.utils; else globalThis.utils = previous; });
  globalThis.utils = {
    uuid: () => '34b73c04-e855-435f-bdc9-4fe124f409ad',
    hmacSHA256: sign, base64: value => Buffer.from(value).toString('base64'),
    fetch({ url, method, headers }) {
      probes++;
      assert.equal(url, 'http://seed-audio-reference-meter-v2:8040/v1/durations');
      assert.equal(headers['X-Meter-Trace'], globalThis.utils.uuid());
      assert.equal(headers.Authorization, undefined);
      assert.equal(method, 'GET');
      const payload = headers['X-Meter-Media-0'];
      assert.deepEqual(JSON.parse(Buffer.from(payload, 'base64')), [video]);
      assert.equal(headers['X-Meter-Signature'], sign(headers['X-Meter-Time'] + '.' + payload, sign('mai-seed-audio/media-duration/v1', ctx.apiKey)));
      return { status, body: { milliseconds } };
    },
  };
  for (const [length, ms, reserved] of [[1, 3201, 4], [5544, 3201, 4], [10000, 24000, 24]]) {
    milliseconds = ms;
    const input = { ...dub, prompt: '声'.repeat(length), video_urls: [video], audio_urls: ['https://public.example/a.mp3'] };
    const intent = plugin.native.generate({ body: { kind: 'json', value: { ...input, seconds: 999, action: 'omni-dubbing-seconds-999' } } });
    const context = { ...ctx, requestBody: intent.requestBody, action: intent.action };
    assert.throws(() => plugin.extractUsage(context), /Missing measured/);
    const request = plugin.buildSubmitRequest(context);
    assert.deepEqual(request.body, input);
    const estimate = plugin.extractUsage({ ...context, action: request.action });
    assert.deepEqual(estimate, { seconds: reserved, has_video: true });
    assert.deepEqual({ ...estimate, ...plugin.extractUsageOnComplete(ctx, { status: 'SUCCESS' }, completed) }, { seconds: 14, has_video: true });
    assert.deepEqual(plugin.extractUsageOnComplete(ctx, { status: 'FAILURE' }, {}), {});
  }
  assert.equal(probes, 3);
  const mapped = { ...ctx, upstreamModel: tokenmeiModel, baseUrl: 'https://tokenmei.com',
    requestBody: { ...dub, video_urls: [video], audio_urls: ['https://public.example/voice.mp3'] } };
  const request = plugin.buildSubmitRequest(mapped);
  assert.equal(request.url, 'https://tokenmei.com/v1/audio/generations');
  assert.deepEqual(request.body, { model: tokenmeiModel, input: dub.prompt, mode: 'reference_video',
    response_format: 'mp3', include: ['subtitles.srt'], video_url: video, audio_urls: mapped.requestBody.audio_urls });
  assert.deepEqual(plugin.extractUsage({ ...mapped, action: request.action }), { seconds: 24, has_video: true });
  for (const [code, ms] of [[422, 5000], [200, null], [200, 0], [200, 3600001]]) {
    status = code;
    milliseconds = ms;
    assert.throws(() => plugin.buildSubmitRequest({ ...ctx, requestBody: { ...dub, video_urls: [video] } }), /Invalid parameter: .*未提交生成，未扣费/);
  }
  const input = { ...ctx, requestBody: { ...dub, video_urls: [video] } };
  globalThis.utils.fetch = () => ({status: 422, body: {error: 'deadline'}});
  assert.throws(() => plugin.buildSubmitRequest(input), /耗时过长.*检测编号/);
  globalThis.utils.fetch = () => { throw Error('timed out https://private.example/?token=secret'); };
  assert.throws(() => plugin.buildSubmitRequest(input), err =>
    err.message.includes('未提交生成，未扣费') && !/timed out|secret|private/.test(err.message));
  assert.deepEqual(plugin.buildSubmitRequest({...ctx, requestBody: reading}).body, reading);
});

test('TokenMei maps voice and references and uses a single downloadable result for both receipt and lookup', () => {
  const mapped = { ...ctx, baseUrl: 'https://tokenmei.com/v1', upstreamModel: tokenmeiModel, taskId: 'aud_123' };
  const submit = requestBody => plugin.buildSubmitRequest({ ...mapped, requestBody }).body;
  assert.deepEqual(submit(reading), { model: tokenmeiModel, input: reading.prompt, voice: reading.voice_id,
    mode: 'text', response_format: 'mp3', include: ['subtitles.srt'] });
  const image = submit({ ...dub, image_urls: ['https://public.example/image.png'] });
  assert.equal(image.mode, 'reference');
  assert.equal(image.image_url, 'https://public.example/image.png');
  assert.throws(() => submit({ model: 'seed-tts-3.0', voice_id: reading.voice_id, prompt: '你好' }));
  const url = 'https://cdn.example/audio.mp3';
  const body = { id: mapped.taskId, model: tokenmeiModel, object: 'audio.generation', audio: { url }, usage: { seconds: 5.6 } };
  const receipt = plugin.parseSubmitResponse(mapped, { statusCode: 200, body });
  assert.equal(receipt.immediate.status, 'SUCCESS');
  assert.deepEqual(plugin.extractUsageOnComplete(mapped, receipt.immediate, receipt.taskData), { seconds: 6 });
  assert.deepEqual(plugin.native.status({}, { task_id: 'local', status: 'SUCCESS', data: receipt.taskData }),
    { task_id: 'local', status: 'succeeded', result: { duration: 5.6 } });
  assert.deepEqual(plugin.buildContentRequest({ ...mapped, artifactKey: 'audio', upstreamTaskId: mapped.taskId, data: receipt.taskData }),
    { method: 'GET', url, credentialless: true });
  assert.deepEqual(plugin.parseSubmitResponse(mapped, { statusCode: 200, headers: { 'X-Request-Id': [mapped.taskId] } }),
    { taskId: mapped.taskId });
  assert.equal(plugin.buildQueryRequest(mapped).url, 'https://tokenmei.com/v1/tasks/aud_123');
  const task = { ...body, status: 'completed', url };
  assert.equal(plugin.parseTaskResult(mapped, task).status, 'SUCCESS');
  for (const extra of [{ id: 'aud_other' }, { usage: { seconds: 3601 } }, { usage: { seconds: 0 } }, { url: 'file:///audio' }]) {
    assert.equal(plugin.parseTaskResult(mapped, { ...task, ...extra }).status, 'UNKNOWN');
  }
});

test('maps upstream receipts and status to the canvas contract, then serves authenticated artifacts', () => {
  const receipt = plugin.parseSubmitResponse(ctx, { statusCode: 200, body: { code: 200, data: [{ task_id: ctx.taskId }] } });
  assert.equal(receipt.taskId, ctx.taskId);
  assert.throws(() => plugin.parseSubmitResponse(ctx, { statusCode: 200, body: { code: 200, data: [] } }));
  assert.equal(plugin.buildQueryRequest(ctx).url, 'https://api.mai-token.com/v1/audio/tasks/upstream-1');
  assert.deepEqual(plugin.native.created({}, { task_id: 'local-1' }), { task_id: 'local-1', status: 'submitted' });
  for (const [remote, state] of [['pending', 'QUEUED'], ['processing', 'IN_PROGRESS'], ['failed', 'FAILURE'], ['completed', 'SUCCESS']]) {
    const body = { ...completed, data: { ...completed.data, status: remote } };
    assert.equal(plugin.parseTaskResult(ctx, body, { status: 200 }).status, state);
  }
  assert.equal(plugin.parseTaskResult({ ...ctx, taskId: 'another' }, completed).status, 'UNKNOWN');
  assert.equal(plugin.parseTaskResult(ctx, { code: 200, data: { status: 'completed', task_id: ctx.taskId } }).status, 'UNKNOWN');
  const task = { task_id: 'local-1', status: 'SUCCESS', data: completed };
  assert.deepEqual(plugin.native.status({}, task), { task_id: 'local-1', status: 'succeeded', result: { duration: 13.06 } });
  assert.equal(plugin.listArtifacts(task)[0].key, 'audio');
  const download = plugin.buildContentRequest({ ...ctx, artifactKey: 'audio', upstreamTaskId: ctx.taskId, data: completed });
  assert.equal(download.credentialless, true);
  assert.equal(download.headers, undefined);
  assert.equal(download.url, completed.data.result.audios[0].url);
});

test('Seed TTS bills started thousand-character blocks and submits the three supported fields', () => {
  const model = 'seed-tts-3.0';
  for (const length of [1, 1000, 1001, 10000]) {
    const requestBody = { model, prompt: '😀'.repeat(length), voice_id: reading.voice_id };
    const context = { ...ctx, model, upstreamModel: model, requestBody };
    assert.deepEqual(plugin.buildSubmitRequest(context).body, requestBody);
    assert.equal(plugin.native.generate({ body: { kind: 'json', value: requestBody } }).model, model);
    assert.deepEqual(plugin.extractUsage(context), { thousand_characters: Math.ceil(length / 1000) });
    assert.deepEqual(plugin.extractUsageOnComplete(context, { status: 'SUCCESS' }, completed), {});
  }
  for (const extra of [{ scenario: 'text-reading' }, { audio_urls: [] }, { image_urls: [] }, { video_urls: [] },
    { prompt: '声'.repeat(10001) }, { voice_id: '' }]) {
    assert.throws(() => plugin.native.generate({ body: { kind: 'json', value: { model, prompt: 'test', voice_id: reading.voice_id, ...extra } } }));
  }
});
