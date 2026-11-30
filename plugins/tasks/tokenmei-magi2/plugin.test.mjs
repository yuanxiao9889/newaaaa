import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';

async function load(name) {
  const source = await readFile(
    new URL('../' + name + '/plugin.js', import.meta.url),
  );
  return import('data:text/javascript;base64,' + source.toString('base64'));
}
const [peer, momo] = await Promise.all([
  load('shuikule-magi2'),
  load('tokenmei-magi2'),
]);
const model = 'magi2-video';
const channel = {
  model,
  upstreamModel: 'magi2-1080p-ll-tt',
  baseUrl: 'https://tokenmei.com',
  apiKey: 'fixture',
};
function decode(driver, fields) {
  return driver.protocols.openai_video.decodeRequest({
    model,
    operation: 'create',
    body: {
      kind: 'json',
      value: { model, prompt: 'Moving clouds', ...fields },
    },
  });
}

test('the two candidate decoders share 1080p or omitted resolution and only the peer accepts lower resolutions', () => {
  for (const driver of [peer, momo]) {
    assert.throws(() => decode(driver, { resolution: '480p' }));
  }
  for (const resolution of ['720p', '1080p', undefined]) {
    for (const duration of [4, 20, 21, 30]) {
      const fields = { resolution, duration, ratio: '21:9' };
      const intent = decode(peer, fields);
      if (!resolution || resolution === '1080p') {
        assert.deepEqual(decode(momo, fields), intent);
        assert.deepEqual(
          momo.extractUsage({ ...channel, requestBody: intent.requestBody }),
          { resolution: '1080p', video_count: 1 },
        );
      } else {
        assert.throws(() => decode(momo, fields), /1080p/);
        assert.throws(
          () =>
            momo.buildSubmitRequest({
              ...channel,
              requestBody: intent.requestBody,
            }),
          /1080p/,
        );
      }
    }
  }
});

test('maps all sixteen references without changing order and rejects non-shared input', () => {
  const urls = (kind, n) =>
    Array.from({ length: n }, (_, i) => 'https://media.example/' + kind + i);
  const images = urls('i', 10),
    videos = urls('v', 3),
    audios = urls('a', 3);
  for (const count of [4, 5]) {
    const fields = { resolution: '1080p', videos: urls('v', count) };
    assert.equal(decode(peer, fields).requestBody.videos.length, count);
    assert.throws(() => decode(momo, fields), /at most 3/);
  }
  const { requestBody } = decode(momo, {
    images,
    videos,
    audios,
    duration: 30,
    ratio: '3:4',
  });
  const request = momo.buildSubmitRequest({ ...channel, requestBody });
  assert.deepEqual(request.body, {
    model: channel.upstreamModel,
    prompt: requestBody.prompt,
    duration: 30,
    ratio: '3:4',
    resolution: '1080p',
    reference_images: images,
    reference_videos: videos,
    reference_audio: audios,
  });
  for (const fields of [
    { duration: 31 },
    { duration: 3 },
    { duration: 4.5 },
    { audios: urls('a', 4) },
    { images: urls('i', 11) },
    { videos: urls('v', 4) },
    { prompt: 'a'.repeat(30001) },
    { start_frame: images.slice(0, 1) },
    { end_frame: images.slice(0, 1) },
  ])
    assert.throws(() => decode(momo, fields));
});
