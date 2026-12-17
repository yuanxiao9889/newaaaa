const MODEL = "seed-audio-1.5";
const TOKENMEI = "doubao-seed-audio-1.5-261128";
const TTS = "seed-tts-3.0";
export const meta = {
  apiVersion: 1, key: "mai-seed-audio", name: "MAI Seed Audio", version: "1.2.1",
  author: { name: "OOpii" }, baseUrl: "https://api.mai-token.com", auth: "api_key",
  models: [MODEL, TTS], fetchMode: "per_task", upstreams: ["vendor"],
  allowedHosts: ["seed-audio-reference-meter-v2:8040"],
  description: { en: "Text reading and multimodal dubbing with Seed Audio", zh: "使用 Seed Audio 朗读文本和生成多模态配音" },
  routes: [
    { method: "POST", path: "/mai-seed-audio/v1/audio/generations", type: "submit", decode: "generate", render: "created" },
    { method: "GET", path: "/mai-seed-audio/v1/audio/tasks/:task_id", type: "query", render: "status" },
  ],
  usageSchema: {
    thousand_characters: { type: "number", unit: "count", description: { en: "Speech synthesis unit price per 1,000 characters", zh: "语音合成千字符单价" } },
    seconds: { type: "number", unit: "second", description: { en: "Audio generation unit price", zh: "声音生成单价" } },
    has_video: { type: "boolean", description: { en: "Video reference", zh: "含参考视频" } },
  },
  usageExamples: [
    { label: "Seed TTS 3.0", facts: { thousand_characters: 1, seconds: 0, has_video: false } },
    { label: "Audio", facts: { thousand_characters: 0, seconds: 14, has_video: false } },
    { label: "Video dubbing", facts: { thousand_characters: 0, seconds: 6, has_video: true } },
  ],
};

