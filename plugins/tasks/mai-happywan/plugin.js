const MODEL = "happywan";
const RESOLUTIONS = ["480p", "720p", "1080p"];
const RATIOS = ["16:9", "9:16", "4:3", "3:4", "1:1", "21:9", "adaptive"];
const MEDIA = [
  ["reference_image", "image_url", 50, ["images", "referenceImages", "reference_images", "image_urls"]],
  ["reference_video", "video_url", 10, ["videos", "referenceVideos", "reference_videos", "video_urls"]],
  ["reference_audio", "audio_url", 10, ["audios", "referenceAudios", "reference_audios", "audio_urls"]],
  ["first_frame", "image_url", 1, ["start_frame", "first_frame", "first_image", "first_frame_url"]],
  ["last_frame", "image_url", 1, ["end_frame", "last_frame", "last_image", "last_frame_url"]],
];
export const meta = {
  apiVersion: 1, key: "mai-happywan", name: "MAI HappyWan", version: "1.1.1",
  allowedHosts: ["happywan-reference-meter-v2:8040"],
  author: { name: "OOpii" }, auth: "api_key", baseUrl: "https://api.mai-token.com",
  models: [MODEL], protocols: ["openai_video"], fetchMode: "per_task",
  usageSchema: {
    seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
    resolution: { enum: RESOLUTIONS, description: { en: "Output resolution", zh: "输出分辨率" } },
  },
  usageExamples: RESOLUTIONS.map(resolution => ({ label: resolution, facts: { resolution, seconds: 1 } })),
};

