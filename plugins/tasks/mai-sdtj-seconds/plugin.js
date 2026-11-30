// New API Task Plugin API v1. Standalone source; no dependencies or embedded keys.
const RESOLUTION_BY_MODEL = {
  "全能视频2.5-301010-480-s": "480p",
  "全能视频2.5-301010-720-s": "720p",
};
const MEDIA = {
  images: ["images", "image", "image_url", "image_urls", "reference_image_urls", "referenceImages", "reference_images", "imageUrls"],
  videos: ["videos", "video", "video_url", "video_urls", "reference_video_urls", "referenceVideos", "reference_videos", "videoUrls", "video_refs", "reference_video", "reference_video_url"],
  audios: ["audios", "audio", "audio_url", "audio_urls", "reference_audio_urls", "referenceAudios", "reference_audios", "audioUrls"],
};
const MAX_REFS = { images: 30, videos: 10, audios: 10 };
const RATIOS = ["16:9", "9:16", "4:3", "1:1", "3:4", "21:9"];
export const meta = {
  apiVersion: 1, key: "mai-sdtj-seconds", name: "MAI SDTJ 2.5 Per Second",
  version: "1.0.0", author: { name: "OOpii" },
  description: { en: "Per-second video generation via MAI SDTJ 2.5", zh: "通过 MAI SDTJ 2.5 按秒生成视频" },
  website: "https://api.mai-token.com", baseUrl: "https://api.mai-token.com",
  // Do not claim channelTypes: type 1 is owned by the factory Sora plugin.
  auth: "api_key", models: Object.keys(RESOLUTION_BY_MODEL), protocols: ["openai_video"], fetchMode: "per_task",
  usageSchema: { seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } } },
  usageExamples: [{ label: "5 seconds", facts: { seconds: 5 } }],
};

