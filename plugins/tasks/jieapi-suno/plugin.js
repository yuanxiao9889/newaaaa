// JieAPI Suno native contract: https://jieapi.apifox.cn/485644081e0
// The desktop sends Suno aliases. JieAPI validates numeric, hyphenated versions.
const JIEAPI_VERSIONS = {
  "chirp-v3.0": "chirp-v3-0", "chirp-v3.5": "chirp-v3-5", "chirp-v4": "chirp-v4",
  "chirp-auk": "chirp-v4-5", "chirp-bluejay": "chirp-v4-5-plus", "chirp-crow": "chirp-v5",
  "chirp-v6": "chirp-v6",
};
const VERSIONS = Object.keys(JIEAPI_VERSIONS);
export const meta = {
  apiVersion: 1, key: "jieapi-suno", name: "JieAPI / Pidoi Suno", version: "1.3.0",
  allowedHosts: ["pidoi.com"],
  author: { name: "OOpii" }, baseUrl: "https://jieapi.com", auth: "api_key", icon: "text:音乐",
  models: ["suno_music", "suno-v6", "suno_lyrics"], fetchMode: "per_task",
  description: { en: "Suno music via Pidoi or JieAPI and lyrics via JieAPI", zh: "通过 Pidoi 或 JieAPI 生成 Suno 音乐，通过 JieAPI 生成歌词" },
  routes: [
    { method: "POST", path: "/jieapi-suno/submit/:action", type: "submit", decode: "submit", render: "created" },
    { method: "GET", path: "/jieapi-suno/fetch/:task_id", type: "query", render: "task" },
  ],
  usageSchema: { clips: { type: "number", unit: "count", description: { en: "Song or lyrics generation unit price", zh: "生成歌曲或歌词单价" } } },
  usageExamples: [{ label: "Pidoi music", facts: { clips: 1 } }, { label: "JieAPI music", facts: { clips: 2 } }],
};

function normalize(action, input) {
  if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("JSON body required");
  if (action === "music" && (input.max_mode !== undefined && input.max_mode !== false ||
      input.model === "suno-v6.1")) throw new Error("Use the Kie Suno endpoint for V6.1 and Max mode");
  const body = {};
  for (const field of ["prompt", "tags", "title", "gpt_description_prompt"]) {
    if (input[field] !== undefined) {
      if (typeof input[field] !== "string" || input[field].length > 20000) throw new Error("invalid " + field);
      body[field] = input[field].trim();
    }
  }
  if (action === "lyrics") {
    if (!body.prompt) throw new Error("prompt required");
    return { prompt: body.prompt };
  }
  if (action !== "music") throw new Error("invalid action");
  if (!body.prompt && !body.gpt_description_prompt && !(input.make_instrumental === true && body.tags)) throw new Error("prompt required");
  const mv = input.model === "suno-v6" && input.mv === undefined ? "chirp-v6" : input.mv;
  if (!VERSIONS.includes(mv)) throw new Error("invalid Suno version");
  if (input.model !== undefined && input.model !== musicModel(mv)) throw new Error("Suno model and version do not match");
  if (input.make_instrumental !== undefined && typeof input.make_instrumental !== "boolean") throw new Error("invalid instrumental flag");
  body.mv = mv;
  body.make_instrumental = input.make_instrumental === true;
  return body;
}

function musicModel(mv) {
  return mv === "chirp-v6" ? "suno-v6" : "suno_music";
}

