import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

const source = await readFile(new URL('./plugin.js', import.meta.url));
const plugin = await import('data:text/javascript;base64,' + source.toString('base64'));
const refs = ['image', 'video', 'audio'].map(type => ({
  type, role: 'reference_' + type, source: 'https://media.example/' + type,
}));
const content = refs.map(({ type, role, source }) => ({
  type: type + '_url', role, [type + '_url']: { url: source },
}));

for (const size of ['480', '720']) {
  test(size + 'p routes the shared desktop request through the MAI video-v1 contract', () => {
    const model = '全能视频2.5-301010-' + size + '-s';
    const upstreamModel = 'sdtj-2.5-' + size + 'p';
    const request = { model, prompt: 'Follow the references', seconds: 12, ratio: '9:16',
      content, omni_reference_task_type: 'reference' };
    const decode = value => plugin.protocols.openai_video.decodeRequest({
      operation: 'create', model, body: { kind: 'json', value },
    });
    const ctx = { model, upstreamModel, baseUrl: plugin.meta.baseUrl, apiKey: 'fixture', requestBody: decode(request).requestBody };
    assert.deepEqual(plugin.buildSubmitRequest(ctx).body, {
      contract_version: 'video-v1', model: upstreamModel, prompt: request.prompt,
      duration: 12, ratio: '9:16', resolution: size + 'p', references: refs,
    });
    assert.deepEqual(plugin.extractUsage(ctx), { seconds: 12 });
    const text = { ...ctx, requestBody: decode({ model, prompt: 'A landscape' }).requestBody };
    assert.equal(plugin.buildSubmitRequest(text).body.references, undefined);
    assert.deepEqual(plugin.extractUsage(text), { seconds: 5 });
    assert.throws(() => decode({ ...request, resolution: '1080p' }));
    assert.throws(() => decode({ ...request, seconds: 31 }));
    assert.throws(() => plugin.buildSubmitRequest({ ...ctx, upstreamModel: 'sdtj-2.5-1080p' }));
  });
}
