// https://docs.kie.ai/market/grok-imagine-image-2-0/image-to-image
// The relay-local submit service uploads inline references before the one
// billable POST. Polling always uses the original Kie job.
const MODEL = "grok-imagine-image-2.0";
const PREFIX = "grok-imagine-image-2-0/";
const RATIOS = ["1:1", "2:3", "3:2", "16:9", "9:16"];

export const meta = {
  apiVersion: 1, key: "kie-grok", name: "Kie Grok Imagine Image 2.0", version: "1.0.1",
  author: { name: "OOpii" }, website: "https://kie.ai/grok-imagine-image-2",
  description: { en: "Grok Imagine Image 2.0 generation and editing", zh: "Grok Imagine Image 2.0 图片生成与编辑" },
  auth: "api_key", baseUrl: "http://kie-grok-submit:8080", allowedHosts: ["api.kie.ai"],
  models: [MODEL], fetchMode: "per_task", protocols: ["openai_image"],
  usageSchema: { image_count: {
    type: "number", unit: "count", unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  } },
};

function reference(item) {
  let url = item;
  if (item && typeof item === "object" && !Array.isArray(item)) {
    if (item.url !== undefined && item.image_url !== undefined) throw new Error("Ambiguous image URL");
    url = item.url ?? item.image_url;
  }
  if (typeof url !== "string" || url.length > 42 * 1024 * 1024 ||
      !(/^data:image\/(png|jpeg|webp);base64,./i.test(url) || (url.length <= 8192 && /^https:\/\/[^/\s@]+\/\S+$/i.test(url)))) {
    throw new Error("Expected a JPEG, PNG or WebP reference or HTTPS image URL");
  }
  return url;
}

function job(ctx) {
  const edit = ctx.operation === "edit";
  const body = ctx.body;
  if (!edit && ctx.operation !== "generate") throw new Error("Unsupported image operation");
  if (body?.kind !== "json" || !body.value || Array.isArray(body.value) || typeof body.value !== "object") {
    throw new Error("Grok expects a JSON image request");
  }
  const b = body.value;
  if (b.n !== undefined && b.n !== 1 && b.n !== "1") throw new Error("Grok requires n=1");
  if (b.mask !== undefined || b.mask_indexs !== undefined || b.task_id !== undefined ||
      b.parameters !== undefined || b.input !== undefined || b.reference_images !== undefined) {
    throw new Error("Use prompt and image or images for Grok editing");
  }
  if (typeof b.prompt !== "string" || !b.prompt.trim() || Array.from(b.prompt).length > 8000) {
    throw new Error("Grok requires a prompt of 1 to 8000 characters");
  }
  const fields = ["image", "images", "image_urls", "image_url"].filter(key => b[key] !== undefined);
  if (fields.length !== (edit ? 1 : 0)) throw new Error("Use one image field on the edits endpoint only");
  const ratio = b.aspect_ratio === undefined ? (edit ? "auto" : "1:1") : b.aspect_ratio;
  if (!RATIOS.includes(ratio) && !(edit && ratio === "auto")) throw new Error("Unsupported aspect ratio on Kie Grok");
  // Kie offers only its standard output. Never silently reduce a 2K job.
  if ((b.resolution !== undefined && !["1k", "1K"].includes(b.resolution)) ||
      (b.quality !== undefined && b.quality !== "medium") || b.size !== undefined || b.image_size !== undefined) {
    throw new Error("Kie Grok supports the default 1K medium profile only");
  }
  const input = { prompt: b.prompt, aspect_ratio: ratio };
  if (edit) {
    const value = b[fields[0]];
    const refs = Array.isArray(value) ? value : [value];
    if (!refs.length || refs.length > 5) throw new Error("Grok edits require 1 to 5 images");
    input.image_urls = refs.map(reference);
  }
  return { model: PREFIX + (edit ? "image-edit" : "text-to-image"), input };
}

export const protocols = { openai_image: {
  decodeRequest(ctx) {
    return { kind: "submit", model: ctx.model, action: ctx.operation === "edit" ? "image_edit" : "image_generate",
      requestBody: job(ctx) };
  },
  render(ctx, task) {
    const url = imageURL(task.data);
    if (!url) throw new Error("Grok task did not return an image");
    return { data: [{ url }] };
  },
} };

function id(value) {
  if (typeof value !== "string" || !/^[A-Za-z0-9_-]{1,256}$/.test(value)) throw new Error("Invalid Grok task ID");
  return value;
}

export function buildSubmitRequest(ctx) {
  if ((ctx.upstreamModel || ctx.model) !== MODEL) throw new Error("Unexpected Grok model");
  return { method: "POST", url: ctx.baseUrl.replace(/\/+$/, "") + "/api/v1/jobs/createTask",
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json",
      "Idempotency-Key": id(ctx.publicTaskId) }, body: ctx.requestBody };
}

export function parseSubmitResponse(ctx, response) {
  if (response.body?.code !== 200) throw new Error("Grok submission not acknowledged");
  return { taskId: id(response.body.data?.taskId) };
}

export function buildQueryRequest(ctx) {
  return { method: "GET", url: "https://api.kie.ai/api/v1/jobs/recordInfo?taskId=" + id(ctx.taskId),
    headers: { Authorization: "Bearer " + ctx.apiKey } };
}

function imageURL(body) {
  if (body?.code !== 200 || body.data?.state !== "success") return null;
  let result = body.data.resultJson ?? body.data.result;
  if (typeof result === "string") {
    try { result = JSON.parse(result); } catch { return null; }
  }
  const urls = result?.resultUrls;
  if (!Array.isArray(urls) || urls.length !== 1 || typeof urls[0] !== "string" ||
      !/^https:\/\/[^/\s@]+\/\S+$/i.test(urls[0])) return null;
  return urls[0];
}

// Keep the safety signal for the gateway's retry policy. Provider messages
// can contain prompt text or signed URLs, so only return known categories.
function failureReason(data) {
  const code = String(data.failCode ?? "");
  const evidence = code + " " + String(data.failMsg ?? "");
  if (/safe|nsfw|moderat|content[ _.-]*(policy|filter)|sensitiv|prohibited|inappropriate|violat|安全|审核|违规|内容政策|敏感词/i.test(evidence)) {
    return "Grok content safety rejection";
  }
  if (code === "500" && /internal error/i.test(evidence)) return "Grok internal error (500)";
  return /^[45]\d\d$/.test(code) ? "Grok image task failed (" + code + ")" : "Grok image task failed";
}

export function parseTaskResult(ctx, body) {
  const data = body?.code === 200 && body.data;
  if (!data || data.taskId !== ctx.taskId) return { status: "UNKNOWN" };
  if (["waiting", "queuing"].includes(data.state)) return { status: "QUEUED" };
  if (data.state === "generating") return { status: "IN_PROGRESS" };
  if (data.state === "fail") return { status: "FAILURE", reason: failureReason(data) };
  const url = imageURL(body);
  return url ? { status: "SUCCESS", url, progress: "100%" } : { status: "UNKNOWN" };
}

// Every accepted request creates exactly one single-output Kie job.
export function extractUsage() { return { image_count: 1 }; }
export function extractUsageOnComplete(ctx, result, body) {
  return result.status === "SUCCESS" && body?.data?.taskId === ctx.taskId && imageURL(body) ? { image_count: 1 } : {};
}
