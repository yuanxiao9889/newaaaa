import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const source = await readFile(new URL('./plugin.js', import.meta.url));
const p = await import('data:text/javascript;base64,' + source.toString('base64'));
const ref = 'https://example.org/ref.png';
const decode = value => p.protocols.openai_image.decodeRequest({ model: 'seedream-5.5-官', body: { kind: 'json', value } }).requestBody;
test('preserves the provider failure on polling and on immediate rejection', () => {
  const message = '生成图片未通过内容安全审核。请调整提示词；如使用了参考素材，请检查并更换后重新生成。';
  const body = { status: 'failed', error: { code: 'image_generation_failed', message } };
  const expected = { status: 'FAILURE', reason: message };
  assert.deepEqual(p.parseTaskResult({}, body), expected);
  assert.deepEqual(p.parseSubmitResponse({}, { body: { ...body, id: 'task-123' } }).immediate, expected);
  assert.throws(() => p.parseSubmitResponse({}, { body }), { message });
  assert.throws(() => p.parseSubmitResponse({}, { body: { status: 'queued' } }), /Missing Seedream task ID/);
  assert.equal(p.parseTaskResult({}, { error: 'quota exhausted' }).reason, 'quota exhausted');
  assert.equal(p.parseTaskResult({}, { status: 'failed', error: { code: 'request_timeout', message: ' ' } }).reason, 'request_timeout');
  assert.equal(p.parseTaskResult({}, { status: 'expired' }).reason, 'Seedream generation failed');
});
test('limits stored failure text and removes credentials and signed asset links', () => {
  const error = { message: '拒绝\nfixture-key Bearer another-key https://example.org/ref?sig=secret '+ '尾'.repeat(600) };
  const { reason } = p.parseTaskResult({ apiKey: 'fixture-key' }, { error });
  assert.match(reason, /^拒绝 \[redacted\] Bearer \[redacted\] \[redacted\] /);
  assert.equal(reason.length, 500);
});
test('bounded inputs and backward-compatible canvas JSON', () => {
  assert.deepEqual(decode({ prompt: 'cup', size: '2048x1152', quality: 'medium' }), {prompt:'cup',resolution:'2048x1152',n:1});
  const refs = Array(14).fill(ref);
  assert.equal(decode({ prompt:'cup', reference_images:refs, n:16 }).reference_images.length,14);
  for (const extra of [{ n:17 },{n:0},{size:'959x960'},{size:'2151x2151'},{ratio:'1:1'},
    {reference_images:[...refs,ref]}, {layer:true}, {layer_max_count:4}, {layer:true,reference_images:[ref,ref]},
    {layer:true,reference_images:[ref],n:2}, ...[1,31,2.1].map(layer_max_count=>({layer:true,reference_images:[ref],layer_max_count}))])
    assert.throws(()=>decode({prompt:'cup',...extra}));
});
test('reserve by requested layers, settle all images at actual pixels, retain references', () => {
  const requestBody=decode({ reference_images:[ref],resolution:'2K',provider_options:{layer:true,layer_max_count:5}});
  assert.equal(p.buildSubmitRequest({baseUrl:'https://up.example/v1',requestBody}).url,'https://up.example/v1/images/tasks');
  const reserve=p.extractUsage({requestBody});
  assert.deepEqual(reserve,{reference_count:1,small_outputs:0,large_outputs:5});
  assert.equal(p.extractUsage({requestBody:decode({layer:true,reference_images:[ref]})}).small_outputs,8);
  const sizes=['1613x1612','2049x2049','100x150'];
  const response={status:'completed',images:sizes.map((size,z_index)=>({url:ref,size,layer:{z_index,name:'test',bounding_box:{absolute:[1,2,3,4]}}}))};
  response.data=response.images;
  const result=p.parseTaskResult({},response);
  const settled={...reserve,...p.extractUsageOnComplete({},result,response)};
  assert.deepEqual(settled,{reference_count:1,small_outputs:2,large_outputs:1});
  assert.equal(Math.round((settled.reference_count*.024+settled.small_outputs*.09+settled.large_outputs*.15)*1000),354);
  assert.deepEqual(p.protocols.openai_image.render({},{data:response}).data.map(i=>JSON.parse(i.revised_prompt).layer),response.images.map(i=>i.layer));
  assert.equal(p.parseTaskResult({},{status:'failed'}).status,'FAILURE');
});
