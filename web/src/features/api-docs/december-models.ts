import type { VideoGroup } from './video-data'
import type { GenerationContract } from './generation-data'

const ratios = '16:9, 9:16, 1:1, 4:3, 3:4, 21:9'
const prompt = 'A red sailboat crosses a quiet lake at sunrise.'
const video = 'https://your-storage.example.com/reference.mp4'
const resolutions = '480p / 720p / 1080p'

export const decemberVideoGroups: VideoGroup[] = [
  {
    id: 'video-happywan', title: 'HappyWan',
    variants: [{ models: ['happywan'], seconds: '4–45', resolution: resolutions, ratios: ratios + ', adaptive',
      limits: 'apiDocs.recent.wanMedia',
      constraints: { maxImages: 50, maxVideos: 10, maxAudios: 10, imageEdgePixels: [240, 8000], maxImageMB: 30,
        videoSeconds: [2, 45], videoFormats: ['mp4', 'mov'], maxVideoMB: 200, maxPromptCharacters: 20000,
        defaultResolution: '720p', defaultDuration: 5, defaultRatioWithoutVideo: '16:9' } }],
    parameters: [
      { name: 'omni_reference_task_type', type: 'string', required: false, values: 'auto / reference / edit / extend', description: 'apiDocs.recent.wanMode' },
      { name: 'images / videos / audios / start_frame / end_frame', type: 'URL[]', required: false, description: 'apiDocs.recent.wanMedia' },
      { name: 'generate_audio / watermark', type: 'boolean', required: false, description: 'apiDocs.recent.switches' },
    ],
    notes: ['apiDocs.recent.wanBilling', 'apiDocs.recent.wanReserve'],
    examples: [
      { title: 'HappyWan · 720p', body: { model: 'happywan', prompt, duration: 5, resolution: '720p', ratio: '16:9' } },
      { title: 'HappyWan · extend', body: { model: 'happywan', prompt: 'Continue the camera movement in @视频1.', videos: [video], omni_reference_task_type: 'extend', resolution: '1080p', duration: 6, ratio: 'adaptive' } },
    ],
  },
  ...['全能视频-sd2.5', '全能视频-sd2.0', '活动seedanco2.5-720'].map((model): VideoGroup => {
    const promo = model === '活动seedanco2.5-720'
    const v20 = model === '全能视频-sd2.0'
    return { id: promo ? 'video-seedanco-activity' : v20 ? 'video-sdj-20' : 'video-sdj-25', title: model,
      variants: [{ models: [model], seconds: promo ? '5–30' : v20 ? '4–15' : '4–30', resolution: promo ? '720p' : resolutions, ratios,
        limits: 'apiDocs.recent.videoInputs', constraints: { maxImages: v20 ? 9 : 30, maxVideos: v20 ? 3 : 10, maxAudios: v20 ? 3 : 10,
          firstLastFrame: !promo, draft: !promo && !v20 } }],
      parameters: [{ name: 'duration / resolution / ratio', type: 'integer / string / string', required: false, description: 'apiDocs.recent.videoInputs' }],
      notes: [], examples: [{ title: model, body: { model, prompt, duration: 5, resolution: '720p', ratio: '16:9' } }] }
  }),
]

const audioCreate = '/mai-seed-audio/v1/audio/generations'
const audioQuery = '/mai-seed-audio/v1/audio/tasks/{task_id}'
const audioContent = '/v1/tasks/{task_id}/artifacts/audio/content'
const imageCreate = '/v1/images/generations?async=true'
const imageEdit = '/v1/images/edits?async=true'
export const decemberGenerationContracts: GenerationContract[] = [
  ...['seed-tts-3.0', 'seed-audio-1.5'].map((model): GenerationContract => {
    const tts = model === 'seed-tts-3.0'
    return { id: model, title: model, model, description: tts ? 'apiDocs.recent.tts' : 'apiDocs.recent.dubbing',
      endpoints: [{ method: 'POST', path: audioCreate }, { method: 'GET', path: audioQuery }, { method: 'GET', path: audioContent }],
      parameters: [{ name: tts ? 'prompt / voice_id' : 'scenario / prompt / voice_id', type: 'string', required: true,
        description: tts ? 'apiDocs.recent.tts' : 'apiDocs.recent.dubbing' }],
      notes: ['apiDocs.recent.audioResult'],
      examples: [{ title: model, path: audioCreate, body: { model, prompt: '欢迎来到海边。', voice_id: '6954271730848240136', ...(tts ? {} : { scenario: 'text-reading' }) } }],
      responses: [{ task_id: 'task_example', status: 'submitted' }, { task_id: 'task_example', status: 'succeeded', result: { duration: 4 } }] }
  }),
  ...['seedream-5.5-官', 'seedream-5.5（官4K）'].map((model): GenerationContract => {
    const fourK = model.includes('4K')
    const description = fourK ? 'apiDocs.recent.seedream4k' : 'apiDocs.recent.seedream'
    return { id: fourK ? 'seedream-55-official-4k' : 'seedream-55-official', title: model, model, description,
      endpoints: [{ method: 'POST', path: imageCreate }, { method: 'POST', path: imageEdit }, { method: 'GET', path: '/v1/images/tasks/{task_id}' }],
      parameters: [{ name: 'prompt / resolution / n', type: 'string / string / integer', required: false, description }],
      notes: [], examples: [{ title: model, path: imageCreate, body: { model, prompt, resolution: '2K', n: 1 } }],
      responses: [{ task_id: 'task_example', status: 'queued' }] }
  }),
]
