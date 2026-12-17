const MODEL = "happywan";
const RESOLUTIONS = ["480p", "720p", "1080p"];
const RATIOS = ["16:9", "9:16", "4:3", "3:4", "1:1", "21:9"];
const MEDIA = [
  ["reference_image", "image_url", 50, ["images", "referenceImages", "reference_images", "image_urls"]],
  ["reference_video", "video_url", 10, ["videos", "referenceVideos", "reference_videos", "video_urls"]],
  ["reference_audio", "audio_url", 10, ["audios", "referenceAudios", "reference_audios", "audio_urls"]],
  ["first_frame", "image_url", 1, ["start_frame", "first_frame", "first_image", "first_frame_url"]],
  ["last_frame", "image_url", 1, ["end_frame", "last_frame", "last_image", "last_frame_url"]],
];
export const meta = {
  apiVersion: 1, key: "relay808-happywan", name: "808Relay HappyWan", version: "1.0.0",
  allowedHosts: ["happywan-reference-meter-v2:8040"],
  author: { name: "OOpii" }, auth: "api_key", baseUrl: "https://api.808relay.com",
  models: [MODEL], protocols: ["openai_video"], fetchMode: "per_task",
  usageSchema: {
    seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
    resolution: { enum: RESOLUTIONS, description: { en: "Output resolution", zh: "输出分辨率" } },
  },
  usageExamples: RESOLUTIONS.map(resolution => ({ label: resolution, facts: { resolution, seconds: 1 } })),
};

const UPSTREAM_MODEL = "happywan-官key";
const FIELDS = {
  reference_image: "image_urls", reference_video: "video_urls", reference_audio: "audio_urls",
  first_frame: "first_frame_url", last_frame: "last_frame_url",
};

