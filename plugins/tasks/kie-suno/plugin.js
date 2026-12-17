// https://docs.kie.ai/suno-api/generate-music
// Only creation goes through the relay's single-dispatch service.
// https://docs.kie.ai/suno-api/generate-lyrics
const LYRICS = "suno_lyrics";
const MODEL = "suno-v6.1";
export const meta = {
  apiVersion: 1, key: "kie-suno", name: "Kie Suno V6.1", version: "1.1.0",
  author: { name: "OOpii" }, website: "https://kie.ai/music-api", icon: "text:音乐",
  auth: "api_key", baseUrl: "http://kie-suno-lyrics:8080", allowedHosts: ["api.kie.ai"],
  models: [MODEL, LYRICS], fetchMode: "per_task",
  description: { en: "Suno V6.1 music in Standard and Max modes, plus standalone lyrics", zh: "Suno V6.1 标准与 Max 模式音乐生成及独立写词" },
  routes: [
    { method: "POST", path: "/kie-suno/submit/music", type: "submit", models: [MODEL], decode: "submit", render: "created" },
    { method: "POST", path: "/kie-suno/submit/lyrics", type: "submit", models: [LYRICS], decode: "lyrics", render: "created" },
    { method: "GET", path: "/kie-suno/fetch/:task_id", type: "query", render: "task" },
  ],
  usageSchema: {
    requests: { type: "number", unit: "count", unitLabel: { en: "request", zh: "次" },
      description: { en: "Music generation unit price", zh: "音乐生成单价" } },
    mode: { enum: ["standard", "max"], description: { en: "Generation mode", zh: "生成模式" },
      enumLabels: { standard: { en: "Standard", zh: "标准" }, max: { en: "Max", zh: "Max" } } },
  },
  usageProfiles: [{
    models: [LYRICS],
    schema: { requests: { type: "number", unit: "count", unitLabel: { en: "request", zh: "次" },
      description: { en: "Lyrics generation unit price", zh: "歌词生成单价" } } },
    examples: [{ label: "Lyrics", facts: { requests: 1 } }],
  }],
  usageExamples: [
    { label: "Standard", facts: { requests: 1, mode: "standard" } },
    { label: "Max", facts: { requests: 1, mode: "max" } },
  ],
};

function taskId(id) {
  if (typeof id !== "string" || !/^[A-Za-z0-9_-]{1,256}$/.test(id)) throw new Error("Invalid Suno task ID");
  return id;
}
function musicInput(body) {
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  if (body.model !== MODEL) throw new Error("Expected suno-v6.1");
  const flags = ["custom_mode", "instrumental", "max_mode"];
  const limits = { title: 80, style: 1000, lyrics: 5000, prompt: body.custom_mode ? 5000 : 3000 };
  const input = { model: "V6_1" };
  for (const field of Object.keys(body)) {
    if (field !== "model" && !flags.includes(field) && !Object.hasOwn(limits, field)) throw new Error("Unsupported Suno parameter");
  }
  for (const field of flags) {
    if (body[field] !== undefined && typeof body[field] !== "boolean") throw new Error(field + " must be a boolean");
    input[field] = body[field] === true;
  }
  if (input.max_mode && !input.custom_mode) throw new Error("Max mode requires custom_mode=true");
  for (const field of Object.keys(limits)) {
    if (body[field] === undefined) continue;
    if (typeof body[field] !== "string" || Array.from(body[field]).length > limits[field]) throw new Error("Invalid " + field);
    if (body[field].trim()) input[field] = body[field].trim();
  }
  if (input.custom_mode) {
    if (!input.title) throw new Error("Custom mode requires a title");
    if (input.instrumental && (input.lyrics || input.prompt)) throw new Error("Use style for custom instrumental music");
    if (input.lyrics && input.prompt) throw new Error("Choose lyrics or prompt");
  } else if (input.title) {
    throw new Error("Title requires custom mode");
  }
  if (!input.prompt && !input.style && !input.lyrics) throw new Error("Provide a prompt, style or lyrics");
  return input;
}

function lyricsInput(body) {
  if (!body || body.model !== LYRICS || Object.keys(body).some(k => k !== "model" && k !== "prompt")
    || typeof body.prompt !== "string" || !body.prompt.trim() || Array.from(body.prompt).length > 200) {
    throw new Error("Expected suno_lyrics and a prompt of 1 to 200 characters");
  }
  return { prompt: body.prompt.trim() };
}

export function buildSubmitRequest(ctx) {
  const lyrics = ctx.requestBody.model === LYRICS;
  if (ctx.model && ctx.model !== ctx.requestBody.model) throw new Error("Unexpected Suno model");
  return { method: "POST", url: ctx.baseUrl + "/api/v1/jobs/createTask", action: lyrics ? "lyrics" : "music",
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json",
      "Idempotency-Key": taskId(ctx.publicTaskId) },
    body: lyrics ? { model: "ai-music-api/generate-lyrics", input: lyricsInput(ctx.requestBody) }
      : { model: "ai-music-api/generate", input: musicInput(ctx.requestBody) } };
}

