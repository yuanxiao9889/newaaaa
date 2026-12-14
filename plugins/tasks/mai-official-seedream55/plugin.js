function countField(en, zh) {
  return { type: "number", unit: "count", unitLabel: { en: "image", zh: "张" }, description: { en, zh } };
}
export const meta = {
  apiVersion: 1, key: "mai-official-seedream55", name: "MAI Official Seedream 5.5",
  version: "1.0.1", author: { name: "OOpii" }, auth: "api_key", fetchMode: "per_task",
  baseUrl: "https://api.mai-token.com", protocols: ["openai_image"], models: ["seedream-5.5-官"],
  usageSchema: {
    reference_count: countField("Reference image unit price", "输入参考图单价"),
    small_outputs: countField("Output up to 2,601,123 pixels unit price", "不超过 2,601,123 像素的图片或图层单价"),
    large_outputs: countField("Output above 2,601,123 pixels unit price", "超过 2,601,123 像素的图片或图层单价"),
  },
  usageExamples: [
    { label: "1K", facts: { reference_count: 0, small_outputs: 1, large_outputs: 0 } },
    { label: "2K edit", facts: { reference_count: 1, small_outputs: 0, large_outputs: 1 } },
    { label: "Mixed layers", facts: { reference_count: 1, small_outputs: 2, large_outputs: 1 } },
  ],
};
const smallLimit = 2601123;
function pixels(size, request) {
  const match = typeof size === "string" && /^([1-9]\d{0,4})x([1-9]\d{0,4})$/.exec(size);
  if (!match) throw new Error("Expected a WxH pixel size");
  const w = Number(match[1]), h = Number(match[2]);
  if (w*h > 4624220 || (request && (w*h < 921600 || Math.max(w,h) > Math.min(w,h)*16))) throw new Error("Pixel size outside Seedream 5.5 range");
  return w*h;
}
function integer(value, min, max, label) {
  if (!Number.isInteger(value) || value < min || value > max) throw new Error("Invalid " + label);
  return value;
}
function publicURL(value) {
  return typeof value === "string" && /^https?:\/\/(?![^/?#]*@)[^\s/?#]+(?:[/?#]|$)/i.test(value);
}
function decode(input) {
  const resolution = input.resolution ?? input.size ?? "1K";
  if (input.size && input.resolution && input.size !== input.resolution) throw new Error("Conflicting pixel sizes");
  if (!["1K","1.5K","2K"].includes(resolution)) pixels(resolution, true);
  if (input.ratio !== undefined || input.aspect_ratio !== undefined) throw new Error("Use resolution in pixels for aspect ratio");
  const sources = ["reference_images","image","images","image_urls","image_url"].filter(key => input[key] !== undefined);
  if (sources.length > 1) throw new Error("Use one reference image field");
  const refs = sources.length ? input[sources[0]] : [];
  const references = typeof refs === "string" ? [refs] : refs;
  if (!Array.isArray(references) || references.length > 14 || !references.every(publicURL)) throw new Error("Expected up to 14 public reference URLs");
  const options = input.provider_options ?? {};
  if (typeof options !== "object" || Array.isArray(options)) throw new Error("Invalid provider_options");
  const layer = options.layer ?? input.layer ?? false;
  const limit = options.layer_max_count ?? input.layer_max_count;
  const n = integer(input.n ?? 1, 1, 16, "image count");
  if (typeof layer !== "boolean" || (layer && (references.length !== 1 || n !== 1))) throw new Error("Layer decomposition requires one source and n=1");
  if (limit !== undefined && !layer) throw new Error("layer_max_count requires layer mode");
  const prompt = input.prompt ?? "";
  if (typeof prompt !== "string" || (!layer && !prompt.trim())) throw new Error("prompt is required");
  const body = { resolution, n };
  if (prompt.trim()) body.prompt = prompt;
  if (references.length) body.reference_images = references;
  if (layer) {
    body.provider_options = { layer: true };
    if (limit !== undefined) body.provider_options.layer_max_count = integer(limit, 2, 30, "layer_max_count");
  }
  return body;
}
function url(ctx, suffix) { return ctx.baseUrl.replace(/\/+$/, "").replace(/\/v1$/, "") + "/v1/images/tasks" + suffix; }
export function buildSubmitRequest(ctx) {
  return { url: url(ctx, ""), method: "POST", headers: { Authorization: "Bearer "+ctx.apiKey, "Content-Type": "application/json" },
    body: { ...ctx.requestBody, model: ctx.upstreamModel || "seedream-5.5" } };
}
export function buildQueryRequest(ctx) {
  if (!/^[\w-]+$/.test(ctx.taskId || "")) throw new Error("Invalid image task ID");
  return { url: url(ctx, "/"+ctx.taskId), method: "GET", headers: { Authorization: "Bearer "+ctx.apiKey } };
}
function outputs(body) {
  const items = body.images?.length ? body.images : body.data;
  if (!Array.isArray(items) || !items.length || items.length > 30 || items.some(item => !publicURL(item?.url))) throw new Error("Invalid Seedream output");
  return items;
}
function failureReason(ctx, body) {
  const candidates = [body.error?.message, body.error, body.fail_reason, body.message, body.error?.code];
  let message = candidates.find(value => typeof value === "string" && value.trim());
  if (!message) return "Seedream generation failed";
  if (ctx.apiKey) message = message.split(ctx.apiKey).join("[redacted]");
  return message.replace(/\bBearer\s+[^\s,;]+/gi, "Bearer [redacted]")
    .replace(/(?:https?:\/\/|data:[\w.+/-]+[;,])[^\s<>"']+/gi, "[redacted]")
    .replace(/[\u0000-\u001f\u007f]/g, " ").trim().slice(0, 500) || "Seedream generation failed";
}
export function parseTaskResult(ctx, body) {
  if (!body || typeof body !== "object") return { status: "UNKNOWN" };
  if (body.error || ["failed","cancelled","canceled","expired"].includes(body.status)) {
    return { status: "FAILURE", reason: failureReason(ctx, body) };
  }
  if (["completed","succeeded"].includes(body.status)) return { status: "SUCCESS", progress: "100%", url: outputs(body)[0].url };
  if (["queued","pending","submitted"].includes(body.status)) return { status: "SUBMITTED", progress: "0%" };
  if (["in_progress","processing","running"].includes(body.status)) return { status: "IN_PROGRESS" };
  return { status: "UNKNOWN" };
}
export function parseSubmitResponse(ctx, response) {
  const body = response.body, id = body?.task_id || body?.id;
  const immediate = parseTaskResult(ctx, body);
  if (typeof id !== "string" || !/^[\w-]+$/.test(id)) {
    throw new Error(immediate.status === "FAILURE" ? immediate.reason : "Missing Seedream task ID");
  }
  return { taskId: id, taskData: body, ...(["SUCCESS","FAILURE"].includes(immediate.status) ? { immediate } : {}) };
}
export function extractUsage(ctx) {
  const body = ctx.requestBody;
  const count = body.provider_options?.layer ? (body.provider_options.layer_max_count ?? 8) : body.n;
  const size = body.resolution;
  const large = size === "2K" || (!["1K","1.5K","2K"].includes(size) && pixels(size, true) > smallLimit);
  return { reference_count: (body.reference_images || []).length, small_outputs: large ? 0 : count, large_outputs: large ? count : 0 };
}
export function extractUsageOnComplete(ctx, result, body) {
  if (result.status !== "SUCCESS") return {};
  const items = outputs(body);
  const large = items.filter(item => pixels(item.size, false) > smallLimit).length;
  // The host retains the reference count from its immutable admission snapshot.
  return { small_outputs: items.length - large, large_outputs: large };
}
export const protocols = { openai_image: {
  decodeRequest(ctx) {
    if (ctx.body.kind !== "json") throw new Error("Use JSON with public reference URLs");
    const requestBody = decode(ctx.body.value);
    return { kind: "submit", model: ctx.model, action: requestBody.reference_images ? "image_edit" : "image_generate", requestBody };
  },
  render(ctx, task) {
    return { created: task.data.created, data: outputs(task.data).map(({ url, size, layer }) => ({
      url, size, ...(layer ? { layer, revised_prompt: JSON.stringify({ kind: "oopii.seedream-layer.v1", size, layer }) } : {}),
    })) };
  },
} };
