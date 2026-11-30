// Standalone New API task plugin. Channel configuration owns the key and model mapping.
const MODEL = "magi2-video";
const RESOLUTIONS = ["1080p"];
const RATIOS = ["16:9", "9:16", "4:3", "3:4", "1:1", "21:9"];
const MEDIA = [
  ["images", "reference_images", 10],
  ["videos", "reference_videos", 3],
  ["audios", "reference_audio", 3],
];
export const meta = {
  apiVersion: 1, key: "tokenmei-magi2", name: "TokenMei MAGI 2", version: "1.0.0",
  author: { name: "OOpii" }, description: { zh: "MAGI 2 多素材视频生成", en: "MAGI 2 multimodal video generation" },
  website: "https://tokenmei.com/zh/docs/videos", baseUrl: "https://tokenmei.com",
  auth: "api_key", models: [MODEL], protocols: ["openai_video"], fetchMode: "per_task",
  usageSchema: {
    resolution: { enum: RESOLUTIONS, description: { zh: "输出分辨率", en: "Output resolution" } },
    video_count: { type: "number", unit: "count", unitLabel: { zh: "条", en: "video" },
      description: { zh: "视频生成单价", en: "Video generation unit price" } },
  },
  usageExamples: RESOLUTIONS.map(resolution => ({ label: resolution, facts: { resolution, video_count: 1 } })),
};