// Charge one accepted generation regardless of track count. Settlement retains
// the frozen submission facts, even if the vendor omits max_mode in its result.
export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return null;
  if (ctx.requestBody.model === LYRICS) {
    lyricsInput(ctx.requestBody);
    return { requests: 1 };
  }
  return { requests: 1, mode: musicInput(ctx.requestBody).max_mode ? "max" : "standard" };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp.body || {};
  if (body.code !== 200 || !body.data) throw new Error("Kie submission not acknowledged");
  return { taskId: taskId(body.data.taskId) };
}

export function buildQueryRequest(ctx) {
  return { url: "https://api.kie.ai/api/v1/jobs/recordInfo?taskId=" + taskId(ctx.taskId),
    method: "GET", headers: { Authorization: "Bearer " + ctx.apiKey } };
}

function kieResult(body) {
  if (!body || body.code !== 200 || !body.data || body.data.state !== "success") return [];
  let result = body.data.resultJson;
  if (typeof result === "string") {
    try { result = JSON.parse(result); } catch { return []; }
  }
  if (!result || (result.code !== undefined && result.code !== 200)) return [];
  return result;
}

function lyricChoices(body) {
  const result = kieResult(body);
  const rows = result.resultObject?.lyricsData || result.data;
  if (!Array.isArray(rows) || rows.length > 8) return [];
  const choices = [];
  for (const row of rows) {
    if (!row || row.error_message || (row.status && !["complete", "success"].includes(String(row.status).toLowerCase()))
      || typeof row.text !== "string" || !row.text.trim() || Array.from(row.text).length > 5000) continue;
    const clean = (text, limit) => typeof text === "string" ? Array.from(text.trim()).slice(0, limit).join("") : "";
    choices.push({ title: clean(row.title, 80), text: row.text.trim(), tags: clean(row.tags, 1000) });
  }
  return choices;
}

function kieSongs(body) {
  const result = kieResult(body);
  const tracks = Array.isArray(result) ? result : result.data || result.resultUrls;
  if (!Array.isArray(tracks) || tracks.length > 8) return [];
  const urls = tracks.map(track => typeof track === "string" ? track : track && track.audio_url);
  if (!urls.every(url => typeof url === "string" && /^https:\/\/[^\s/]+\/\S+$/.test(url))) return [];
  return Array.from(new Set(urls));
}

export function parseTaskResult(ctx, body) {
  const data = body && body.code === 200 && body.data;
  if (!data || data.taskId !== ctx.taskId) return { status: "UNKNOWN" };
  if (data.state === "fail") return { status: "FAILURE", reason: "Suno generation failed" };
  if (data.state === "waiting" || data.state === "queuing") return { status: "QUEUED" };
  if (data.state === "generating") return { status: "IN_PROGRESS" };
  if (ctx.model === LYRICS || ctx.action === "lyrics") {
    if (data.state !== "success") return { status: "UNKNOWN" };
    return lyricChoices(body).length ? { status: "SUCCESS", progress: "100%" }
      : { status: "FAILURE", reason: "Suno lyrics unavailable" };
  }
  return kieSongs(body).length ? { status: "SUCCESS", progress: "100%" } : { status: "UNKNOWN" };
}

export function listArtifacts(task) {
  if (task.action === "lyrics" || task.status !== "SUCCESS") return [];
  return kieSongs(task.data).map((url, i) => ({ key: "audio-" + i, type: "audio", mimeType: "audio/mpeg" }));
}

export function buildContentRequest(ctx) {
  const url = kieSongs(ctx.data).find((item, i) => "audio-" + i === ctx.artifactKey);
  if (!url) throw new Error("artifact_not_found");
  return { url, method: ctx.clientRequest.method, credentialless: true };
}

export const native = {
  submit(ctx) {
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
    musicInput(ctx.body.value);
    return { kind: "submit", model: MODEL, action: "music", requestBody: ctx.body.value };
  },
  lyrics(ctx) {
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
    lyricsInput(ctx.body.value);
    return { kind: "submit", model: LYRICS, action: "lyrics", requestBody: ctx.body.value };
  },
  created(ctx, task) { return { code: "success", data: task.task_id }; },
  task(ctx, task) {
    const choices = task.status === "SUCCESS" ? lyricChoices(task.data) : [];
    return { code: "success", data: { task_id: task.task_id, status: task.status, progress: task.progress,
      fail_reason: task.status === "FAILURE" ? "Suno generation failed" : "", data: choices.length ? choices : null } };
  },
};