function httpsUrl(url) {
  return typeof url === "string" && /^https:\/\/[a-z0-9.-]+(?::\d+)?\/[^\s\\#]*$/i.test(url);
}
function seconds(value) {
  if ((typeof value !== "number" && typeof value !== "string") || !/^\d+$/.test(String(value))
      || +value < 2 || +value > 45) throw Error("Expected 2 to 45 whole seconds");
  return +value;
}

// Keep the public HappyWan defaults, including 720p even though 808 defaults to 1080p.
// Reject MAI-only modes in decode so channel selection can still choose MAI.
function normalize(raw) {
  if (!raw || raw.model !== MODEL) throw Error("Expected happywan");
  if (raw.draft || raw.draft_task_id || (raw.n !== undefined && raw.n !== 1)) throw Error("Unsupported draft or output count");
  if (raw.seed !== undefined || (raw.watermark !== undefined && raw.watermark !== false)
      || raw.task_type !== undefined || !["auto", "reference"].includes(raw.omni_reference_task_type ?? "auto")) {
    throw Error("Unsupported 808Relay HappyWan operation or option");
  }
  const resolution = raw.resolution === undefined ? "720p" : raw.resolution;
  const duration = seconds(raw.duration !== undefined ? raw.duration : raw.seconds === undefined ? 5 : raw.seconds);
  if (raw.seconds !== undefined && seconds(raw.seconds) !== duration) throw Error("Conflicting video durations");
  const ratio = raw.ratio ?? raw.aspect_ratio ?? "16:9";
  if (!RESOLUTIONS.includes(resolution) || !RATIOS.includes(ratio)
      || (raw.aspect_ratio !== undefined && raw.aspect_ratio !== ratio)) throw Error("Unsupported resolution or aspect ratio");
  const body = { model: MODEL, prompt: "", seconds: duration, resolution, aspect_ratio: ratio };
  if (raw.generate_audio !== undefined) {
    if (typeof raw.generate_audio !== "boolean") throw Error("Expected boolean generate_audio");
    body.generate_audio = raw.generate_audio;
  }
  let count = 0;
  function add(role, type, url) {
    const spec = MEDIA.find(item => item[0] === role && item[1] === type);
    if (!spec || !httpsUrl(url)) throw Error("Expected a supported role and an HTTPS reference URL");
    if (++count > 50) throw Error("At most 50 media references are supported");
    const field = FIELDS[role];
    if (spec[2] === 1) {
      if (body[field]) throw Error("Duplicate frame");
      body[field] = url;
    } else {
      if (!body[field]) body[field] = [];
      if (body[field].length >= spec[2]) throw Error("Too many references for " + role);
      body[field].push(url);
    }
  }
  if (raw.prompt !== undefined) {
    if (typeof raw.prompt !== "string") throw Error("Expected text prompt");
    body.prompt = raw.prompt;
  }
  if (raw.content !== undefined && !Array.isArray(raw.content)) throw Error("Expected content array");
  for (const item of raw.content || []) {
    if (item?.type === "text" && typeof item.text === "string") body.prompt += item.text;
    else {
      const type = item?.type;
      const role = item?.role || ({ image_url: "reference_image", video_url: "reference_video", audio_url: "reference_audio" })[type];
      add(role, type, item?.[type]?.url);
    }
  }
  for (const [role, type, max, aliases] of MEDIA) {
    const keys = max === 1 ? aliases : [...aliases, type];
    const present = keys.filter(key => raw[key] !== undefined);
    if (!present.length) continue;
    if (present.length > 1 || body[FIELDS[role]]) throw Error("Duplicate media fields");
    const values = raw[present[0]];
    for (const url of Array.isArray(values) ? values : [values]) add(role, type, url);
  }
  if (!body.prompt.trim() || Array.from(body.prompt).length > 20000) throw Error("Expected 1 to 20000 prompt characters");
  if ((body.last_frame_url && !body.first_frame_url) || (body.first_frame_url && (body.image_urls || body.video_urls || body.audio_urls))
      || (body.audio_urls && !body.video_urls && !body.image_urls)) throw Error("Incompatible reference roles");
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
  // Enforce the input limit before rounding the combined duration for the shared tariff.
  if (ms > 30000 || ms < 500) reject("参考视频总时长应不超过 30 秒，请检查素材时长");
  return Math.round(ms / 1000);
}
export function buildSubmitRequest(ctx) {
  if ((ctx.files || []).length) throw Error("Expected JSON media references");
  if (ctx.upstreamModel !== UPSTREAM_MODEL) throw Error("Expected the 808Relay HappyWan model mapping");
  const body = normalize(ctx.requestBody);
  body.model = ctx.upstreamModel;
  const request = { url: endpoint(ctx), method: "POST", headers: { ...auth(ctx), "Content-Type": "application/json" }, body };
  if (body.video_urls) request.action = "image_to_video-ref-" + referenceSeconds(ctx, body.video_urls);
  return request;
}

// The completed 808 response contains a URL but no usage. Freeze the measured
// input and requested output at submission. Never read client duration hints.
export function extractUsage(ctx) {
  const req = normalize(ctx.requestBody);
  let total = req.seconds;
  if (req.video_urls) {
    const match = /^image_to_video-ref-([1-9]|[12]\d|30)$/.exec(ctx.action || "");
    if (!match) throw Error("Missing or invalid measured reference duration");
    total += Number(match[1]);
  }
  return ctx.usagePurpose === "billing_ratios" ? { seconds: total } : { seconds: total, resolution: req.resolution };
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
    if (!downloadUrl(ctx, body)) return { status: "UNKNOWN" };
    return { status: "SUCCESS", progress: "100%" };
  }
  if (["failed", "canceled", "cancelled", "expired"].includes(body.status)) {
    let reason = String(body.error?.message || body.fail_reason || "HappyWan generation failed");
    if (ctx.apiKey) reason = reason.split(ctx.apiKey).join("[redacted]");
    return { status: "FAILURE", reason: reason.replace(/https?:\/\/\S+|[\u0000-\u001f]/gi, " ").slice(0, 500) };
  }
  if (!["queued", "in_progress"].includes(body.status)) return { status: "UNKNOWN" };
  return { status: body.status === "queued" ? "QUEUED" : "IN_PROGRESS", progress: Math.max(0, Math.min(99, Number(body.progress) || 0)) + "%" };
}
function downloadUrl(ctx, body) {
  const url = body?.url || body?.video_url;
  if (!httpsUrl(url) || (ctx.apiKey && (url.includes(ctx.apiKey) || url.includes(encodeURIComponent(ctx.apiKey))))) return null;
  return url;
}
export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}
export function buildContentRequest(ctx) {
  const url = downloadUrl(ctx, ctx.data);
  if (!url || ctx.artifactKey !== "video" || !["GET", "HEAD"].includes(ctx.clientRequest?.method)) throw Error("artifact_not_found");
  return { url, method: "GET", credentialless: true };
}
export const protocols = { openai_video: {
  decodeRequest(ctx) {
    if (ctx.operation !== "create" || !ctx.body || ctx.body.kind !== "json" || ctx.stream) throw Error("Expected asynchronous JSON video generation");
    const requestBody = normalize(ctx.body.value);
    const hasMedia = requestBody.image_urls || requestBody.video_urls || requestBody.first_frame_url;
    return { kind: "submit", model: ctx.model, action: hasMedia ? "image_to_video" : "text_to_video", requestBody };
  },
  render(_ctx, task) {
    if (task.status === "FAILURE") return { error: { code: "generation_failed", message: task.fail_reason || "HappyWan generation failed" } };
    return {};
  },
} };
