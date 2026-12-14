const publicModel = "seedream-5.5（官4K）";
const upstreamModel = "doubao-seedream-5.5";
const ratios = ["1:1", "4:3", "3:4", "16:9", "9:16", "3:2", "2:3", "21:9"];
const tiers = ["1K", "1.5K", "2K", "3K"];
export const meta = {
  apiVersion: 1, key: "mai-doubao-seedream55", version: "1.0.0", name: "MAI Doubao Seedream 5.5",
  author: { name: "OOpii" }, auth: "api_key", baseUrl: "https://api.mai-token.com",
  fetchMode: "per_task", protocols: ["openai_image"], models: [publicModel],
  usageSchema: {
    size_tier: { enum: ["small", "medium", "large"],
      description: { en: "Output pixel tier", zh: "输出像素档位" } },
    image_count: { type: "number", unit: "count", unitLabel: { en: "image", zh: "张" },
      description: { en: "Image generation unit price", zh: "图片生成单价" } },
  },
  usageExamples: ["small", "medium", "large"].map((size_tier, i) => ({
    label: ["1K / 1.5K", "2K", "3K"][i], facts: { size_tier, image_count: 1 },
  })),
};
function check(condition, message) { if (!condition) throw new Error(message); }
function tierFor(value) { return value === "3K" ? "large" : value === "2K" || value === "auto" ? "medium" : "small"; }
function dimensions(size) {
  const match = typeof size === "string" && /^([1-9]\d{0,3})x([1-9]\d{0,3})$/.exec(size);
  check(match, "Unsupported Seedream size");
  const w = Number(match[1]), h = Number(match[2]), area = w * h;
  check(w <= 8192 && h <= 8192 && area <= 16777216 && Math.max(w,h) <= 16 * Math.min(w,h), "Invalid Seedream pixel dimensions");
  return area <= 2610000 ? "small" : area <= 6000000 ? "medium" : "large";
}
function sizeFields(input) {
  const resolution = input.resolution ?? input.output_resolution;
  if (resolution !== undefined) check(tiers.includes(resolution) || resolution === "auto", "Unsupported Seedream resolution");
  const size = input.size ?? resolution ?? "2K";
  const ratio = input.ratio ?? input.aspect_ratio;
  if (ratio !== undefined) check(ratios.includes(ratio) || ratio === "auto", "Unsupported Seedream ratio");
  if (ratios.includes(size)) {
    check(!ratio || ratio === "auto" || ratio === size, "Conflicting aspect ratios");
    return { args: { size, resolution: resolution ?? "2K" }, tier: tierFor(resolution ?? "2K") };
  }
  const named = tiers.includes(size) || size === "auto";
  const tier = named ? tierFor(size) : dimensions(size);
  check(resolution === undefined || (named ? size === resolution : tier === tierFor(resolution)), "Conflicting Seedream sizes");
  return { args: { size, ...(ratio ? { ratio } : {}) }, tier };
}
const publicUrl = value => typeof value === "string" && /^https?:\/\/(?![^/?#]*@)[^\s/?#]+(?:[/?#]|$)/i.test(value);
function normalize(ctx) {
  check(ctx.body && ["json", "multipart"].includes(ctx.body.kind), "Use JSON or multipart image input");
  const input = ctx.body.kind === "json" ? ctx.body.value : {};
  if (ctx.body.kind === "multipart") for (const [name, values] of Object.entries(ctx.body.fields || {})) {
    check(Array.isArray(values) && values.length === 1, "Duplicate multipart field");
    input[name] = values[0];
  }
  check(input && typeof input.prompt === "string" && input.prompt.trim() && [...input.prompt].length <= 5000, "Prompt must contain 1–5000 characters");
  check(String(input.n ?? 1) === "1" && !input.mask && !input.layer && !input.provider_options?.layer
    && ![true, "true"].includes(input.stream) && (!input.sequential_image_generation || input.sequential_image_generation === "disabled"), "Use one unmasked image per request");
  const format = input.output_format ?? "png";
  check(["png", "jpeg", "jpg"].includes(format) && [undefined, "auto", "opaque"].includes(input.background), "Unsupported image format or background");
  const sizes = sizeFields(input);
  const files = ctx.body.files || [];
  const keys = ["image_urls","image","images","reference_images","image_url","image[]"].filter(k => input[k] !== undefined);
  check(keys.length <= 1 && (!files.length || !keys.length), "Use one source for reference images");
  const raw = keys.length ? input[keys[0]] : [];
  const refs = Array.isArray(raw) ? raw : [raw];
  check(files.length + refs.length <= 10, "Up to 10 reference images are supported");
  for (const ref of refs) check(publicUrl(ref) || (typeof ref === "string" && /^data:image\/[\w.+-]+;base64,[\w+/=\r\n]+$/.test(ref)), "Invalid image reference");
  for (const file of files) check(["image","image[]"].includes(file.field) && typeof file.ref === "string" && file.ref.startsWith("request_file:")
    && !(file.size > 20*1024*1024), "Invalid reference image file");
  const body = { prompt: input.prompt, ...sizes.args, n: 1, "async": true, watermark: false, response_format: "url",
    output_format: format === "jpg" ? "jpeg" : format, ...(refs.length ? { image_urls: refs } : {}) };
  return { body, tier: sizes.tier, files };
}
const endpoint = ctx => ctx.baseUrl.replace(/\/+$/, "").replace(/\/v1$/, "") + "/v1/images/";
function validId(id) { return typeof id === "string" && /^[A-Za-z0-9][A-Za-z0-9_.:-]{0,254}$/.test(id); }
export function buildSubmitRequest(ctx) {
  check(ctx.upstreamModel === upstreamModel && validId(ctx.publicTaskId), "Invalid Seedream channel mapping or public task ID");
  const { body, files } = ctx.requestBody, values = { model: upstreamModel, ...body };
  const headers = { Authorization: "Bearer " + ctx.apiKey, "Idempotency-Key": ctx.publicTaskId };
  if (!files.length) return { url: endpoint(ctx) + "generations", method: "POST", headers: { ...headers, "Content-Type": "application/json" }, body: values };
  return { url: endpoint(ctx) + "edits", method: "POST", headers, bodyType: "multipart",
    parts: Object.entries(values).map(([name, value]) => ({ name, value: String(value) })).concat(
      files.map(file => ({ name: "image[]", fileRef: file.ref, filename: file.filename || "image.png" }))) };
}
export function buildQueryRequest(ctx) {
  check(validId(ctx.taskId), "Invalid Seedream task ID");
  return { url: endpoint(ctx) + "generations/" + ctx.taskId, method: "GET", headers: { Authorization: "Bearer " + ctx.apiKey } };
}
export function parseTaskResult(ctx, body) {
  if (body?.error || ["failed","failure","cancelled","canceled","expired"].includes(body?.status)) {
    let reason = String(body?.error?.message || body?.message || "Seedream image generation failed");
    if (ctx.apiKey) reason = reason.split(ctx.apiKey).join("[redacted]");
    return { status: "FAILURE", reason: reason.replace(/https?:\/\/\S+|Bearer\s+\S+/gi,"[redacted]").slice(0,500) };
  }
  if (["completed","succeeded"].includes(body?.status)) {
    const url = body.data?.[0]?.url || body.urls?.[0];
    return publicUrl(url) ? { status: "SUCCESS", progress: "100%", url } : { status: "FAILURE", reason: "Seedream returned no image URL" };
  }
  if (["queued","pending","submitted"].includes(body?.status)) return { status: "SUBMITTED" };
  if (["in_progress","processing","running"].includes(body?.status)) return { status: "IN_PROGRESS" };
  return { status: "UNKNOWN" };
}
export function parseSubmitResponse(ctx, response) {
  const body = response.body, id = body?.task_id || body?.id, result = parseTaskResult(ctx, body);
  check(validId(id), result.reason || "Missing Seedream task ID");
  return { taskId: id, taskData: body, ...(["SUCCESS","FAILURE"].includes(result.status) ? { immediate: result } : {}) };
}
export function extractUsage(ctx) { return { size_tier: ctx.requestBody.tier, image_count: 1 }; }
export const protocols = { openai_image: {
  decodeRequest(ctx) {
    const requestBody = normalize(ctx);
    return { kind: "submit", model: ctx.model, action: requestBody.body.image_urls || requestBody.files.length ? "image_edit" : "image_generate", requestBody };
  },
  render(ctx, task) {
    const result = parseTaskResult(ctx, task.data);
    check(result.status === "SUCCESS", "No completed Seedream image");
    return { created: task.data.created, data: [{ url: result.url }] };
  },
} };
