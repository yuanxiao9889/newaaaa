import test from "node:test";
import assert from "node:assert/strict";
import * as p from "./plugin.js";

const model = "grok-imagine-image-2.0";
const api = p.protocols.openai_image;
const ctx = { model, apiKey: "test-secret", publicTaskId: "task_local", baseUrl: p.meta.baseUrl };
const prompt = "A cup";
function decode(extra = {}, operation = "generate") {
  return api.decodeRequest({ operation, model, body: { kind: "json", value: {
    model, prompt, n: 1, quality: "medium", resolution: "1k", response_format: "b64_json", ...extra,
  } } });
}

test("canvas generation and reference edits keep the public model and one job", () => {
  const ref = "data:image/jpeg;base64,/9j/";
  const other = "https://example.org/file.png";
  for (const [fields, refs] of [[{}, []], [{ image: { url: ref } }, [ref]],
    [{ images: [{ url: ref }, { image_url: other }] }, [ref, other]]]) {
    const intent = decode({ aspect_ratio: "16:9", ...fields }, refs.length ? "edit" : "generate");
    assert.equal(intent.model, model);
    const request = p.buildSubmitRequest({ ...ctx, ...intent });
    assert.equal(request.headers["Idempotency-Key"], ctx.publicTaskId);
    assert.equal(request.body.model, "grok-imagine-image-2-0/" + (refs.length ? "image-edit" : "text-to-image"));
    assert.deepEqual(request.body.input, { prompt, aspect_ratio: "16:9", ...(refs.length ? { image_urls: refs } : {}) });
    assert.deepEqual(p.extractUsage(intent), { image_count: 1 });
  }
});

test("reject unsupported controls, counts, edits and reference shapes before dispatch", () => {
  for (const n of [0, -1, 2, 1.5, null, true, [1], "1e0"]) assert.throws(() => decode({ n }));
  for (const extra of [{ parameters: { n: 2 } }, { resolution: "2k" }, { resolution: ["1k"] }, { quality: "low" },
    { aspect_ratio: "auto" }, { aspect_ratio: "4:3" }, { prompt: "a".repeat(8001) }, { image: "file" }]) {
    assert.throws(() => decode(extra));
  }
  for (const extra of [{}, { images: [] }, { images: Array(6).fill("https://example.org/i") },
    { image: "file:///tmp" }, { image: "https://example.org/i", mask: "mask" }]) {
    assert.throws(() => decode(extra, "edit"));
  }
});

test("poll only the acknowledged id and settle only the verified payload", () => {
  const taskId = "upstream_123";
  const query = { ...ctx, taskId };
  const failure = failMsg => p.parseTaskResult(query, { code: 200, data: { taskId, state: "fail", failCode: 500, failMsg } });
  assert.equal(failure("Internal Error, Please try again later").reason, "Grok internal error (500)");
  assert.equal(failure("Content moderated: https://example.org/private").reason, "Grok content safety rejection");
  assert.throws(() => p.parseSubmitResponse(ctx, { body: { code: 0 } }));
  assert.deepEqual(p.parseSubmitResponse(ctx, { body: { code: 200, data: { taskId } } }), { taskId });
  assert.throws(() => p.buildQueryRequest({ ...ctx, taskId: "a&b" }));
  assert.equal(p.buildQueryRequest(query).url, "https://api.kie.ai/api/v1/jobs/recordInfo?taskId=" + taskId);
  const url = "https://example.org/image.jpg";
  const body = { code: 200, data: { taskId, state: "success", resultJson: JSON.stringify({ resultUrls: [url] }) } };
  const result = p.parseTaskResult(query, body);
  assert.equal(result.status, "SUCCESS");
  assert.deepEqual(api.render(ctx, { data: body }), { data: [{ url }] });
  assert.deepEqual(p.extractUsageOnComplete(query, result, body), { image_count: 1 });
  for (const [state, status] of [["waiting", "QUEUED"], ["generating", "IN_PROGRESS"], ["fail", "FAILURE"], ["other", "UNKNOWN"]]) {
    assert.equal(p.parseTaskResult(query, { code: 200, data: { taskId, state } }).status, status);
  }
  for (const change of [{ taskId: "wrong" }, { resultJson: "{" }, { resultJson: { resultUrls: [""] } },
    { resultJson: { resultUrls: [url, url] } }]) {
    const bad = { ...body, data: { ...body.data, ...change } };
    assert.equal(p.parseTaskResult(query, bad).status, "UNKNOWN");
    assert.deepEqual(p.extractUsageOnComplete(query, result, bad), {});
  }
});