// https://zizi.pidoi.com/docs/index.html#suno-music
// Only POST goes through the private dispatch guard. Queries and MP3s go directly to Pidoi.
const PIDOI_API = "https://pidoi.com/v1/audio/generations/";
function pidoi(ctx) { return ctx.baseUrl === "http://pidoi-suno-submit:8080"; }
function taskId(id) {
  if (typeof id !== "string" || !/^[A-Za-z0-9_-]{1,256}$/.test(id)) throw new Error("Invalid Suno task ID");
  return id;
}
function pidoiBody(input) {
  const body = { model: "suno", instrumental: input.make_instrumental };
  for (const [field, limit] of [["gpt_description_prompt", 3000], ["prompt", 5000], ["tags", 1000], ["title", 100]]) {
    if (Array.from(input[field] || "").length > limit) throw new Error("Suno " + field + " is too long");
  }
  if (input.gpt_description_prompt) {
    if (input.prompt || input.tags || input.title) throw new Error("Choose either inspiration or custom mode");
    return { ...body, mode: "simple", prompt: input.gpt_description_prompt };
  }
  if (body.instrumental && !input.tags) throw new Error("Instrumental music requires a style");
  body.mode = "advanced";
  if (!body.instrumental && input.prompt) body.lyrics = input.prompt;
  if (input.tags) body.tags = input.tags;
  if (input.title) body.title = input.title;
  return body;
}
export function buildSubmitRequest(ctx) {
  const action = String(ctx.action || "music").toLowerCase();
  const body = normalize(action, ctx.requestBody);
  if (action === "music" && ctx.model && ctx.model !== musicModel(body.mv)) throw new Error("Suno model and version do not match");
  if (pidoi(ctx)) {
    if (action !== "music" || body.mv === "chirp-v6") throw new Error("Pidoi only supports suno_music");
    return { url: ctx.baseUrl + "/v1/audio/generations", method: "POST", action,
      headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json",
        "Idempotency-Key": taskId(ctx.publicTaskId) },
      body: pidoiBody(body) };
  }
  if (action === "music") body.mv = JIEAPI_VERSIONS[body.mv];
  return { url: ctx.baseUrl + "/suno/submit/" + action, method: "POST",
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json" },
    body, action };
}
export function parseSubmitResponse(ctx, resp) {
  const body = resp.body || {};
  if (pidoi(ctx)) return { taskId: taskId(body.task_id || body.id) };
  if (body.code !== "success" || typeof body.data !== "string" || !/^[A-Za-z0-9_-]{1,256}$/.test(body.data)) throw new Error("Suno submission not acknowledged");
  return { taskId: body.data };
}
export function buildQueryRequest(ctx) {
  if (pidoi(ctx)) return { url: PIDOI_API + taskId(ctx.taskId), method: "GET", headers: { Authorization: "Bearer " + ctx.apiKey } };
  if (!/^[A-Za-z0-9_-]{1,256}$/.test(ctx.taskId)) throw new Error("invalid task id");
  return { url: ctx.baseUrl + "/suno/fetch/" + ctx.taskId, method: "GET", headers: { Authorization: "Bearer " + ctx.apiKey } };
}
// The host persists the raw poll envelope, not the normalized hook result.
function trackIndexes(body) {
  const indexes = new Set();
  if (body && Array.isArray(body.audios)) {
    for (const audio of body.audios) {
      if (audio && audio.status === "completed" && Number.isSafeInteger(audio.index) && audio.index >= 0) indexes.add(audio.index);
    }
  }
  return Array.from(indexes);
}
export function parseTaskResult(ctx, body) {
  if (pidoi(ctx)) {
    if (!body || (body.task_id || body.id) !== ctx.taskId || (body.id && body.id !== ctx.taskId)) return { status: "UNKNOWN" };
    if (body.status === "failed") return { status: "FAILURE", reason: "Suno generation failed" };
    if (body.status === "queued" || body.status === "in_progress") {
      return { status: body.status === "queued" ? "QUEUED" : "IN_PROGRESS",
        progress: Number.isInteger(body.progress) && body.progress >= 0 && body.progress <= 100 ? body.progress + "%" : "0%" };
    }
    if (body.status !== "completed" || !trackIndexes(body).length) return { status: "UNKNOWN" };
    return { status: "SUCCESS", progress: "100%" };
  }
  if (!body || body.code !== "success" || !body.data || body.data.task_id !== ctx.taskId) throw new Error("invalid Suno task response");
  const task = body.data;
  if (!["NOT_START", "SUBMITTED", "QUEUED", "IN_PROGRESS", "SUCCESS", "FAILURE"].includes(task.status)) throw new Error("unknown Suno status");
  if (task.status === "SUCCESS" && String(ctx.action).toLowerCase() !== "lyrics" &&
      (!Array.isArray(task.data) || !task.data.length || !task.data.every(song => song && song.id && song.audio_url))) {
    throw new Error("Suno music result is incomplete");
  }
  return { status: task.status, reason: task.status === "FAILURE" ? "Suno generation failed" : "",
    progress: task.progress, data: task.data, finishTime: task.finish_time || 0 };
}
export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return null;
  if (pidoi(ctx)) return { clips: 1 };
  return { clips: String(ctx.action).toLowerCase() === "lyrics" ? 1 : 2 };
}
export function extractUsageOnComplete(task, result, body) {
  if (pidoi(task)) return { clips: 1 };
  return { clips: Array.isArray(body) ? body.length : 1 };
}
function songs(task) {
  if (Array.isArray(task.data)) return task.data;
  // Preserve artifact keys for completed Kie jobs submitted before the model split.
  if (task.data && task.data.code === 200 && task.data.data && task.data.data.state === "success") {
    try {
      const tracks = JSON.parse(task.data.data.resultJson).data;
      if (Array.isArray(tracks)) return tracks.filter(track => track && typeof track.audio_url === "string")
        .map(track => ({ id: track.audio_url, audio_url: track.audio_url }));
    } catch { return []; }
    return [];
  }
  const result = task.data && task.data.code === "success" && task.data.data;
  return result && result.status === "SUCCESS" && Array.isArray(result.data) ? result.data : [];
}
function key(song) { return "audio-" + utils.hmacSHA256(String(song.id), "oopii:jieapi-suno:audio"); }
export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  if (task.data && Array.isArray(task.data.audios)) {
    return trackIndexes(task.data).map(index => ({ key: "audio-" + index, type: "audio", mimeType: "audio/mpeg" }));
  }
  return songs(task).filter(song => song && song.id && song.audio_url).map(song => ({ key: key(song), type: "audio", mimeType: "audio/mpeg" }));
}
export function buildContentRequest(ctx) {
  if (pidoi(ctx)) {
    const index = trackIndexes(ctx.data).find(value => "audio-" + value === ctx.artifactKey);
    if (index === undefined) throw new Error("artifact_not_found");
    return { url: PIDOI_API + taskId(ctx.upstreamTaskId) + "/content?index=" + index + "&format=mp3",
      method: ctx.clientRequest.method, headers: { Authorization: "Bearer " + ctx.apiKey } };
  }
  const song = songs(ctx).find(song => song && song.id && key(song) === ctx.artifactKey);
  if (!song || !/^https:\/\//.test(song.audio_url)) throw new Error("artifact_not_found");
  return { url: song.audio_url, method: ctx.clientRequest.method, credentialless: true };
}
export const native = {
  submit(ctx) {
    const action = String((ctx.params || {}).action || "").toLowerCase();
    if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
    const requestBody = normalize(action, ctx.body.value);
    return { kind: "submit", model: action === "lyrics" ? "suno_lyrics" : musicModel(requestBody.mv), action, requestBody };
  },
  created(ctx, task) { return { code: "success", data: task.task_id }; },
  task(ctx, task) {
    return { code: "success", data: { task_id: task.task_id, status: task.status, progress: task.progress,
      fail_reason: task.status === "FAILURE" ? "Suno generation failed" : "",
      data: task.status === "SUCCESS" && task.data && task.data.code !== 200 && !task.data.audios && !Array.isArray(task.data) && !songs(task).length ? task.data : null } };
  },
};
