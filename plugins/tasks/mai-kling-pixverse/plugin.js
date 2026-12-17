const KLING = "kling-4.5-preview";
const PIX = "pixverse-v7";
const RATIOS = ["16:9", "9:16", "1:1", "4:3", "3:4", "21:9"];
const KLING_SIZES = ["480p", "1080p"];
const PIX_SIZES = ["480p", "720p", "1080p", "2k"];
function schema(sizes) {
  return {
    seconds: { type: "number", unit: "second", description: { en: "Video generation unit price", zh: "视频生成单价" } },
    resolution: { enum: sizes, description: { en: "Output video resolution", zh: "输出视频分辨率" } },
  };
}
function examples(sizes) {
  return sizes.map(resolution => ({ label: resolution, facts: { resolution, seconds: 1 } }));
}
export const meta = {
  apiVersion: 1, key: "mai-kling-pixverse", name: "MAI Kling & PixVerse", version: "1.0.1",
  allowedHosts: ["happywan-reference-meter-v2:8040"],
  author: { name: "OOpii" }, auth: "api_key", baseUrl: "https://api.mai-token.com",
  models: [KLING, PIX], protocols: ["openai_video"], fetchMode: "per_task",
  usageSchema: schema(PIX_SIZES), usageExamples: examples(PIX_SIZES),
  usageProfiles: [{ models: [KLING], schema: schema(KLING_SIZES), examples: examples(KLING_SIZES) }],
};