function normalized(input) {
  if (input?.model === TTS) {
    if (typeof input.prompt !== "string" || !input.prompt.trim() || Array.from(input.prompt).length > 10000
      || typeof input.voice_id !== "string" || !/^\d{19}$/.test(input.voice_id)
      || ["scenario", "image_urls", "audio_urls", "video_urls"].some(key => key in input)) {
      throw new Error("Seed TTS requires text, a voice ID and no reference media");
    }
    return { model: TTS, prompt: input.prompt, voice_id: input.voice_id };
  }
  if (!input || input.model !== MODEL || !["text-reading", "omni-dubbing"].includes(input.scenario)) {
    throw new Error("Select a supported Seed Audio model and scenario");
  }
  const reading = input.scenario === "text-reading";
  if (typeof input.prompt !== "string" || !input.prompt.trim() || Array.from(input.prompt.trim()).length > (reading ? 300 : 10000)) {
    throw new Error("Invalid prompt length for the selected scenario");
  }
  const body = { model: MODEL, scenario: input.scenario, prompt: input.prompt.trim() };
  if (reading || input.voice_id !== undefined) {
    if (typeof input.voice_id !== "string" || !/^\d{19}$/.test(input.voice_id)) throw new Error("Invalid voice ID");
    body.voice_id = input.voice_id;
  }
  for (const [field, limit] of [["image_urls", 1], ["audio_urls", 6], ["video_urls", 1]]) {
    const values = input[field];
    if (values === undefined) continue;
    if (!Array.isArray(values) || values.length > limit || values.some(url =>
      typeof url !== "string" || !/^https?:\/\/[^/\s@?#]+(?:[/?][^\s#]*)?$/i.test(url))) {
      throw new Error("Invalid reference list: " + field);
    }
    if (values.length) body[field] = values;
  }
  if ((reading && (body.image_urls || body.audio_urls || body.video_urls)) || (body.image_urls && (body.audio_urls || body.video_urls))) {
    throw new Error("Unsupported references for this scenario");
  }
  return body;
}
function endpoint(ctx, path) {
  return ctx.baseUrl.replace(/\/+$/, "").replace(/\/v1$/, "") + "/v1/" + path;
}
function validId(value) {
  return typeof value === "string" && /^[a-zA-Z0-9_-]{1,256}$/.test(value);
}
function audioClip(body) {
  if (body?.object === "audio.generation" && body.status === "completed") {
    const duration = body.usage?.seconds;
    const url = body.url;
    if (typeof url !== "string" || !/^https:\/\/[^/@?#\s]+\/[^\s#]*$/i.test(url)
      || !Number.isFinite(duration) || duration <= 0 || duration > 3600) return null;
    return { url, duration };
  }
  const clips = body && body.data && body.data.result && body.data.result.audios;
  const clip = Array.isArray(clips) && clips.length === 1 && clips[0];
  return clip && typeof clip.duration === "number" && Number.isFinite(clip.duration) && clip.duration > 0
    && Number.isSafeInteger(Math.ceil(clip.duration)) ? clip : null;
}
function referenceVideoSeconds(ctx, urls) {
  if (urls.some(url => url.length > 8192)) throw Error("Invalid parameter: 参考视频链接过长，请重新上传。未提交生成，未扣费。");
  const payload = utils.base64(JSON.stringify(urls));
  const parts = payload.match(/.{1,4096}/g);
  if (parts.length > 28) throw Error("Invalid parameter: 参考视频链接总长度过长，请减少素材。未提交生成，未扣费。");
  const timestamp = String(Math.floor(Date.now() / 1000));
  const key = utils.hmacSHA256("mai-seed-audio/media-duration/v1", ctx.apiKey);
  const trace = utils.uuid();
  const headers = {
    "X-Meter-Trace": trace,
    "X-Meter-Time": timestamp, "X-Meter-Parts": String(parts.length),
    "X-Meter-Signature": utils.hmacSHA256(timestamp + "." + payload, key),
  };
  parts.forEach((part, index) => { headers["X-Meter-Media-" + index] = part; });
  const submission = ctx.requestHeaders?.["Idempotency-Key"];
  if (/^[a-f0-9-]{36}$/i.test(submission || "")) headers["X-Meter-Submission"] = submission;
  // The host maps invalid parameters to a final 400, preserving the original receipt.
  function reject(reason) {
    throw Error("Invalid parameter: " + reason + "。未提交生成，未扣费。检测编号 " + trace);
  }
  let response;
  try {
    response = utils.fetch({ url: "http://seed-audio-reference-meter-v2:8040/v1/durations", method: "GET", headers });
  } catch (_) {
    reject("暂时无法检测参考视频时长，请稍后重试");
  }
  const ms = response?.body?.milliseconds;
  if (response?.status !== 200 || !Number.isSafeInteger(ms) || ms <= 0 || ms > 3600000) {
    if (response?.body?.error === "deadline") reject("读取参考视频耗时过长，请重新上传或转为快速启动 MP4 后重试");
    if (response?.status !== 422) reject("暂时无法检测参考视频时长，请稍后重试");
    reject("无法读取参考视频时长，请检查链接或重新上传视频");
  }
  return Math.ceil(ms / 1000);
}
export function buildSubmitRequest(ctx) {
  const body = normalized(ctx.requestBody);
  const tokenmei = ctx.upstreamModel === TOKENMEI && body.model === MODEL;
  if (!tokenmei && ctx.upstreamModel !== body.model) throw new Error("Unsupported upstream audio model");
  const request = { method: "POST", url: endpoint(ctx, "audio/generations"),
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json" }, body };
  if (tokenmei) {
    // Request subtitles to receive a JSON asset receipt instead of inline MP3 bytes.
    request.body = {
      model: TOKENMEI, input: body.prompt, response_format: "mp3", include: ["subtitles.srt"],
      mode: body.video_urls ? "reference_video" : body.audio_urls || body.image_urls ? "reference" : "text",
    };
    if (body.voice_id) request.body.voice = body.voice_id;
    if (body.video_urls) request.body.video_url = body.video_urls[0];
    if (body.image_urls) request.body.image_url = body.image_urls[0];
    if (body.audio_urls) request.body.audio_urls = body.audio_urls;
  }
  // The host carries the built action into extractUsage before reserving quota.
  if (body.video_urls) request.action = "omni-dubbing-seconds-" + referenceVideoSeconds(ctx, body.video_urls);
  return request;
}
function failureMessage(ctx, body, fallback) {
  const data = body?.data;
  const message = [data?.error?.message, data?.error, data?.error_message, data?.fail_reason,
    body?.error?.message, body?.error, body?.error_message, body?.fail_reason,
    body?.code !== 200 && body?.message].find(value => typeof value === "string" && value.trim());
  if (!message) return fallback;
  const text = ctx.apiKey ? message.split(ctx.apiKey).join("[redacted]") : message;
  return text.replace(/\bBearer\s+[^\s,;]+/gi, "Bearer [redacted]")
    .replace(/(?:https?:\/\/|data:[\w.+/-]+[;,])[^\s<>"']+/gi, "[redacted]")
    .replace(/[\u0000-\u001f\u007f]/g, " ").trim() || fallback;
}
export function parseSubmitResponse(ctx, response) {
  const body = response.body;
  if (ctx.upstreamModel === TOKENMEI) {
    const id = body?.id || response.headers?.["X-Request-Id"]?.[0];
    if (response.statusCode !== 200 || !validId(id) || !id.startsWith("aud_")) throw new Error("Invalid TokenMei audio receipt");
    const taskData = { id, object: body?.object, status: "completed", url: body?.audio?.url, usage: { seconds: body?.usage?.seconds } };
    if (body?.model === TOKENMEI && audioClip(taskData)) {
      return { taskId: id, taskData, immediate: { status: "SUCCESS", progress: "100%" } };
    }
    // Recover an incomplete receipt by ID, without submitting a second generation.
    return { taskId: id };
  }
  const item = body && body.code === 200 && Array.isArray(body.data) && body.data.length === 1 && body.data[0];
  if (response.statusCode < 200 || response.statusCode >= 300 || !item || !validId(item.task_id)) {
    throw new Error(failureMessage(ctx, body, "Seed Audio submission was not acknowledged"));
  }
  return { taskId: item.task_id };
}
export function buildQueryRequest(ctx) {
  if (!validId(ctx.taskId)) throw new Error("Invalid upstream audio task ID");
  const path = ctx.upstreamModel === TOKENMEI ? "tasks/" : "audio/tasks/";
  return { method: "GET", url: endpoint(ctx, path + ctx.taskId), headers: { Authorization: "Bearer " + ctx.apiKey } };
}
export function parseTaskResult(ctx, body, response) {
  if (ctx.upstreamModel === TOKENMEI) {
    if ((response && response.status !== 200) || body?.id !== ctx.taskId || body.model !== TOKENMEI) return { status: "UNKNOWN" };
    if (body.status === "queued") return { status: "QUEUED" };
    if (body.status === "in_progress") return { status: "IN_PROGRESS" };
    if (body.status === "failed") return { status: "FAILURE", reason: failureMessage(ctx, body, "Seed Audio generation failed") };
    if (audioClip(body)) return { status: "SUCCESS", progress: "100%" };
    return { status: "UNKNOWN" };
  }
  const task = body && body.data;
  if ((response && (response.status < 200 || response.status >= 300)) || !task || body.code !== 200 ||
      task.task_id !== ctx.taskId || (task.id !== undefined && task.id !== ctx.taskId)) return { status: "UNKNOWN" };
  switch (task.status) {
    case "pending": return { status: "QUEUED" };
    case "processing": return { status: "IN_PROGRESS", progress: Math.max(0, Math.min(99, Number(task.progress) || 0)) + "%" };
    case "completed": return audioClip(body) ? { status: "SUCCESS", progress: "100%" } : { status: "UNKNOWN" };
    case "failed": return { status: "FAILURE", reason: failureMessage(ctx, body, "Seed Audio generation failed") };
    default: return { status: "UNKNOWN" };
  }
}
export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return {};
  const body = normalized(ctx.requestBody);
  if (body.model === TTS) return { thousand_characters: Math.ceil(Array.from(body.prompt).length / 1000) };
  if (body.video_urls) {
    const match = /^omni-dubbing-seconds-([1-9]\d{0,3})$/.exec(ctx.action || "");
    if (!match || Number(match[1]) > 3600) throw new Error("Missing measured reference video duration");
    return { seconds: Number(match[1]), has_video: true };
  }
  return { seconds: Math.ceil(Array.from(body.prompt).length / 4), has_video: false };
}
export function extractUsageOnComplete(ctx, result, body) {
  if (result.status !== "SUCCESS" || ctx.model === TTS || ctx.upstreamModel === TTS || body?.data?.model === TTS) return {};
  const clip = audioClip(body);
  if (!clip) throw new Error("Missing actual output duration");
  return { seconds: Math.ceil(clip.duration) };
}
export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "audio", type: "audio", mimeType: "audio/mpeg" }] : [];
}
export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "audio" || !validId(ctx.upstreamTaskId)) throw new Error("artifact_not_found");
  // The host validates the CDN URL and sends no credentials.
  const clip = audioClip(ctx.data);
  if (clip && typeof clip.url === "string" && /^https:\/\/[^/@?#\s]+\/[^\s#]*$/i.test(clip.url)) {
    return { method: "GET", url: clip.url, credentialless: true };
  }
  if (ctx.upstreamModel === TOKENMEI) throw new Error("artifact_not_found");
  return { method: "GET", url: endpoint(ctx, "audio/tasks/" + ctx.upstreamTaskId + "/content"), headers: { Authorization: "Bearer " + ctx.apiKey } };
}
export const native = {
  generate(ctx) {
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("Expected a JSON audio request");
    const body = normalized(ctx.body.value);
    return { kind: "submit", model: body.model, action: body.scenario || "text-to-speech", requestBody: body };
  },
  created(ctx, task) { return { task_id: task.task_id, status: "submitted" }; },
  status(ctx, task) {
    const states = { NOT_START: "submitted", SUBMITTED: "submitted", QUEUED: "submitted", IN_PROGRESS: "in_progress", SUCCESS: "succeeded", FAILURE: "failed" };
    const result = { task_id: task.task_id, status: states[task.status] || "unknown" };
    if (task.status === "SUCCESS") result.result = { duration: audioClip(task.data).duration };
    if (task.status === "FAILURE") result.error = { message: task.fail_reason || "Seed Audio generation failed" };
    return result;
  },
};