function normalize(raw) {
  if (!raw || raw.model !== MODEL) throw Error("Expected happywan");
  if (raw.draft || raw.draft_task_id || (raw.n !== undefined && raw.n !== 1)) throw Error("Unsupported draft or output count");
  const resolution = raw.resolution === undefined ? "720p" : raw.resolution;
  const duration = raw.duration ?? raw.seconds ?? 5;
  if (!RESOLUTIONS.includes(resolution) || !/^\d+$/.test(String(duration)) || +duration < 4 || +duration > 45
      || (raw.seconds !== undefined && +raw.seconds !== +duration)) throw Error("Unsupported resolution or duration");
  const content = [], counts = {};
  for (const [role] of MEDIA) counts[role] = 0;
  function addMedia(role, type, url) {
    const spec = MEDIA.find(item => item[0] === role && item[1] === type);
    if (!spec || ++counts[role] > spec[2]) throw Error("Invalid media role or reference count");
    if (typeof url !== "string" || (!/^https?:\/\/[^\s/]+(?:[/?#]|$)/i.test(url)
        && !(type === "image_url" && /^data:image\/[\w.+-]+;base64,/i.test(url)))) throw Error("Invalid reference URL");
    content.push({ type, role, [type]: { url } });
  }
  if (raw.prompt !== undefined) {
    if (typeof raw.prompt !== "string") throw Error("Expected text prompt");
    content.push({ type: "text", text: raw.prompt });
  }
  if (raw.content !== undefined && !Array.isArray(raw.content)) throw Error("Expected content array");
  for (const item of raw.content || []) {
    if (item && item.type === "text" && typeof item.text === "string") content.push({ type: "text", text: item.text });
    else if (item) addMedia(item.role || ({video_url:"reference_video", audio_url:"reference_audio"})[item.type], item.type, (item[item.type] || {}).url);
    else throw Error("Invalid content item");
  }
  for (const [role, type, , aliases] of MEDIA) {
    const present = aliases.filter(key => raw[key] !== undefined);
    if (present.length > 1 || (present.length && counts[role])) throw Error("Duplicate media fields");
    if (present.length) {
      const values = raw[present[0]];
      for (const url of Array.isArray(values) ? values : [values]) addMedia(role, type, url);
    }
  }
  const prompt = content.filter(item => item.type === "text").map(item => item.text).join("");
  if (!prompt.trim() || Array.from(prompt).length > 20000) throw Error("Expected 1 to 20000 prompt characters");
  if ((counts.last_frame && !counts.first_frame) || (counts.first_frame && (counts.reference_image || counts.reference_video || counts.reference_audio))
      || (counts.reference_audio && !counts.reference_video && !counts.reference_image)) throw Error("Incompatible reference roles");
  const ratio = raw.ratio ?? raw.aspect_ratio ?? (counts.reference_video ? "adaptive" : "16:9");
  if (!RATIOS.includes(ratio) || (ratio === "adaptive" && !counts.reference_video)) throw Error("Invalid aspect ratio for references");
  const mode = raw.omni_reference_task_type ?? "auto";
  if (!["auto","reference","edit","extend"].includes(mode) || (mode === "extend" && !counts.reference_video)) throw Error("Invalid video operation");
  const body = { model: MODEL, content, duration: +duration, resolution, ratio, omni_reference_task_type: mode };
  for (const field of ["watermark", "generate_audio"]) {
    if (raw[field] === undefined) continue;
    if (typeof raw[field] !== "boolean") throw Error("Expected boolean " + field);
    body[field] = raw[field];
  }
  if (raw.seed !== undefined) {
    if (!Number.isSafeInteger(raw.seed)) throw Error("Expected integer seed");
    body.seed = raw.seed;
  }
  return body;
}

function endpoint(ctx) {
  const origin = String(ctx.baseUrl || "").replace(/\/+$/, "").replace(/\/v1$/, "");
  if (!/^https?:\/\/[^\s/@?#]+$/.test(origin)) throw Error("Expected channel origin");
  return origin + "/v1/videos";
}
function auth(ctx) {
  if (!ctx.apiKey) throw Error("Missing channel credentials");
  return { Authorization: "Bearer " + ctx.apiKey };
}
function taskId(id) {
  if (typeof id !== "string" || !/^task_[A-Za-z0-9_-]{1,240}$/.test(id)) throw Error("Invalid upstream task ID");
  return id;
}
function completedUsage(body) {
  const usage = body && body.usage;
  if (!usage) return null;
  const seconds = usage.billing_seconds ?? (Number.isFinite(usage.output_video_duration) && Number.isFinite(usage.input_video_duration)
    ? usage.output_video_duration + Math.round(usage.input_video_duration) : null);
  if (!Number.isFinite(seconds) || seconds <= 0 || seconds > 495) return null;
  return { seconds };
}
function referenceSeconds(ctx, urls) {
  if (urls.some(url => url.length > 8192)) throw Error("Invalid parameter: 参考视频链接过长，请重新上传。未提交生成，未扣费。");
  const payload = utils.base64(JSON.stringify(urls));
  const parts = payload.match(/.{1,4096}/g);
  if (parts.length > 28) throw Error("Invalid parameter: 参考视频链接总长度过长，请减少素材。未提交生成，未扣费。");
  const timestamp = String(Math.floor(Date.now() / 1000));
  const key = utils.hmacSHA256("mai-happywan/media-duration/v1", ctx.apiKey);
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
    response = utils.fetch({ url: "http://happywan-reference-meter-v2:8040/v1/durations", method: "GET", headers });
  } catch (_) {
    reject("暂时无法检测参考视频时长，请稍后重试");
  }
  const ms = response?.body?.milliseconds;
  if (response?.status !== 200 || !Number.isSafeInteger(ms) || ms <= 0) {
    if (response?.body?.error === "deadline") reject("读取参考视频耗时过长，请重新上传或转为快速启动 MP4 后重试");
    if (response?.status !== 422) reject("暂时无法检测参考视频时长，请稍后重试");
    reject("无法读取参考视频时长，请检查链接或重新上传 MP4、MOV 视频");
  }
  // MAI rounds the sum once, not each individual clip.
  const seconds = Math.round(ms / 1000);
  if (seconds < 1 || seconds > urls.length * 45) reject("请检查参考视频时长，每段应为 2–45 秒");
  return seconds;
}
export function buildSubmitRequest(ctx) {
  if ((ctx.files || []).length) throw Error("Expected JSON media references");
  const body = normalize(ctx.requestBody);
  body.model = ctx.upstreamModel || MODEL;
  const request = { url: endpoint(ctx), method: "POST", headers: { ...auth(ctx), "Content-Type": "application/json" }, body };
  const videos = body.content.filter(item => item.role === "reference_video").map(item => item.video_url.url);
  // Only the built descriptor can carry measured seconds into the usage hook.
  if (videos.length) request.action = "image_to_video-ref-" + referenceSeconds(ctx, videos);
  return request;
}
export function extractUsage(ctx) {
  const req = normalize(ctx.requestBody);
  const count = req.content.filter(item => item.role === "reference_video").length;
  let seconds = req.duration;
  if (count) {
    const match = /^image_to_video-ref-([1-9]\d{0,2})$/.exec(ctx.action || "");
    if (!match || Number(match[1]) > count * 45) throw Error("Missing or invalid measured reference duration");
    seconds += Number(match[1]);
  }
  return ctx.usagePurpose === "billing_ratios" ? { seconds } : { seconds, resolution: req.resolution };
}
export function parseSubmitResponse(ctx, response) {
  if (response.statusCode < 200 || response.statusCode >= 300) throw Error("HappyWan rejected the request (HTTP " + response.statusCode + ")");
  const body = response.body || {};
  const id = taskId(body.id ?? body.task_id);
  if (body.task_id !== undefined && body.task_id !== id) throw Error("Conflicting upstream task IDs");
  const result = parseTaskResult({ ...ctx, taskId: id }, body);
  const parsed = { taskId: id, taskData: body };
  if (result.status === "SUCCESS" || result.status === "FAILURE") parsed.immediate = result;
  return parsed;
}
export function buildQueryRequest(ctx) {
  return { url: endpoint(ctx) + "/" + taskId(ctx.taskId), method: "GET", headers: auth(ctx) };
}
export function parseTaskResult(ctx, body, response) {
  if ((response && response.status !== 200) || !body || (body.id ?? body.task_id) !== ctx.taskId
      || (body.task_id !== undefined && body.task_id !== ctx.taskId)) return { status: "UNKNOWN" };
  if (body.status === "completed") {
    // Wait for the terminal metering record instead of charging the reservation.
    if (!completedUsage(body)) return { status: "UNKNOWN" };
    return { status: "SUCCESS", progress: "100%" };
  }
  if (body.status === "failed" || body.status === "cancelled") {
    let reason = String((body.error || {}).message || "HappyWan generation failed");
    if (ctx.apiKey) reason = reason.split(ctx.apiKey).join("[redacted]");
    return { status: "FAILURE", reason: reason.replace(/https?:\/\/\S+|[\u0000-\u001f]/gi, " ").slice(0, 500) };
  }
  if (!["queued", "in_progress"].includes(body.status)) return { status: "UNKNOWN" };
  return { status: body.status === "queued" ? "QUEUED" : "IN_PROGRESS", progress: Math.max(0, Math.min(99, Number(body.progress) || 0)) + "%" };
}
export function extractUsageOnComplete(_ctx, _result, body) {
  // The host merges actual seconds into the frozen admission tier.
  return completedUsage(body);
}
export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}
export function buildContentRequest(ctx) {
  const method = (ctx.clientRequest || {}).method;
  if (ctx.artifactKey !== "video" || !["GET","HEAD"].includes(method)) throw Error("artifact_not_found");
  const data = ctx.data || {}, url = data.video_url || (data.metadata || {}).url;
  if (typeof url === "string" && /^https:\/\/[^/@?#\s]+\//i.test(url) && !url.includes("#")
      && (!ctx.apiKey || (!url.includes(ctx.apiKey) && !url.includes(encodeURIComponent(ctx.apiKey))))) {
    return { url, method: "GET", credentialless: true };
  }
  return { url: endpoint(ctx) + "/" + taskId(ctx.upstreamTaskId) + "/content", method, headers: auth(ctx) };
}
export const protocols = { openai_video: {
  decodeRequest(ctx) {
    if (ctx.operation !== "create" || !ctx.body || ctx.body.kind !== "json" || ctx.stream) throw Error("Expected asynchronous JSON video generation");
    const requestBody = normalize(ctx.body.value);
    const hasMedia = requestBody.content.some(item => item.type !== "text");
    return { kind: "submit", model: ctx.model, action: hasMedia ? "image_to_video" : "text_to_video", requestBody };
  },
  render(_ctx, task) {
    const data = task.data || {}, result = {};
    if (RESOLUTIONS.includes(data.resolution)) result.resolution = data.resolution;
    if (RATIOS.includes(data.ratio)) result.ratio = data.ratio;
    if (Number.isFinite(data.duration)) result.seconds = String(data.duration);
    if (task.status === "FAILURE") result.error = { code: "generation_failed", message: task.fail_reason || "HappyWan generation failed" };
    return result;
  },
} };