function httpsUrl(url) {
  return typeof url === "string" && /^https:\/\/[a-z0-9.-]+(?::\d+)?\/[^\s\\#]*$/i.test(url);
}
function integer(value, min, max) {
  return (typeof value === "number" || typeof value === "string") && /^\d+$/.test(String(value))
    && +value >= min && +value <= max ? +value : 0;
}
function normalize(raw, model) {
  if (!raw || raw.model !== model || ![KLING, PIX].includes(model)) throw Error("Invalid video model");
  const kling = model === KLING;
  if (raw.draft_task_id !== undefined) {
    if (!kling || (raw.resolution !== undefined && raw.resolution !== "1080p")
        || Object.keys(raw).some(key => !["model", "draft_task_id", "resolution"].includes(key))) throw Error("Expected only a Kling draft ID and 1080p");
    return { model, draft_task_id: taskId(raw.draft_task_id), resolution: "1080p" };
  }
  const allowed = ["model", "duration", "seconds", "resolution", "prompt", "ratio", "start_frame", "n",
    ...(kling ? ["draft", "generate_audio", "watermark", "end_frame", "first_frame", "last_frame", "content"]
      : ["images", "videos", "audios", "references", "contract_version"])];
  if (Object.keys(raw).some(key => !allowed.includes(key)) || (raw.n !== undefined && raw.n !== 1)
      || (raw.contract_version !== undefined && raw.contract_version !== "video-v1")) throw Error("Unsupported video option or output count");
  const max = kling ? 45 : 60;
  const duration = integer(raw.duration !== undefined ? raw.duration : raw.seconds === undefined ? 5 : raw.seconds, 4, max);
  if (!duration || (raw.seconds !== undefined && integer(raw.seconds, 4, max) !== duration)) throw Error("Expected 4 to " + max + " whole seconds");
  const resolution = raw.resolution === undefined ? (kling ? raw.draft ? "480p" : "1080p" : "720p") : raw.resolution;
  const ratio = raw.ratio === undefined ? "16:9" : raw.ratio;
  if (!(kling ? KLING_SIZES : PIX_SIZES).includes(resolution)
      || !(kling ? RATIOS : [...RATIOS, "3:2", "2:3"]).includes(ratio)) throw Error("Unsupported resolution or ratio");
  let prompt = raw.prompt === undefined ? "" : raw.prompt;
  if (typeof prompt !== "string") throw Error("Expected text prompt");
  const refs = [];
  function add(type, role, source) {
    if (!httpsUrl(source) || !["image", "audio", "video"].includes(type)
        || !(type === "image" && (role === "first_frame" || (kling && role === "last_frame"))
          || (!kling && role === "reference_" + type))) throw Error("Invalid media role or HTTPS source");
    if (refs.length >= 40) throw Error("Too many references");
    refs.push({ type, role, source });
  }
  for (const [key, role] of [["start_frame","first_frame"], ["end_frame","last_frame"], ["first_frame","first_frame"], ["last_frame","last_frame"]]) {
    if (raw[key] !== undefined) {
      const values = Array.isArray(raw[key]) ? raw[key] : [raw[key]];
      if (values.length !== 1) throw Error("Expected a single frame");
      add("image", role, values[0]);
    }
  }
  for (const key of ["content", "references", "images", "videos", "audios"]) {
    if (raw[key] === undefined) continue;
    if (!Array.isArray(raw[key]) || raw[key].length > 40) throw Error("Invalid media list");
    for (const item of raw[key]) {
      if (key === "content") {
        if (item?.type === "text" && typeof item.text === "string") prompt += item.text;
        else if (item?.type === "image_url") add("image", item.role, item.image_url?.url);
        else throw Error("Unsupported Kling content");
      } else if (key === "references") add(item?.type, item?.role, item?.source);
      else add(key.slice(0, -1), "reference_" + key.slice(0, -1), item);
    }
  }
  if (!prompt.trim() || Array.from(prompt).length > 20000) throw Error("Expected 1 to 20000 prompt characters");
  const count = role => refs.filter(r => r.role === role).length;
  const first = count("first_frame"), last = count("last_frame");
  if (first > 1 || last > first || (first && refs.length !== first + last)
      || count("reference_image") > 30 || count("reference_video") > 5 || count("reference_audio") > 5
      || (refs.length && count("reference_audio") === refs.length)) throw Error("Incompatible or excessive references");
  const body = { model, prompt, duration, resolution, ratio };
  if (!kling) return { ...body, contract_version: "video-v1", ...(refs.length ? { references: refs } : {}) };
  if (raw.draft !== undefined && raw.draft !== (resolution === "480p")) throw Error("480p requires draft mode and 1080p requires standard mode");
  body.draft = resolution === "480p";
  body.watermark = raw.watermark === undefined ? false : raw.watermark;
  if (raw.generate_audio !== undefined) body.generate_audio = raw.generate_audio;
  if (typeof body.watermark !== "boolean" || (body.generate_audio !== undefined && typeof body.generate_audio !== "boolean")) throw Error("Expected boolean options");
  for (const ref of refs) body[ref.role] = ref.source;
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
  if (ms > 30000 || ms < urls.length * 3000) reject("参考视频每段至少 3 秒，合计不超过 30 秒，请检查素材时长");
  return Math.round(ms / 1000);
}
function draftOrigin(ctx, id) {
  const origin = ctx.originTasks?.find(item => item.taskId === id);
  const data = origin?.data;
  const seconds = integer(data?.usage?.output_video_duration ?? data?.seconds ?? data?.usage?.billing_seconds, 4, 45);
  // MAI can omit draft at completion. Kling exclusively uses 480p for drafts.
  const draft = data?.resolution === "480p" ? data.draft !== false : !data?.resolution && data?.draft;
  if (!seconds || origin.status !== "SUCCESS" || data.model !== KLING || !draft) throw Error("A completed Kling draft is required");
  return { id: taskId(origin.upstreamTaskId), seconds };
}
function videos(body) {
  return (body.references || []).filter(item => item.type === "video").map(item => item.source);
}
export function buildSubmitRequest(ctx) {
  const body = normalize(ctx.requestBody, ctx.upstreamModel || ctx.model);
  const request = { url: endpoint(ctx), method: "POST", headers: { ...auth(ctx), "Content-Type": "application/json" }, body };
  if (body.draft_task_id) body.draft_task_id = draftOrigin(ctx, body.draft_task_id).id;
  const urls = videos(body);
  if (urls.length) request.action = "image_to_video-ref-" + referenceSeconds(ctx, urls);
  return request;
}
export function extractUsage(ctx) {
  const body = normalize(ctx.requestBody, ctx.upstreamModel || ctx.model);
  let seconds = body.draft_task_id ? draftOrigin(ctx, body.draft_task_id).seconds : body.duration;
  if (videos(body).length) {
    const match = /^image_to_video-ref-([1-9]|[12]\d|30)$/.exec(ctx.action || "");
    if (!match) throw Error("Missing measured video duration");
    seconds += +match[1];
  }
  return ctx.usagePurpose === "billing_ratios" ? { seconds } : { seconds, resolution: body.resolution };
}
export function extractUsageOnComplete(ctx, _result, body) {
  const kling = (ctx.upstreamModel || ctx.model) === KLING;
  const usage = body?.usage;
  const seconds = integer(usage?.billing_seconds ?? (kling ? usage?.output_video_duration ?? body?.seconds : undefined), 4, kling ? 45 : 90);
  const output = integer(usage?.output_video_duration, 4, kling ? 45 : 60);
  if (!seconds || (usage?.video_count !== undefined && usage.video_count !== 1)
      || (output && (seconds < output || seconds - output > (kling ? 0 : 30)))) return {};
  return { seconds };
}
export function parseSubmitResponse(ctx, response) {
  if (response.statusCode < 200 || response.statusCode >= 300) throw Error("Video rejected the request (HTTP " + response.statusCode + ")");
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
    let reason = String(body.error?.message || body.fail_reason || "Video generation failed");
    if (ctx.apiKey) reason = reason.split(ctx.apiKey).join("[redacted]");
    return { status: "FAILURE", reason: reason.replace(/https?:\/\/\S+|[\u0000-\u001f]/gi, " ").slice(0, 500) };
  }
  if (!["queued", "in_progress"].includes(body.status)) return { status: "UNKNOWN" };
  return { status: body.status === "queued" ? "QUEUED" : "IN_PROGRESS", progress: Math.max(0, Math.min(99, Number(body.progress) || 0)) + "%" };
}
function downloadUrl(ctx, body) {
  const url = body?.video_url || body?.result?.url || body?.url;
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
    if (ctx.operation !== "create" || ctx.body?.kind !== "json" || ctx.stream) throw Error("Expected asynchronous JSON video generation");
    const requestBody = normalize(ctx.body.value, ctx.model);
    const upgrade = requestBody.draft_task_id;
    return { kind: "submit", model: ctx.model, requestBody,
      action: upgrade || requestBody.references || requestBody.first_frame ? "image_to_video" : "text_to_video",
      ...(upgrade ? { originTaskIds: [upgrade] } : {}) };
  },
  render(_ctx, task) {
    if (task.status === "FAILURE") return { error: { code: "generation_failed", message: task.fail_reason || "Video generation failed" } };
    const data = task.data || {};
    const seconds = integer(data.usage?.output_video_duration ?? data.seconds, 4, 60);
    return seconds ? { seconds, duration: seconds } : {};
  },
} };