function object(value, label) {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error(label + " must be an object");
  return value;
}
function allowed(value, keys, label) {
  for (const key of Object.keys(value)) if (!keys.includes(key)) throw new Error("Unsupported " + label + ": " + key);
}
function duration(value) {
  if (!(typeof value === "number" || (typeof value === "string" && /^\d+$/.test(value)))) throw new Error("seconds must be an integer from 4 to 30");
  const count = Number(value);
  if (!Number.isInteger(count) || count < 4 || count > 30) throw new Error("seconds must be an integer from 4 to 30");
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
function normalize(req, model) {
  object(req, "Request");
  if (model !== MODEL || (req.model !== undefined && req.model !== MODEL)) throw new Error("Unsupported model");
  allowed(req, ["model", "prompt", "ratio", "aspect_ratio", "resolution", "seconds", "duration", "images", "videos", "audios"], "request field");
  if (typeof req.prompt !== "string" || !req.prompt.trim() || Array.from(req.prompt).length > 30000) {
    throw new Error("prompt must contain 1 to 30000 characters");
  }
  const seconds = duration(req.seconds ?? req.duration ?? 5);
  if (req.duration !== undefined && duration(req.duration) !== seconds) throw new Error("Conflicting seconds/duration");
  const ratio = alias(req.ratio, req.aspect_ratio, "aspect ratio") ?? "16:9";
  if (!RATIOS.includes(ratio)) throw new Error("Unsupported aspect ratio");
  const resolution = req.resolution ?? "1080p";
  if (!RESOLUTIONS.includes(resolution)) throw new Error("TokenMei MAGI 2 requires 1080p");

  const body = { model, prompt: req.prompt, duration: seconds, ratio, resolution };
  let count = 0;
  for (const [field, , limit] of MEDIA) {
    const refs = urls(req[field], field, limit);
    if (refs.length) body[field] = refs;
    count += refs.length;
  }
  if (count > 16) throw new Error("At most 16 references are allowed");
  return body;
}
function base(ctx) {
  const root = String(ctx.baseUrl || "").replace(/\/+$/, "");
  if (!/^https?:\/\/[^/?#@\s]+(?:\/v1)?$/.test(root)) throw new Error("Expected a channel origin or /v1 base URL");
  return root.endsWith("/v1") ? root : root + "/v1";
}
function auth(ctx) {
  if (typeof ctx.apiKey !== "string" || !ctx.apiKey.trim()) throw new Error("Missing channel key");
  return { Authorization: "Bearer " + ctx.apiKey };
}
function taskId(value) {
  if (typeof value !== "string" || !/^video_[a-z0-9_-]{1,240}$/i.test(value)) throw new Error("Invalid upstream video ID");
  return value;
}
function reason(error, ctx) {
  let message = typeof error === "string" ? error : error && error.message;
  if (typeof message !== "string" || !message.trim()) message = "Video generation failed";
  if (ctx.apiKey) message = message.split(ctx.apiKey).join("[redacted]");
  return message.replace(/[\u0000-\u001f\u007f]/g, " ").slice(0, 500);
}
export function buildSubmitRequest(ctx) {
  if ((ctx.files || []).length) throw new Error("Publish reference media as URLs before submitting");
  const req = normalize(ctx.requestBody, ctx.model);
  if (typeof ctx.upstreamModel !== "string" || !ctx.upstreamModel.trim()) throw new Error("Missing mapped model ID");
  const body = { model: ctx.upstreamModel, prompt: req.prompt, duration: req.duration, ratio: req.ratio, resolution: req.resolution };
  for (const [field, upstreamField] of MEDIA) {
    if (req[field]) body[upstreamField] = req[field];
  }
  return { url: base(ctx) + "/videos", method: "POST", headers: { ...auth(ctx), "Content-Type": "application/json" }, body };
}
export function extractUsage(ctx) {
  return { resolution: normalize(ctx.requestBody, ctx.model).resolution, video_count: 1 };
}
export function parseSubmitResponse(ctx, response) {
  if (response.statusCode < 200 || response.statusCode >= 300) throw new Error("TokenMei HTTP " + response.statusCode + ": " + reason((response.body || {}).error, ctx));
  const body = response.body || {}, id = taskId(body.id);
  const request = normalize(ctx.requestBody, ctx.model);
  const parsed = { taskId: id, taskData: { seconds: String(request.duration), resolution: request.resolution, aspect_ratio: request.ratio } };
  const result = parseTaskResult({ ...ctx, taskId: id }, body);
  if (result.status === "SUCCESS" || result.status === "FAILURE") parsed.immediate = result;
  return parsed;
}
export function buildQueryRequest(ctx) {
  return { url: base(ctx) + "/tasks/" + taskId(ctx.taskId), method: "GET", headers: auth(ctx) };
}
export function parseTaskResult(ctx, body, response) {
  if (response && response.status !== 200 || !body || !body.id || body.id !== ctx.taskId) return { status: "UNKNOWN" };
  if (body.status === "failed") return { status: "FAILURE", reason: reason(body.error, ctx) };
  if (body.status === "completed") return publicUrl(body.url) ? { status: "SUCCESS", progress: "100%" } : { status: "UNKNOWN" };
  if (body.status !== "in_progress" && body.status !== "queued") return { status: "UNKNOWN" };
  const progress = Number.isFinite(body.progress) ? Math.max(0, Math.min(99, body.progress)) : 0;
  return { status: body.status === "queued" ? "QUEUED" : "IN_PROGRESS", progress: progress + "%" };
}
export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}
export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "video" || !["GET", "HEAD"].includes((ctx.clientRequest || {}).method)) throw new Error("artifact_not_found");
  const url = base(ctx) + "/videos/" + taskId(ctx.upstreamTaskId) + "/content";
  const lookup = utils.fetch({ url, method: "GET", headers: { ...auth(ctx), Accept: "application/json" } });
  const target = lookup.body && lookup.body.url;
  if (lookup.status !== 200 || !publicUrl(target) || target.includes("#") || (url.startsWith("https://") && !target.startsWith("https://"))
      || target.includes(ctx.apiKey) || target.includes(encodeURIComponent(ctx.apiKey))) throw new Error("Invalid upstream video download URL");
  return { url: target, method: "GET", credentialless: true };
}
export const protocols = { openai_video: {
  decodeRequest(ctx) {
    if (ctx.operation !== "create" || !ctx.body || ctx.body.kind !== "json" || ctx.stream) throw new Error("Use asynchronous JSON video creation");
    const body = normalize(ctx.body.value, ctx.model);
    return { kind: "submit", model: ctx.model, action: body.images || body.videos || body.audios ? "image_to_video" : "text_to_video", requestBody: body };
  },
  render(_ctx, task) {
    const result = {}, body = task.data || {};
    if (body.seconds !== undefined && /^\d+$/.test(String(body.seconds))) result.seconds = String(body.seconds);
    if (RESOLUTIONS.includes(body.resolution)) result.resolution = body.resolution;
    if (RATIOS.includes(body.aspect_ratio)) result.aspect_ratio = body.aspect_ratio;
    if (task.status === "FAILURE") result.error = { code: "generation_failed", message: reason(task.fail_reason, {}) };
    return result;
  },
} };
