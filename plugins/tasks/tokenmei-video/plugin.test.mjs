import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const bytes = await readFile(new URL('./plugin.js', import.meta.url));
const api = await import('data:text/javascript;base64,' + bytes.toString('base64'));
const model = '全能视频2.5-301010-sss';
const ctx = { model, baseUrl: 'https://api.example/v1/', apiKey: 'test-channel-key' };
const request = { model, prompt: 'A scene', seconds: '5', ratio: '9:16' };
const decode = data => api.protocols.openai_video.decodeRequest({ operation: 'create', model, body: { kind: 'json', value: data } });

for (const size of ['480', '720']) {
  test(size + '-s accepts the desktop and V6K reference formats with the same duration, price facts and mapping', async () => {
    const peerBytes = await readFile(new URL('../v6k-seedance25-seconds/plugin.js', import.meta.url));
    const peer = await import('data:text/javascript;base64,' + peerBytes.toString('base64'));
    const model = '全能视频2.5-301010-' + size + '-s';
    const raw = { model, prompt: 'Follow the references', ratio: '9:16', seconds: 12,
      omni_reference_task_type: 'reference', content: ['image', 'video', 'audio', 'image'].map((type, i) => ({
        type: type + '_url', role: 'reference_' + type, [type + '_url']: { url: 'https://media.example/' + i },
      })) };
    const context = value => ({ operation: 'create', model, body: { kind: 'json', value } });
    const driver = { ...ctx, model, upstreamModel: 'seedance2.5-gz' };
    for (const decoder of [api, peer]) {
      const intent = decoder.protocols.openai_video.decodeRequest(context(raw));
      const request = { ...driver, requestBody: intent.requestBody };
      assert.deepEqual(api.buildSubmitRequest(request).body, { model: driver.upstreamModel,
        prompt: raw.prompt, duration: 12, ratio: raw.ratio, resolution: size + 'p',
        reference_images: ['https://media.example/0', 'https://media.example/3'],
        reference_videos: ['https://media.example/1'], reference_audio: ['https://media.example/2'] });
      assert.deepEqual(api.extractUsage(request), { seconds: 12, resolution: size + 'p' });
    }
    for (const patch of [{ resolution: '1080p' }, { resolution: size === '480' ? '720p' : '480p' }, { duration: 13 },
      { ratio: 'adaptive' }, { referenceImages: ['https://media.example/other'] }, { seconds: 31 },
      { content: [raw.content[0], { ...raw.content[0], role: 'reference_video' }] }]) {
      assert.throws(() => api.protocols.openai_video.decodeRequest(context({ ...raw, ...patch })));
    }
  });
}

for (const [sharedModel, upstreamModel] of [
  ['全能视频2.5-301010-720-聚合', 'seedance2.5-720p-Pro-mo'],
  ['全能视频2.5-30-720', 'Seedance2.5-JmTT-超强稳定'],
  ['全能视频2.5-30-720', 'seedance2.5-720p-SvipTT'],
]) {
  test(sharedModel + ' keeps its client identity when mapped to ' + upstreamModel, () => {
    assert.ok(api.meta.models.includes(sharedModel));
    const input = { ...request, model: sharedModel, videos: ['https://media.example/v'] };
    const decodeShared = body => api.protocols.openai_video.decodeRequest({
      operation: 'create', model: sharedModel, body: { kind: 'json', value: body },
    });
    const intent = decodeShared(input);
    assert.equal(intent.model, sharedModel);
    assert.equal(intent.action, 'image_to_video');
    const driver = { ...ctx, model: sharedModel, upstreamModel, requestBody: intent.requestBody };
    assert.deepEqual(api.buildSubmitRequest(driver).body, {
      model: driver.upstreamModel, prompt: input.prompt, duration: 5, ratio: '9:16',
      resolution: '720p', reference_videos: input.videos,
    });
    assert.deepEqual(api.extractUsage(driver), { seconds: 5, resolution: '720p' });
    for (const resolution of ['480p', '1080p']) {
      assert.throws(() => decodeShared({ ...input, resolution }), /Resolution must be 720p/);
    }
  });
}