function object(value, label) {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error(label + " must be an object");
  return value;
}
function allowed(value, keys, label) {
  for (const key of Object.keys(value)) if (!keys.includes(key)) throw new Error("Unsupported " + label + ": " + key);
}
function duration(value) {
  if (!(typeof value === "number" || (typeof value === "string" && /^\d+$/.test(value)))) throw new Error("seconds must be an integer from 5 to 30");
  const count = Number(value);
  if (!Number.isInteger(count) || count < 5 || count > 30) throw new Error("seconds must be an integer from 5 to 30");
  return count;
}
function alias(a, b, label) {
  if (a !== undefined && b !== undefined && JSON.stringify(a) !== JSON.stringify(b)) throw new Error("Conflicting " + label);
  return a === undefined ? b : a;
}
function publicUrl(value) {
  if (typeof value !== "string" || /[\s\\\u0000-\u001f\u007f]/.test(value)) return false;
  const match = /^https?:\/\/([a-z0-9.-]+)(?::([1-9][0-9]{0,4}))?(?:[/?#]|$)/i.exec(value);
  if (!match || (match[2] && Number(match[2]) > 65535)) return false;
  const host = match[1].toLowerCase(), labels = host.split(".");
  return labels.length > 1 && !/(?:^|\.)(localhost|local|internal)$/.test(host)
    && labels.every(function (label) { return /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label); })
    && /[a-z]/.test(labels[labels.length - 1]) && !/^(?:[0-9.]+|0x[0-9a-f.]+)$/i.test(host);
}
function urls(value, label, limit) {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > limit) throw new Error(label + " allows at most " + limit + " URLs");
  for (const url of value) if (!publicUrl(url)) throw new Error(label + " requires public HTTP(S) domain URLs");
  return value.slice();
}
// The multi-resolution video node uses role-tagged content on the public endpoint.
function readContentReferences(content) {
  const refs = {};
  if (content === undefined) return refs;
  if (!Array.isArray(content) || content.length > 50) throw new Error("Invalid reference content");
  const kinds = { image_url: "images", video_url: "videos", audio_url: "audios" };
  for (const item of content) {
    object(item, "Reference item");
    const type = item.type;
    if (!Object.prototype.hasOwnProperty.call(kinds, type) || item.role !== "reference_" + type.slice(0, -4)) {
      throw new Error("Unsupported reference type or role");
    }
    const kind = kinds[type];
    if (!refs[kind]) refs[kind] = [];
    refs[kind].push(object(item[type], type).url);
  }
  for (const kind of Object.keys(refs)) refs[kind] = urls(refs[kind], kind, MAX_REFS[kind]);
  return refs;
}
function normalize(req, model) {
  object(req, "Request");
  if (!Object.prototype.hasOwnProperty.call(RESOLUTION_BY_MODEL, model) || (req.model !== undefined && req.model !== model)) throw new Error("Unsupported or mismatched channel model");
  allowed(req, ["model", "prompt", "seconds", "duration", "ratio", "aspect_ratio", "resolution", "n", "stream", "content", "omni_reference_task_type", ...Object.values(MEDIA).flat()], "request field");
  if (typeof req.prompt !== "string" || !req.prompt.trim()) throw new Error("prompt is required");
  const resolution = RESOLUTION_BY_MODEL[model];
  const count = duration(req.seconds === undefined ? (req.duration === undefined ? 5 : req.duration) : req.seconds);
  if (req.duration !== undefined && duration(req.duration) !== count) throw new Error("Conflicting seconds/duration");
  const ratio = alias(req.aspect_ratio, req.ratio, "aspect_ratio/ratio") || "16:9";
  if (!RATIOS.includes(ratio)) throw new Error("Unsupported aspect ratio");
  if (req.resolution !== undefined && req.resolution !== resolution) throw new Error("Resolution must match the selected model");
  if (req.n !== undefined && req.n !== 1) throw new Error("Only one video per task is supported");
  if (req.stream !== undefined && req.stream !== false) throw new Error("Use asynchronous JSON submission");
  if (req.omni_reference_task_type !== undefined && req.omni_reference_task_type !== "reference") {
    throw new Error("Only reference generation is supported");
  }
  const contentRefs = readContentReferences(req.content);
  const body = { model, prompt: req.prompt, duration: count, ratio, resolution };
  for (const kind of Object.keys(MEDIA)) {
    let refs = contentRefs[kind];
    for (const field of MEDIA[kind]) {
      if (req[field] === undefined) continue;
      const input = typeof req[field] === "string" ? [req[field]] : req[field];
      refs = alias(refs, urls(input, kind, MAX_REFS[kind]), kind + " aliases");
    }
    if (refs && refs.length) body[kind] = refs;
  }
  if (req.omni_reference_task_type === "reference" || body.images || body.videos || body.audios) {
    body.omni_reference_task_type = "reference";
  }
  return body;
}
function endpoint(baseUrl) {
  const base = String(baseUrl || "").replace(/\/+$/, "");
  if (!/^https?:\/\/[^/?#@\s]+(?:\/v1)?$/.test(base)) throw new Error("Channel Base URL must be an upstream origin, optionally ending in /v1");
  return base + (base.endsWith("/v1") ? "/videos" : "/v1/videos");
}
function taskId(value) {
  if (typeof value !== "string" || !/^[a-z0-9][a-z0-9_.:-]{0,255}$/i.test(value)) throw new Error("Invalid upstream task ID");
  return value;
}
function auth(ctx) {
  if (typeof ctx.apiKey !== "string" || !ctx.apiKey.trim()) throw new Error("Channel API key is required");
  return { Authorization: "Bearer " + ctx.apiKey };
}
function safeReason(body, ctx) {
  let reason = [body.fail_reason, (body.error || {}).message, typeof body.error === "string" ? body.error : null, body.message]
    .find(v => typeof v === "string" && v.trim()) || "SDTJ 2.5 generation failed";
  if (ctx.apiKey) reason = reason.split(ctx.apiKey).join("[redacted]");
  return reason.replace(/https?:\/\/\S+/gi, "[upstream URL]").replace(/[\u0000-\u001f\u007f]/g, " ").slice(0, 500);
}
function videoUrl(body) {
  if (!body || typeof body !== "object") return null;
  return [body.video_url, (body.result || {}).url, (body.metadata || {}).url].find(publicUrl) || null;
}
export function buildSubmitRequest(ctx) {
  if ((ctx.files || []).length) throw new Error("Publish reference media as URLs before submitting");
  const request = normalize(ctx.requestBody, ctx.model);
  const model = ctx.upstreamModel;
  if (model !== "sdtj-2.5-" + request.resolution) throw new Error("Channel model mapping must match the selected resolution");
  const body = { contract_version: "video-v1", model, prompt: request.prompt,
    duration: request.duration, ratio: request.ratio, resolution: request.resolution };
  const references = [];
  for (const [field, type] of [["images", "image"], ["videos", "video"], ["audios", "audio"]]) {
    for (const source of request[field] || []) {
      references.push({ type, role: "reference_" + type, source });
    }
  }
  if (references.length) body.references = references;
  return { url: endpoint(ctx.baseUrl), method: "POST", headers: { ...auth(ctx), "Content-Type": "application/json" }, body };
}
export function extractUsage(ctx) {
  // The host applies the public model’s fixed per-second price to this duration.
  return { seconds: normalize(ctx.requestBody, ctx.model).duration };
}
export function parseSubmitResponse(ctx, resp) {
  if (resp.statusCode < 200 || resp.statusCode >= 300) throw new Error("MAI SDTJ rejected task submission (HTTP " + resp.statusCode + ")");
  const body = object(resp.body, "Upstream response"), request = normalize(ctx.requestBody, ctx.model);
  const id = taskId(alias(body.task_id, body.id, "upstream task ID"));
  const parsed = { taskId: id, taskData: { ...body, duration: request.duration, seconds: String(request.duration), resolution: request.resolution, aspect_ratio: request.ratio } };
  const result = parseTaskResult({ ...ctx, taskId: id }, body);
  if (result.status === "SUCCESS" || result.status === "FAILURE") parsed.immediate = result;
  return parsed;
}
export function buildQueryRequest(ctx) {
  return { url: endpoint(ctx.baseUrl) + "/" + encodeURIComponent(taskId(ctx.taskId)), method: "GET", headers: auth(ctx) };
}
export function parseTaskResult(ctx, body, response) {
  if (response && (response.status < 200 || response.status >= 300)) return { status: "UNKNOWN" };
  if (!body || typeof body !== "object" || Array.isArray(body) || typeof body.status !== "string") return { status: "UNKNOWN" };
  const id = body.task_id || body.id;
  if (id !== ctx.taskId || (body.task_id !== undefined && body.task_id !== id) || (body.id !== undefined && body.id !== id)) return { status: "UNKNOWN" };
  const states = { queued: "QUEUED", in_progress: "IN_PROGRESS", completed: "SUCCESS", failed: "FAILURE", cancelled: "FAILURE", canceled: "FAILURE", expired: "FAILURE" };
  const key = body.status.trim().toLowerCase();
  if (!Object.prototype.hasOwnProperty.call(states, key)) return { status: "UNKNOWN" };
  const status = states[key];
  if (status === "FAILURE") return { status, reason: safeReason(body, ctx) };
  // Completed tasks can still be downloaded through the documented /content endpoint.
  if (status === "SUCCESS") return { status, progress: "100%" };
  const progress = Number(body.progress);
  return { status, progress: Number.isFinite(progress) ? Math.max(0, Math.min(99, progress)) + "%" : "0%" };
}
export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}
export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "video") throw new Error("artifact_not_found");
  const method = (ctx.clientRequest || {}).method;
  if (!["GET", "HEAD"].includes(method)) throw new Error("Unsupported content method");
  const canonical = endpoint(ctx.baseUrl) + "/" + encodeURIComponent(taskId(ctx.upstreamTaskId)) + "/content";
  const result = videoUrl(ctx.data), origin = url => /^https?:\/\/[^/]+/i.exec(url)[0].toLowerCase();
  if (result && !result.includes("#") && origin(result) !== origin(canonical)
    && (!ctx.apiKey || (!result.includes(ctx.apiKey) && !result.includes(encodeURIComponent(ctx.apiKey))))) {
    return { url: result, method: "GET", credentialless: true };
  }
  return { url: canonical, method, headers: auth(ctx) };
}
export const protocols = { openai_video: {
  decodeRequest: function (ctx) {
    if (ctx.operation !== "create" || !ctx.body || ctx.body.kind !== "json" || ctx.stream) throw new Error("Use JSON asynchronous video creation");
    // Validate candidate capabilities before routing; retries decode the original request.
    const body = normalize(ctx.body.value, ctx.model);
    return { kind: "submit", model: ctx.model, action: body.images || body.videos || body.audios ? "image_to_video" : "text_to_video", requestBody: body };
  },
  render: function (_ctx, task) {
    const body = task.data || {}, result = {};
    if (body.seconds !== undefined || body.duration !== undefined) { try { result.seconds = String(duration(body.duration === undefined ? body.seconds : body.duration)); } catch (_) { /* Keep unknown upstream values private. */ } }
    if (["480p", "720p"].includes(body.resolution)) result.resolution = body.resolution;
    if (RATIOS.includes(body.aspect_ratio)) result.aspect_ratio = body.aspect_ratio;
    if (task.status === "FAILURE") result.error = { code: "generation_failed", message: safeReason({ fail_reason: task.fail_reason }, {}) };
    // No protected upstream URL is exposed. Canvas uses its authenticated relay /content fallback.
    // Public ID/status/model/timestamps are supplied by the host.
    return result;
  },
} };