test('SvipTT accepts short 720p clips without changing other channel limits', () => {
  const model = '全能视频2.5-30-720';
  const upstreamModel = 'seedance2.5-720p-SvipTT';
  const image = 'https://media.example/image';
  const decodeClip = fields => api.protocols.openai_video.decodeRequest({
    operation: 'create', model, body: { kind: 'json', value: { model, prompt: 'A scene', ...fields } },
  }).requestBody;
  for (const fields of [{ duration: 4 }, { seconds: '4', images: Array(9).fill(image) }, { duration: 30 }]) {
    const driver = { ...ctx, model, upstreamModel, requestBody: decodeClip(fields) };
    const seconds = fields.duration ?? 4;
    const built = api.buildSubmitRequest(driver);
    assert.equal(built.body.model, upstreamModel);
    assert.equal(built.body.duration, seconds);
    assert.deepEqual(api.extractUsage(driver), { seconds, resolution: '720p' });
    const parsed = api.parseSubmitResponse(driver, { statusCode: 200, body: { id: 'video_fixture', status: 'queued' } });
    assert.equal(parsed.taskData.seconds, String(seconds));
  }
  assert.equal(decodeClip({}).duration, 5);
  for (const fields of [{ duration: 3 }, { duration: 31 }, { duration: 4.5 }, { duration: 4, seconds: 5 },
    { duration: 4, images: Array(10).fill(image) }, { duration: 4, reference_videos: [image] },
    { duration: 4, audios: [image] }]) {
    assert.throws(() => decodeClip(fields));
  }
  const legacy = { ...ctx, model, upstreamModel: 'Seedance2.5-JmTT-超强稳定', requestBody: decodeClip({ duration: 4 }) };
  assert.throws(() => api.extractUsage(legacy), /5 to 30/);
  assert.throws(() => api.buildSubmitRequest(legacy), /5 to 30/);
});

for (const resolution of ['480p', '720p', '1080p']) {
  test(resolution + ' uses the currently mapped ID and exact output usage', () => {
    const { requestBody } = decode({ ...request, resolution, images: ['https://media.example/i'],
      videos: ['https://media.example/v'], audios: ['https://media.example/a'] });
    for (const upstreamModel of ['original-id', 'renamed-model']) {
      const built = api.buildSubmitRequest({ ...ctx, upstreamModel, requestBody });
      assert.equal(built.url, 'https://api.example/v1/videos');
      assert.deepEqual(built.body, { model: upstreamModel, prompt: request.prompt, duration: 5, resolution, ratio: '9:16',
        reference_images: ['https://media.example/i'], reference_videos: ['https://media.example/v'], reference_audio: ['https://media.example/a'] });
      assert.deepEqual(api.extractUsage({ ...ctx, requestBody }), { seconds: 5, resolution });
    }
  });
}
test('frame roles survive dispatch and invalid requests fail before submission', () => {
  const url = 'https://media.example/frame';
  const { requestBody } = decode({ ...request, start_frame: [url], end_frame: [url + '2'] });
  assert.equal(requestBody.first_frame, url);
  assert.equal(requestBody.last_frame, url + '2');
  for (const patch of [{ resolution: '4k' }, { duration: 4 }, { duration: 31 }, { duration: 5.5 },
    { images: Array(31).fill(url) }, { start_frame: [url], videos: [url] }, { end_frame: [url] }, { model: 'other' }]) {
    assert.throws(() => decode({ ...request, ...patch }));
  }
});
test('status requires the same task and a deliverable URL; failure is redacted', () => {
  const id = 'video_fixture', context = { ...ctx, taskId: id };
  const poll = patch => api.parseTaskResult(context, { id, ...patch }, { status: 200 });
  assert.equal(api.buildQueryRequest(context).url, 'https://api.example/v1/tasks/' + id);
  assert.equal(poll({ status: 'in_progress', progress: 85 }).progress, '85%');
  assert.equal(poll({ status: 'completed' }).status, 'UNKNOWN');
  assert.equal(poll({ id: 'video_other', status: 'completed', url: 'https://cdn.example/v' }).status, 'UNKNOWN');
  assert.equal(poll({ status: 'completed', url: 'https://cdn.example/v' }).status, 'SUCCESS');
  assert.deepEqual(poll({ status: 'failed', error: ctx.apiKey }), { status: 'FAILURE', reason: '[redacted]' });
});
