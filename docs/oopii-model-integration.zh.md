# 音频、图片与视频接入指南

Base URL: https://www.oopii.cc
Authorization: Bearer $NEW_API_KEY
Content-Type: application/json

导出内容包含当前文字模型 ID、含 GIF 的图片参数、Seed Audio、Midjourney 和视频接口说明。
模型更新于 2026-12-08。使用自己的 API Key 调用 GET /v1/models 可查看可用模型。

## 文本和多模态 API 路由

- claude-haiku-5-5: anthropic, openai
- claude-sonnet-5-5: anthropic, openai
- claude-fable-5-2: anthropic, openai
- gemini-4-carbon: gemini, openai
- gemini-4-hydrogen: gemini, openai
- gemini-4-neon: gemini, openai
- gemini-4-carbon-c: gemini, openai
- gemini-4-hydrogen-c: gemini, openai
- gemini-4-argon-c: gemini, openai
- gemini-4-neon-c: gemini, openai
- doubao-seed-2-1-lite-260915: openai
- doubao-seed-2-1-turbo-260628: openai
- doubao-seed-2-1-pro-260915: openai
- claude-fable-5: anthropic, openai
- claude-fable-5-1: anthropic, openai
- claude-opus-4-6: anthropic, openai
- claude-opus-4-7: anthropic, openai
- claude-opus-4-8: anthropic, openai
- claude-opus-5: anthropic, openai
- claude-opus-5-5: anthropic, openai
- claude-sonnet-4-6: anthropic, openai
- claude-sonnet-5: anthropic, openai
- deepseek-v4.1-flash: openai
- deepseek-v4.1-flash-1017: openai
- gemini-3.1-pro-preview: gemini, openai
- gemini-3.6-flash: gemini, openai
- gemini-3.7-flash: gemini, openai
- gemini-3.8-flash: gemini, openai
- gemini-3.8-flash-high: gemini, openai
- gemini-4-argon-Vertex: openai, gemini
- gemini-4-argon-ultra: gemini, openai
- glm-5.3: openai
- glm-5.3-flash: openai
- glm-5.3-flashx: openai
- gpt-5.6-sol: openai
- gpt-6-astra: openai-response
- gpt-6-sol: openai-response
- gpt-6.1-sol: openai-response
- grok-4.6: openai
- grok-4.7: openai
- kimi-k3: openai
- kimi-k3.1-pro: openai

### OpenAI-compatible chat
https://www.oopii.cc/v1/chat/completions
```bash
curl --fail-with-body "https://www.oopii.cc/v1/chat/completions" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "gpt-5.6-sol",
  "messages": [
    {
      "role": "user",
      "content": "Write a short scene set at sunrise."
    }
  ],
  "stream": false
}
JSON
```

### OpenAI Responses
https://www.oopii.cc/v1/responses
```bash
curl --fail-with-body "https://www.oopii.cc/v1/responses" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "gpt-6.1-sol",
  "input": "Write a short scene set at sunrise.",
  "stream": false
}
JSON
```

### Anthropic Messages
https://www.oopii.cc/v1/messages
```bash
curl --fail-with-body "https://www.oopii.cc/v1/messages" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "claude-sonnet-4-6",
  "max_tokens": 1024,
  "messages": [
    {
      "role": "user",
      "content": "Write a short scene set at sunrise."
    }
  ]
}
JSON
```

### Gemini generateContent
https://www.oopii.cc/v1beta/models/gemini-4-argon-ultra:generateContent
```bash
curl --fail-with-body "https://www.oopii.cc/v1beta/models/gemini-4-argon-ultra:generateContent" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "contents": [
    {
      "role": "user",
      "parts": [
        {
          "text": "Write a short scene set at sunrise."
        }
      ]
    }
  ]
}
JSON
```

## gpt-image-2-opi
gpt-image-2-opi
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width-by-height); 发送类似 2048x1152 的小写像素字符串；第一个数字是宽度，第二个是高度。
- quality: low | medium | high; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG upload; Storyboard Copilot 会将参考图转换为 PNG。单张使用 image，多张重复使用 image[]。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2-opi",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=gpt-image-2-opi' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## nano-banana-2.1
nano-banana-2.1
- POST /v1beta/models/{model}:generateContent (application/json)
- 响应格式: candidates[].content.parts[].inlineData.data
- contents: Content[]; 对话内容。Storyboard Copilot 会发送一个用户内容项。
- contents[].parts[].text: Prompt plus preference suffix; 首次请求会使用所选值追加 [size: 2K, aspect ratio: 16:9]。
- contents[].parts[].inlineData: { mimeType: "image/png", data }; Storyboard Copilot 会将每张参考图转换为 PNG，并为每张图添加一个 inlineData part。
- generationConfig.topP: 0.95; Storyboard Copilot 的 Gemini 图片请求会发送 0.95。
- generationConfig.responseModalities: ["IMAGE"]; 要求 Gemini 兼容接口返回图像结果。
- generationConfig.imageConfig.aspectRatio: Selected supported ratio; 首次请求会发送；进行无比例兼容重试时会自动移除。
- generationConfig.imageConfig.imageSize: 1K | 2K | 4K; 设置请求的图像分辨率档位。
- generationConfig.thinkingConfig.thinkingLevel: minimal | medium | high; 画布默认使用 medium 思考级别，该字段应放在 generationConfig.thinkingConfig 内。

画布默认使用 medium 思考级别，该字段应放在 generationConfig.thinkingConfig 内。

```bash
curl 'https://www.oopii.cc/v1beta/models/nano-banana-2.1:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Cinematic storyboard frame of a detective in a rainy neon alley [size: 2K, aspect ratio: 16:9]" }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "thinkingConfig": {"thinkingLevel": "medium"},
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

```bash
curl 'https://www.oopii.cc/v1beta/models/nano-banana-2.1:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Keep the character identity and change the scene to sunrise [size: 2K, aspect ratio: 16:9]" },
          {
            "inlineData": {
              "mimeType": "image/png",
              "data": "BASE64_REFERENCE_IMAGE"
            }
          }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "thinkingConfig": {"thinkingLevel": "medium"},
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

## hy-image-v3.5-preview
hy-image-v3.5-preview
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (application/json / multipart/form-data)
- 响应格式: data[0].url
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 1536x1536; size 使用宽x高：单边 256–8192 像素，总面积不超过 16777216 像素。画布默认 1.5K。
- image: HTTPS URL / HTTPS URL[]; 在 image 中提供最多 20 个公网可访问的 PNG 或 JPEG 参考图 URL。不要发送 images、蒙版、quality、background 或 output_format。

在 image 中提供最多 20 个公网可访问的 PNG 或 JPEG 参考图 URL。不要发送 images、蒙版、quality、background 或 output_format。

混元同步返回图片结果，从响应的 data[0].url 读取图片地址，无需轮询视频任务。

```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/generations" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "hy-image-v3.5-preview",
  "prompt": "A cinematic storyboard frame with consistent character details.",
  "n": 1,
  "size": "1536x1536"
}
JSON
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/edits" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "hy-image-v3.5-preview",
  "prompt": "A cinematic storyboard frame with consistent character details.",
  "n": 1,
  "size": "1536x1536",
  "image": [
    "https://media.example.com/character.jpg",
    "https://media.example.com/scene.png"
  ]
}
JSON
```

## ALL Image 2.6 · sunburst-H
all-image-2.6-sunburst-H
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- frame_count: 2–16; default: 9; GIF 帧数，仅在 output_format=gif 时发送。
- frame_duration_ms: 20–2000 ms; default: 200 ms; 每帧 GIF 的持续时间，单位为毫秒；仅在 output_format=gif 时发送。
- model: all-image-2.6-sunburst-H; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: GIF: auto; PNG/SVG: width x height; GIF 使用 size=auto，由模型决定每帧尺寸与宽高比。所列 1K/2K/4K 预设适用于静态输出。
- quality: low | medium | high | xhigh | max; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png | gif | svg; 选择该具体型号支持的输出格式，默认为 PNG。

sunburst-H 生成 GIF 时省略 quality 和 background。参考图编辑通过 /v1/images/edits?async=true 提交 JSON，使用 images: [{image_url: "data:image/png;base64,..."}]，此 GIF 接口不要使用 multipart。PNG 和 SVG 仍使用常规图片请求格式。

GIF 请使用 size=auto、n=1。frame_count 必须为 2–16 的整数，默认 9；frame_duration_ms 必须为 20–2000 的整数，默认 200 毫秒，上游会按 10 毫秒取整。PNG 或 SVG 不要发送帧参数。

GIF 的 size 指每一帧的尺寸，总像素预算按宽 × 高 × frame_count × n 计算。不要直接沿用静态图的 2K/4K 尺寸：2880 × 2880 × 9 已达 74,649,600 帧像素。预算取决于上游模型，此计算示例不是上限。

遇到 GIF 总帧像素预算超限时，请改用 size=auto、减少 frame_count 或动画数量。不要原样重试，也不要只换渠道。手动指定尺寸时，宽高都必须为 16 的正整数倍，并同时满足上游预算。

将返回的动画保存为 .gif。直接解码 b64_json 或下载原始结果字节；转为 PNG 会丢失动画。GIF 自动尺寸规则不改变静态 PNG/SVG 的尺寸设置。

仅 PNG 使用 background=transparent。DD 系列限 1K；DD 和 H 系列支持 SVG，标准 2.6 系列支持 PNG 和 GIF。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.6-sunburst-H",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.6-sunburst-H' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

### GIF 动图生成示例
```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "all-image-2.6-sunburst-H",
  "prompt": "A small fox waves in a seamless animated loop.",
  "n": 1,
  "size": "auto",
  "output_format": "gif",
  "frame_count": 9,
  "frame_duration_ms": 200
}
JSON
```

### GIF · 参考图编辑
```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/edits?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "all-image-2.6-sunburst-H",
  "prompt": "A small fox waves in a seamless animated loop.",
  "n": 1,
  "size": "auto",
  "output_format": "gif",
  "frame_count": 9,
  "frame_duration_ms": 200,
  "images": [
    {
      "image_url": "data:image/png;base64,BASE64_REFERENCE_IMAGE"
    }
  ]
}
JSON
```

## ALL Image 2.6 · flare-H
all-image-2.6-flare-H
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- frame_count: 2–16; default: 9; GIF 帧数，仅在 output_format=gif 时发送。
- frame_duration_ms: 20–2000 ms; default: 200 ms; 每帧 GIF 的持续时间，单位为毫秒；仅在 output_format=gif 时发送。
- model: all-image-2.6-flare-H; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: GIF: auto; PNG/SVG: width x height; GIF 使用 size=auto，由模型决定每帧尺寸与宽高比。所列 1K/2K/4K 预设适用于静态输出。
- quality: low | medium | high | xhigh | max; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png | gif | svg; 选择该具体型号支持的输出格式，默认为 PNG。

GIF 请使用 size=auto、n=1。frame_count 必须为 2–16 的整数，默认 9；frame_duration_ms 必须为 20–2000 的整数，默认 200 毫秒，上游会按 10 毫秒取整。PNG 或 SVG 不要发送帧参数。

GIF 的 size 指每一帧的尺寸，总像素预算按宽 × 高 × frame_count × n 计算。不要直接沿用静态图的 2K/4K 尺寸：2880 × 2880 × 9 已达 74,649,600 帧像素。预算取决于上游模型，此计算示例不是上限。

遇到 GIF 总帧像素预算超限时，请改用 size=auto、减少 frame_count 或动画数量。不要原样重试，也不要只换渠道。手动指定尺寸时，宽高都必须为 16 的正整数倍，并同时满足上游预算。

将返回的动画保存为 .gif。直接解码 b64_json 或下载原始结果字节；转为 PNG 会丢失动画。GIF 自动尺寸规则不改变静态 PNG/SVG 的尺寸设置。

仅 PNG 使用 background=transparent。DD 系列限 1K；DD 和 H 系列支持 SVG，标准 2.6 系列支持 PNG 和 GIF。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.6-flare-H",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.6-flare-H' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

### GIF 动图生成示例
```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "all-image-2.6-flare-H",
  "prompt": "A small fox waves in a seamless animated loop.",
  "n": 1,
  "size": "auto",
  "quality": "medium",
  "output_format": "gif",
  "frame_count": 9,
  "frame_duration_ms": 200
}
JSON
```

## ALL Image 2.6 · flare / sunburst
all-image-2.6-flare / all-image-2.6-sunburst
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- frame_count: 2–16; default: 9; GIF 帧数，仅在 output_format=gif 时发送。
- frame_duration_ms: 20–2000 ms; default: 200 ms; 每帧 GIF 的持续时间，单位为毫秒；仅在 output_format=gif 时发送。
- model: all-image-2.6-flare | all-image-2.6-sunburst; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: GIF: auto; PNG/SVG: width x height; GIF 使用 size=auto，由模型决定每帧尺寸与宽高比。所列 1K/2K/4K 预设适用于静态输出。
- quality: low | medium | high; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png | gif; 选择该具体型号支持的输出格式，默认为 PNG。

GIF 请使用 size=auto、n=1。frame_count 必须为 2–16 的整数，默认 9；frame_duration_ms 必须为 20–2000 的整数，默认 200 毫秒，上游会按 10 毫秒取整。PNG 或 SVG 不要发送帧参数。

GIF 的 size 指每一帧的尺寸，总像素预算按宽 × 高 × frame_count × n 计算。不要直接沿用静态图的 2K/4K 尺寸：2880 × 2880 × 9 已达 74,649,600 帧像素。预算取决于上游模型，此计算示例不是上限。

遇到 GIF 总帧像素预算超限时，请改用 size=auto、减少 frame_count 或动画数量。不要原样重试，也不要只换渠道。手动指定尺寸时，宽高都必须为 16 的正整数倍，并同时满足上游预算。

将返回的动画保存为 .gif。直接解码 b64_json 或下载原始结果字节；转为 PNG 会丢失动画。GIF 自动尺寸规则不改变静态 PNG/SVG 的尺寸设置。

仅 PNG 使用 background=transparent。DD 系列限 1K；DD 和 H 系列支持 SVG，标准 2.6 系列支持 PNG 和 GIF。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.6-flare",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.6-flare' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

### GIF 动图生成示例
```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "all-image-2.6-flare",
  "prompt": "A small fox waves in a seamless animated loop.",
  "n": 1,
  "size": "auto",
  "quality": "medium",
  "output_format": "gif",
  "frame_count": 9,
  "frame_duration_ms": 200
}
JSON
```

## ALL Image 2.6 · flare-DD / sunburst-DD
all-image-2.6-flare-DD / all-image-2.6-sunburst-DD
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- frame_count: 2–16; default: 9; GIF 帧数，仅在 output_format=gif 时发送。
- frame_duration_ms: 20–2000 ms; default: 200 ms; 每帧 GIF 的持续时间，单位为毫秒；仅在 output_format=gif 时发送。
- model: all-image-2.6-flare-DD | all-image-2.6-sunburst-DD; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: GIF: auto; PNG/SVG: width x height; GIF 使用 size=auto，由模型决定每帧尺寸与宽高比。所列 1K/2K/4K 预设适用于静态输出。
- quality: low | medium | high; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png | gif | svg; 选择该具体型号支持的输出格式，默认为 PNG。

GIF 请使用 size=auto、n=1。frame_count 必须为 2–16 的整数，默认 9；frame_duration_ms 必须为 20–2000 的整数，默认 200 毫秒，上游会按 10 毫秒取整。PNG 或 SVG 不要发送帧参数。

GIF 的 size 指每一帧的尺寸，总像素预算按宽 × 高 × frame_count × n 计算。不要直接沿用静态图的 2K/4K 尺寸：2880 × 2880 × 9 已达 74,649,600 帧像素。预算取决于上游模型，此计算示例不是上限。

遇到 GIF 总帧像素预算超限时，请改用 size=auto、减少 frame_count 或动画数量。不要原样重试，也不要只换渠道。手动指定尺寸时，宽高都必须为 16 的正整数倍，并同时满足上游预算。

将返回的动画保存为 .gif。直接解码 b64_json 或下载原始结果字节；转为 PNG 会丢失动画。GIF 自动尺寸规则不改变静态 PNG/SVG 的尺寸设置。

仅 PNG 使用 background=transparent。DD 系列限 1K；DD 和 H 系列支持 SVG，标准 2.6 系列支持 PNG 和 GIF。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

使用 1K 预设，如 1024x1024、1280x720 或 720x1280。不要向 -1k 模型传入 2K/4K 对应的像素尺寸。1K 是档位名称，不表示每条边都不能超过 1024 像素。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.6-flare-DD",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "1280x720",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.6-flare-DD' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=1280x720' \
  -F 'quality=medium'
```

### GIF 动图生成示例
```bash
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "all-image-2.6-flare-DD",
  "prompt": "A small fox waves in a seamless animated loop.",
  "n": 1,
  "size": "auto",
  "quality": "medium",
  "output_format": "gif",
  "frame_count": 9,
  "frame_duration_ms": 200
}
JSON
```

## ALL Image 2.5 · flare / sunburst / DD
all-image-2.5-flare / all-image-2.5-sunburst / all-image-2.5-flare-DD / all-image-2.5-sunburst-DD
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: all-image-2.5-flare | all-image-2.5-sunburst | all-image-2.5-flare-DD | all-image-2.5-sunburst-DD; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width x height); 使用小写 x 分隔宽高像素，例如 2048x1152。1K/2K/4K 预设请按尺寸对照表换算，不要直接将档位名称写入 size。宽高比由像素尺寸决定。
- quality: low | medium | high; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png; 透明背景时使用 png 保留 Alpha 通道。该参数控制图片编码格式，不控制响应使用 url 还是 b64_json。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.5-flare",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.5-flare' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## ALL Image 2.5 · flare-1k / sunburst-1k
all-image-2.5-flare-1k / all-image-2.5-sunburst-1k
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: all-image-2.5-flare-1k | all-image-2.5-sunburst-1k; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 1024x1024 / 1280x720 / 720x1280; 使用 1K 预设，如 1024x1024、1280x720 或 720x1280。不要向 -1k 模型传入 2K/4K 对应的像素尺寸。1K 是档位名称，不表示每条边都不能超过 1024 像素。
- quality: low | medium | high; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png; 透明背景时使用 png 保留 Alpha 通道。该参数控制图片编码格式，不控制响应使用 url 还是 b64_json。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

使用 1K 预设，如 1024x1024、1280x720 或 720x1280。不要向 -1k 模型传入 2K/4K 对应的像素尺寸。1K 是档位名称，不表示每条边都不能超过 1024 像素。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.5-flare-1k",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "1280x720",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.5-flare-1k' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=1280x720' \
  -F 'quality=medium'
```

## ALL Image 2.5 · flare-H / sunburst-H
all-image-2.5-flare-H / all-image-2.5-sunburst-H
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: all-image-2.5-flare-H | all-image-2.5-sunburst-H; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width x height); 使用小写 x 分隔宽高像素，例如 2048x1152。1K/2K/4K 预设请按尺寸对照表换算，不要直接将档位名称写入 size。宽高比由像素尺寸决定。
- quality: low | medium | high | xhigh | max; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png; 透明背景时使用 png 保留 Alpha 通道。该参数控制图片编码格式，不控制响应使用 url 还是 b64_json。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2.5-flare-H",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2.5-flare-H' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## GPT Image 2.5 · flare / sunburst
gpt-image-2.5-flare / gpt-image-2.5-sunburst
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: gpt-image-2.5-flare | gpt-image-2.5-sunburst; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width x height); 使用小写 x 分隔宽高像素，例如 2048x1152。1K/2K/4K 预设请按尺寸对照表换算，不要直接将档位名称写入 size。宽高比由像素尺寸决定。
- quality: medium | high | xhigh | max; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png; 透明背景时使用 png 保留 Alpha 通道。该参数控制图片编码格式，不控制响应使用 url 还是 b64_json。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按 Token 计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2.5-flare",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=gpt-image-2.5-flare' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## GPT Image 2.5 · flare-opi / sunburst-opi
gpt-image-2.5-flare-opi / gpt-image-2.5-sunburst-opi
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: gpt-image-2.5-flare-opi | gpt-image-2.5-sunburst-opi; 从本组选择一个完整模型 ID。保留 H/DD 的大写及 1k 的小写，不要携带软件内部的 oopii/ 前缀。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width x height); 使用小写 x 分隔宽高像素，例如 2048x1152。1K/2K/4K 预设请按尺寸对照表换算，不要直接将档位名称写入 size。宽高比由像素尺寸决定。
- quality: low | medium | high | xhigh | max; 请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG / JPEG / WebP; multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。
- background: transparent; 需要透明背景时传入 background=transparent，并同时传入 output_format=png。普通背景可省略这两个字段，与软件请求保持一致。
- output_format: png; 透明背景时使用 png 保留 Alpha 通道。该参数控制图片编码格式，不控制响应使用 url 还是 b64_json。

本节列出的模型 ID 共用参数说明。示例使用第一个 ID，切换同组模型只需替换 model。分组标题本身不是可请求的模型 ID。

软件目录将本组标记为按次计费；可用性与当前价格请以价格页及令牌权限为准。

请显式传入 quality，Storyboard Copilot 默认使用 medium。low、medium、high、xhigh、max 分别为低、标准、高、超高、最高质量；只能使用本组列出的值，模型后缀不会自动设置质量。2.5 系列不提供 auto 选项。

文生图 /v1/images/generations 使用 JSON，图生图 /v1/images/edits 使用 multipart/form-data。传入 model、prompt、n=1、size 和 quality；不添加 aspect_ratio 或 image_backend。软件省略 response_format，读取 data[0].url 或 data[0].b64_json。

软件选项 transparent_background 是内部字段；公开 API 应在 JSON 或 multipart 中传入 background=transparent 和 output_format=png。下方透明示例仅在本组支持 max 时使用 max，其余保持 medium。

multipart 图生图中，单张文件使用 image，多张重复使用 image[]。上传 PNG、JPEG 或 WebP 并标明正确 MIME 类型，由 HTTP 库生成 Content-Type 及 boundary。软件会将每张上传图片处理到 8 MiB 以下并保持参考图尺寸。

自定义尺寸按软件规则校验：宽高为 16 的倍数，单边不超过 3840 像素，长短边比例不超过 3:1，总像素为 655360-8294400。预设尺寸对照表走独立映射；实际输出支持仍以所选模型为准。

本节为同步请求示例。耗时较长的任务可参考下方“异步图片任务”：在文生图或图生图接口后添加 ?async=true，保持请求字段一致，再轮询返回的任务至完成，不要重复提交。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2.5-flare-opi",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=gpt-image-2.5-flare-opi' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## all-image-2
all-image-2
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width-by-height); 发送类似 2048x1152 的小写像素字符串；第一个数字是宽度，第二个是高度。
- quality: low | medium | high; Storyboard Copilot 默认发送 medium；其 OOpii 模型控件提供 low、medium 和 high。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG upload; Storyboard Copilot 会将参考图转换为 PNG。单张使用 image，多张重复使用 image[]。

Storyboard Copilot 在生成和 multipart 编辑中均发送 n=1、精确 size 与 quality，不发送 aspect_ratio、image_backend 或 response_format。

编辑时，一张标准化 PNG 参考图使用 image 字段；多张参考图则重复使用 image[] 字段。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## all-image-2-DD
all-image-2-DD
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width-by-height); 发送类似 2048x1152 的小写像素字符串；第一个数字是宽度，第二个是高度。
- quality: low | medium | high; Storyboard Copilot 默认发送 medium；其 OOpii 模型控件提供 low、medium 和 high。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG upload; Storyboard Copilot 会将参考图转换为 PNG。单张使用 image，多张重复使用 image[]。

传输模型 ID 保持为 all-image-2-DD，包括大写 DD 后缀。

Storyboard Copilot 在生成和 multipart 编辑中均发送 n=1、精确 size 与 quality，不发送 aspect_ratio、image_backend 或 response_format。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2-DD",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2-DD' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## all-image-2-H
all-image-2-H
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width-by-height); 发送类似 2048x1152 的小写像素字符串；第一个数字是宽度，第二个是高度。
- quality: low | medium | high; Storyboard Copilot 默认发送 medium；其 OOpii 模型控件提供 low、medium 和 high。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG upload; Storyboard Copilot 会将参考图转换为 PNG。单张使用 image，多张重复使用 image[]。

请求模型 ID 为 all-image-2-H，后缀 H 必须大写。

Storyboard Copilot 在生成和 multipart 编辑中均发送 n=1、精确 size 与 quality，不发送 aspect_ratio、image_backend 或 response_format。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "all-image-2-H",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=all-image-2-H' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## gpt-image-2
gpt-image-2
- POST /v1/images/generations (application/json)
- POST /v1/images/edits (multipart/form-data)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact model ID; 模型 ID 必须与所选模型完全一致。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- size: 2048x1152 (width-by-height); 发送类似 2048x1152 的小写像素字符串；第一个数字是宽度，第二个是高度。
- quality: auto | low | medium | high; Storyboard Copilot 默认 medium；gpt-image-2 支持 auto、low、medium、high。
- response_format: Omitted; Storyboard Copilot 在生成和 multipart 编辑请求中都会省略此字段；请读取上游响应实际提供的 url 或 b64_json 字段。
- image / image[]: PNG upload; Storyboard Copilot 会将参考图转换为 PNG。单张使用 image，多张重复使用 image[]。

Storyboard Copilot 根据 size 推导比例，无论生成还是 multipart 编辑都不会发送 aspect_ratio、image_backend 或 response_format。

编辑时，一张标准化 PNG 参考图使用 image 字段；多张参考图则重复使用 image[] 字段。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "gpt-image-2",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "size": "2048x1152",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/edits' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -F 'model=gpt-image-2' \
  -F 'prompt=Keep the character identity and change the scene to sunrise' \
  -F 'n=1' \
  -F 'image[]=@reference-1.png' \
  -F 'image[]=@reference-2.png' \
  -F 'size=2048x1152' \
  -F 'quality=medium'
```

## grok-imagine-image-pro
grok-imagine-image-pro
- POST /v1/images/generations (application/json)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact Grok model ID; 请使用准确的 OOpii 传输模型 ID。
- prompt: UTF-8 text; 描述目标图像，或希望对参考图进行的语义修改。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- response_format: b64_json; Storyboard Copilot 为 Grok 请求 Base64 图片响应。
- resolution: 1k | 2k; 分辨率使用小写 1k 或 2k；Grok 不使用精确像素尺寸字段。
- aspect_ratio: Model-supported ratio; 直接传入所选比例，grok-imagine-image-2.0 还支持 auto。
- image / images: { "url": "data:image/png;base64,..." }; 单张内嵌 data URL 使用 image，多张参考图使用 images。Grok 参考图请求仍通过 generations 提交 JSON。

纯文本和参考图操作都使用 application/json 调用 /v1/images/generations。

Storyboard Copilot 对此模型始终发送 response_format=b64_json，且从不发送 quality。

Storyboard Copilot 发送 resolution=1k|2k 和 aspect_ratio，不发送 size 或兼容别名字段。

单张语义参考图使用 image，多张使用 images，字段中的对象使用 data URL。

异步文生图在 URL 后添加 async=true；参考图请求保留不带该参数的 generations 地址，以保留内嵌参考图。

```bash
curl 'https://www.oopii.cc/v1/images/generations?async=true' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "grok-imagine-image-pro",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "response_format": "b64_json",
    "resolution": "2k",
    "aspect_ratio": "16:9"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "grok-imagine-image-pro",
    "prompt": "Keep the character identity and change the scene to sunrise",
    "n": 1,
    "response_format": "b64_json",
    "resolution": "2k",
    "aspect_ratio": "16:9",
    "image": {
      "url": "data:image/png;base64,BASE64_REFERENCE_IMAGE"
    }
  }'
```

## grok-imagine-image-2.0
grok-imagine-image-2.0
- POST /v1/images/generations (application/json)
- 响应格式: data[0].url or data[0].b64_json
- model: Exact Grok model ID; 请使用准确的 OOpii 传输模型 ID。
- prompt: UTF-8 text; 描述目标图像，或希望对参考图进行的语义修改。
- n: 1; Storyboard Copilot 每个任务只请求一张图片。
- response_format: b64_json; Storyboard Copilot 为 Grok 请求 Base64 图片响应。
- resolution: 1k | 2k; 分辨率使用小写 1k 或 2k；Grok 不使用精确像素尺寸字段。
- aspect_ratio: Model-supported ratio; 直接传入所选比例，grok-imagine-image-2.0 还支持 auto。
- image / images: { "url": "data:image/png;base64,..." }; 单张内嵌 data URL 使用 image，多张参考图使用 images。Grok 参考图请求仍通过 generations 提交 JSON。
- quality: low | medium; 控制输出画质和成本，Storyboard Copilot 默认 medium。

Storyboard Copilot 发送 resolution=1k|2k、aspect_ratio、quality=low|medium，默认画质 medium。

单张语义参考图使用 image，多张使用 images，最多 3 张参考图。

该模型不支持原生蒙版或精确指定输出像素尺寸。

```bash
curl 'https://www.oopii.cc/v1/images/generations?async=true' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "grok-imagine-image-2.0",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "n": 1,
    "response_format": "b64_json",
    "resolution": "2k",
    "aspect_ratio": "16:9",
    "quality": "medium"
  }'
```

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "grok-imagine-image-2.0",
    "prompt": "Keep the character identity and change the scene to sunrise",
    "n": 1,
    "response_format": "b64_json",
    "resolution": "2k",
    "aspect_ratio": "16:9",
    "quality": "medium",
    "image": {
      "url": "data:image/png;base64,BASE64_REFERENCE_IMAGE"
    }
  }'
```

## monkey-image-pro
monkey-image-pro
- POST /v1beta/models/{model}:generateContent (application/json)
- 响应格式: candidates[].content.parts[].inlineData.data
- contents: Content[]; 对话内容。Storyboard Copilot 会发送一个用户内容项。
- contents[].parts[].text: Prompt plus preference suffix; 首次请求会使用所选值追加 [size: 2K, aspect ratio: 16:9]。
- contents[].parts[].inlineData: { mimeType: "image/png", data }; Storyboard Copilot 会将每张参考图转换为 PNG，并为每张图添加一个 inlineData part。
- generationConfig.topP: 0.95; Storyboard Copilot 的 Gemini 图片请求会发送 0.95。
- generationConfig.responseModalities: ["IMAGE"]; 要求 Gemini 兼容接口返回图像结果。
- generationConfig.imageConfig.aspectRatio: Selected supported ratio; 首次请求会发送；进行无比例兼容重试时会自动移除。
- generationConfig.imageConfig.imageSize: 1K | 2K | 4K; 设置请求的图像分辨率档位。

首次请求会发送 topP=0.95、responseModalities=[IMAGE]、imageSize、aspectRatio，以及与之匹配的提示词后缀。

如果首次请求被拒绝，Storyboard Copilot 会移除 aspectRatio 和提示词后缀后重试；参考图的最长边也可能被缩放到 1536 或 1024 像素。

```bash
curl 'https://www.oopii.cc/v1beta/models/monkey-image-pro:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Cinematic storyboard frame of a detective in a rainy neon alley [size: 2K, aspect ratio: 16:9]" }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

```bash
curl 'https://www.oopii.cc/v1beta/models/monkey-image-pro:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Keep the character identity and change the scene to sunrise [size: 2K, aspect ratio: 16:9]" },
          {
            "inlineData": {
              "mimeType": "image/png",
              "data": "BASE64_REFERENCE_IMAGE"
            }
          }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

## monkey-image-flash 2
monkey-image-flash 2
- POST /v1beta/models/{model}:generateContent (application/json)
- 响应格式: candidates[].content.parts[].inlineData.data
- contents: Content[]; 对话内容。Storyboard Copilot 会发送一个用户内容项。
- contents[].parts[].text: Prompt plus preference suffix; 首次请求会使用所选值追加 [size: 2K, aspect ratio: 16:9]。
- contents[].parts[].inlineData: { mimeType: "image/png", data }; Storyboard Copilot 会将每张参考图转换为 PNG，并为每张图添加一个 inlineData part。
- generationConfig.topP: 0.95; Storyboard Copilot 的 Gemini 图片请求会发送 0.95。
- generationConfig.responseModalities: ["IMAGE"]; 要求 Gemini 兼容接口返回图像结果。
- generationConfig.imageConfig.aspectRatio: Selected supported ratio; 首次请求会发送；进行无比例兼容重试时会自动移除。
- generationConfig.imageConfig.imageSize: 1K | 2K | 4K; 设置请求的图像分辨率档位。

模型 ID 包含空格，因此请求路径会编码为 monkey-image-flash%202。

首次请求和兼容重试采用与 monkey-image-pro 相同的 topP、提示词后缀和参考图规则。

```bash
curl 'https://www.oopii.cc/v1beta/models/monkey-image-flash%202:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Cinematic storyboard frame of a detective in a rainy neon alley [size: 2K, aspect ratio: 16:9]" }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

```bash
curl 'https://www.oopii.cc/v1beta/models/monkey-image-flash%202:generateContent' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [{
      "role": "user",
      "parts": [
        { "text": "Keep the character identity and change the scene to sunrise [size: 2K, aspect ratio: 16:9]" },
          {
            "inlineData": {
              "mimeType": "image/png",
              "data": "BASE64_REFERENCE_IMAGE"
            }
          }
      ]
    }],
    "generationConfig": {
      "topP": 0.95,
      "responseModalities": ["IMAGE"],
      "imageConfig": {
        "aspectRatio": "16:9",
        "imageSize": "2K"
      }
    }
  }'
```

## dou-5-0-pro
dou-5-0-pro
- POST /v1/images/generations (application/json)
- GET /v1/images/generations/{id} (application/json)
- GET /v1/images/generations/{id}/content (image/*)
- 响应格式: id, status, poll_url, content_url
- model: dou-5-0-pro; 请使用公开传输模型 ID dou-5-0-pro，不要发送画布内部的 oopii/dou-5-0-pro ID。
- prompt: UTF-8 text; 描述主体、构图、风格、光线和限制条件。
- image_url: HTTPS URL; 参考图需使用公网可访问的 HTTPS URL，并保持链接有效直至任务完成。
- image_urls: HTTPS URL[]; 多张参考图使用此字段，并在生成请求顶层传入数组。
- strength: HIGH; Dou 5.0 Pro 支持的可选参考图遵循设置。
- size: Pixel size such as 2048x1152; 请传入真实的宽×高像素值，不要将 1K 或 2K 作为 size。

API 基础地址为 https://www.oopii.cc。使用 Authorization: Bearer <API_KEY> 鉴权，也可同时发送 X-API-Key: <API_KEY>。

生成通常返回 HTTP 202，必须继续轮询。202 仅表示任务已接收，不代表图片已完成。

单张参考图使用顶层 image_url，多张使用顶层 image_urls 数组，不要嵌套在 parameters 中。

参考图需使用公网可访问的 HTTPS URL，并保持链接有效直至任务完成。

画布内部可能使用 oopii/dou-5-0-pro，但 API 请求必须使用 dou-5-0-pro。

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "dou-5-0-pro",
    "prompt": "Cinematic storyboard frame of a detective in a rainy neon alley",
    "size": "2048x1152"
  }'

# The API normally returns HTTP 202 with an id. Poll until status is succeeded.
curl 'https://www.oopii.cc/v1/images/generations/{id}' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY"

curl -fL 'https://www.oopii.cc/v1/images/generations/{id}/content' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY" \
  -o result.png
```

```bash
curl 'https://www.oopii.cc/v1/images/generations' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "dou-5-0-pro",
    "prompt": "Keep the character identity and change the scene to sunrise",
    "image_urls": ["https://example.com/reference-1.png", "https://example.com/reference-2.png"],
    "strength": "HIGH",
    "size": "2048x1152"
  }'

# The API normally returns HTTP 202 with an id. Poll until status is succeeded.
curl 'https://www.oopii.cc/v1/images/generations/{id}' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY"

curl -fL 'https://www.oopii.cc/v1/images/generations/{id}/content' \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H "X-API-Key: $NEW_API_KEY" \
  -o result.png
```

## seed-tts-3.0: seed-tts-3.0

输入 1～10,000 个字符，voice_id 为 19 位数字字符串。默认组每满或不足 1,000 字符按 ¥0.12 计费。

- POST /mai-seed-audio/v1/audio/generations
- GET /mai-seed-audio/v1/audio/tasks/{task_id}
- GET /v1/tasks/{task_id}/artifacts/audio/content
- `prompt / voice_id` (string; 示例必填): 输入 1～10,000 个字符，voice_id 为 19 位数字字符串。默认组每满或不足 1,000 字符按 ¥0.12 计费。 

保存 task_id，通过音频任务查询接口轮询。状态为 succeeded 后，用同一 API Key 下载 audio 文件。

### seed-tts-3.0
https://www.oopii.cc/mai-seed-audio/v1/audio/generations
```json
{
  "model": "seed-tts-3.0",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/mai-seed-audio/v1/audio/generations" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seed-tts-3.0",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seed-tts-3.0\",\n  \"prompt\": \"欢迎来到海边。\",\n  \"voice_id\": \"6954271730848240136\"\n}")
response = requests.post(
    "https://www.oopii.cc/mai-seed-audio/v1/audio/generations",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/mai-seed-audio/v1/audio/generations", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seed-tts-3.0",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "task_example",
  "status": "submitted"
}
```
```json
{
  "task_id": "task_example",
  "status": "succeeded",
  "result": {
    "duration": 4
  }
}
```

## seed-audio-1.5: seed-audio-1.5

text-reading 必须提供 voice_id，文本限 1～300 字符。omni-dubbing 支持 1～10,000 字符，voice_id 可选。配音可单独参考一张图，或传最多 6 段音频和 1 段视频。

- POST /mai-seed-audio/v1/audio/generations
- GET /mai-seed-audio/v1/audio/tasks/{task_id}
- GET /v1/tasks/{task_id}/artifacts/audio/content
- `scenario / prompt / voice_id` (string; 示例必填): text-reading 必须提供 voice_id，文本限 1～300 字符。omni-dubbing 支持 1～10,000 字符，voice_id 可选。配音可单独参考一张图，或传最多 6 段音频和 1 段视频。 

保存 task_id，通过音频任务查询接口轮询。状态为 succeeded 后，用同一 API Key 下载 audio 文件。

### seed-audio-1.5
https://www.oopii.cc/mai-seed-audio/v1/audio/generations
```json
{
  "model": "seed-audio-1.5",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136",
  "scenario": "text-reading"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/mai-seed-audio/v1/audio/generations" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seed-audio-1.5",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136",
  "scenario": "text-reading"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seed-audio-1.5\",\n  \"prompt\": \"欢迎来到海边。\",\n  \"voice_id\": \"6954271730848240136\",\n  \"scenario\": \"text-reading\"\n}")
response = requests.post(
    "https://www.oopii.cc/mai-seed-audio/v1/audio/generations",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/mai-seed-audio/v1/audio/generations", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seed-audio-1.5",
  "prompt": "欢迎来到海边。",
  "voice_id": "6954271730848240136",
  "scenario": "text-reading"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "task_example",
  "status": "submitted"
}
```
```json
{
  "task_id": "task_example",
  "status": "succeeded",
  "result": {
    "duration": 4
  }
}
```

## seedream-5.5-官: seedream-5.5-官

支持 1K、1.5K、2K 或合法像素尺寸，最多 14 张参考图，n 可选 1～16。分层需恰好一张参考图且 n=1。

- POST /v1/images/generations?async=true
- POST /v1/images/edits?async=true
- GET /v1/images/tasks/{task_id}
- `prompt / resolution / n` (string / string / integer; 按模式填写): 支持 1K、1.5K、2K 或合法像素尺寸，最多 14 张参考图，n 可选 1～16。分层需恰好一张参考图且 n=1。 

### seedream-5.5-官
https://www.oopii.cc/v1/images/generations?async=true
```json
{
  "model": "seedream-5.5-官",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seedream-5.5-官",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seedream-5.5-官\",\n  \"prompt\": \"A red sailboat crosses a quiet lake at sunrise.\",\n  \"resolution\": \"2K\",\n  \"n\": 1\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/generations?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/generations?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seedream-5.5-官",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "task_example",
  "status": "queued"
}
```

## seedream-5.5（官4K）: seedream-5.5（官4K）

支持 1K、1.5K、2K、3K；4K 使用明确的宽×高像素尺寸，如 3840x2160。每次生成一张，最多 10 张参考图。模型 ID 使用全角括号。

- POST /v1/images/generations?async=true
- POST /v1/images/edits?async=true
- GET /v1/images/tasks/{task_id}
- `prompt / resolution / n` (string / string / integer; 按模式填写): 支持 1K、1.5K、2K、3K；4K 使用明确的宽×高像素尺寸，如 3840x2160。每次生成一张，最多 10 张参考图。模型 ID 使用全角括号。 

### seedream-5.5（官4K）
https://www.oopii.cc/v1/images/generations?async=true
```json
{
  "model": "seedream-5.5（官4K）",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seedream-5.5（官4K）",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seedream-5.5（官4K）\",\n  \"prompt\": \"A red sailboat crosses a quiet lake at sunrise.\",\n  \"resolution\": \"2K\",\n  \"n\": 1\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/generations?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/generations?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seedream-5.5（官4K）",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "resolution": "2K",
  "n": 1
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "task_example",
  "status": "queued"
}
```

## Dou 5.5: dou-5-5

Dou 5.5 使用 Images API，传入精确像素尺寸和公开参考图 URL。

- POST /v1/images/generations?async=true
- POST /v1/images/edits?async=true
- GET /v1/images/tasks/{task_id}
- GET /v1/images/tasks/{task_id}/content?index=0
- `model` (string; 示例必填): 准确的 API 模型 ID dou-5-5
- `prompt` (string; 示例必填): 描述主体、构图、风格、光线和限制条件。 
- `n` (integer; 按模式填写): 每次请求一张图片 1
- `size` (string; 按模式填写): 宽高比与尺寸映射 1:1→2048x2048; 16:9→2048x1152; 9:16→1152x2048; 4:3→2048x1536; 3:4→1536x2048; 21:9→2048x878
- `image` (string[]; 按模式填写): 参考图 URL HTTPS URL[]; ≤9
- `watermark / response_format` (boolean / string; 按模式填写): 本接入固定值 watermark=false; response_format="url"

Dou 5.5 建议使用上表通用的 2K 尺寸。画布还提供 1K 和其他比例，但支持情况因渠道而异。不要照搬 GPT 的 quality、strength 或 GIF 参数。

Dou 5.5 的 JSON 编辑请求在 image 中传公开 URL。软件使用 multipart 的 image/image[] 上传，并可能为仅支持 URL 的渠道附带 oopii_reference_urls_v1。两种传输方式二选一，不要在同一请求中混用 URL 与文件参考图。

携带 async=true 提交一次并保存 task_id。每 5 秒查询，直到 succeeded、failed 或 expired；仅凭 progress 不能判断完成。

### 文生图示例
https://www.oopii.cc/v1/images/generations?async=true
```json
{
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"dou-5-5\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"2048x1152\",\n  \"watermark\": false,\n  \"response_format\": \"url\"\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/generations?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/generations?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 参考图编辑
https://www.oopii.cc/v1/images/edits?async=true
```json
{
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/edits?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"dou-5-5\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"2048x1152\",\n  \"watermark\": false,\n  \"response_format\": \"url\",\n  \"image\": [\n    \"https://your-storage.example.com/reference.png\"\n  ]\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/edits?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/edits?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "dou-5-5",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "watermark": false,
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "image_task_example",
  "status": "submitted",
  "status_url": "/v1/images/tasks/image_task_example",
  "content_url": "/v1/images/tasks/image_task_example/content"
}
```
```json
{
  "task_id": "image_task_example",
  "status": "succeeded",
  "data": [
    {
      "url": "https://your-storage.example.com/result.png"
    }
  ]
}
```

## Suno 音乐: suno_music

通过灵感描述或自定义歌词生成歌曲，完成后下载全部音频产物。

- POST /jieapi-suno/submit/music
- GET /jieapi-suno/fetch/{task_id}
- GET /v1/tasks/{task_id}/artifacts
- GET /v1/tasks/{task_id}/artifacts/{key}/content
- `mv` (string; 示例必填): 版本 chirp-v3.0 | chirp-v3.5 | chirp-v4 | chirp-auk | chirp-bluejay | chirp-crow
- `gpt_description_prompt` (string; 按模式填写): 灵感模式下描述希望生成的歌曲。 ≤3000
- `prompt / tags / title` (string; 按模式填写): 自定义模式：prompt 填歌词，tags 填音乐风格，title 填歌名。 prompt≤5000; tags≤1000; title≤100
- `make_instrumental` (boolean; 按模式填写): 纯音乐使用 true；自定义纯音乐请求中 prompt 留空，tags 必须填写。 true | false

接口路径选择 suno_music，mv 选择 Suno 版本。不要传 OpenAI 音频的 input 字段。这里的长度限制与软件画布一致。

保存 data 返回的任务 ID，轮询至 data.status 为 SUCCESS 或 FAILURE。NOT_START、SUBMITTED、QUEUED、IN_PROGRESS 均表示尚未完成。成功后查询 artifacts，按各音频 key 下载；轮询响应不直接提供歌曲 URL。

### 请求示例
https://www.oopii.cc/jieapi-suno/submit/music
```json
{
  "mv": "chirp-crow",
  "make_instrumental": false,
  "gpt_description_prompt": "A hopeful folk song about returning home."
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi-suno/submit/music" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "mv": "chirp-crow",
  "make_instrumental": false,
  "gpt_description_prompt": "A hopeful folk song about returning home."
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"mv\": \"chirp-crow\",\n  \"make_instrumental\": false,\n  \"gpt_description_prompt\": \"A hopeful folk song about returning home.\"\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi-suno/submit/music",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi-suno/submit/music", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "mv": "chirp-crow",
  "make_instrumental": false,
  "gpt_description_prompt": "A hopeful folk song about returning home."
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 自定义歌词
https://www.oopii.cc/jieapi-suno/submit/music
```json
{
  "mv": "chirp-crow",
  "make_instrumental": false,
  "prompt": "[Verse]\nThe morning light will lead us home.",
  "tags": "acoustic folk, warm vocals",
  "title": "Morning Light"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi-suno/submit/music" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "mv": "chirp-crow",
  "make_instrumental": false,
  "prompt": "[Verse]\nThe morning light will lead us home.",
  "tags": "acoustic folk, warm vocals",
  "title": "Morning Light"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"mv\": \"chirp-crow\",\n  \"make_instrumental\": false,\n  \"prompt\": \"[Verse]\\nThe morning light will lead us home.\",\n  \"tags\": \"acoustic folk, warm vocals\",\n  \"title\": \"Morning Light\"\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi-suno/submit/music",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi-suno/submit/music", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "mv": "chirp-crow",
  "make_instrumental": false,
  "prompt": "[Verse]\nThe morning light will lead us home.",
  "tags": "acoustic folk, warm vocals",
  "title": "Morning Light"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "code": "success",
  "data": "task_example"
}
```
```json
{
  "code": "success",
  "data": {
    "task_id": "task_example",
    "status": "SUCCESS",
    "data": null
  }
}
```
```json
{
  "task_id": "task_example",
  "artifacts": [
    {
      "key": "audio_example",
      "type": "audio",
      "mime_type": "audio/mpeg"
    }
  ]
}
```

## Suno 歌词: suno_lyrics

通过 Suno 原生任务接口生成歌词。

- POST /jieapi-suno/submit/lyrics
- GET /jieapi-suno/fetch/{task_id}
- `prompt` (string; 示例必填): 提示 

歌词接口选择 suno_lyrics，仅传 prompt。使用保存的任务 ID 轮询，SUCCESS 后从 data.data 读取歌词结果。歌词任务不生成音频产物。

### 请求示例
https://www.oopii.cc/jieapi-suno/submit/lyrics
```json
{
  "prompt": "Write hopeful lyrics about returning home."
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi-suno/submit/lyrics" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "prompt": "Write hopeful lyrics about returning home."
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"prompt\": \"Write hopeful lyrics about returning home.\"\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi-suno/submit/lyrics",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi-suno/submit/lyrics", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "prompt": "Write hopeful lyrics about returning home."
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "code": "success",
  "data": "task_example"
}
```

## FLUX 3 Image: flux-3-image

使用 FLUX 3 生成或编辑单张图片，请使用网关接受的精确尺寸。

- POST /v1/images/generations?async=true
- POST /v1/images/edits?async=true
- GET /v1/images/tasks/{task_id}
- GET /v1/images/tasks/{task_id}/content?index=0
- `model` (string; 示例必填): 准确的 API 模型 ID flux-3-image
- `prompt` (string; 示例必填): 描述主体、构图、风格、光线和限制条件。 
- `n` (integer; 按模式填写): 每次请求一张图片 1
- `size` (string; 按模式填写): 请使用所列的精确像素尺寸；当前网关不接受竖版 2K 和 4K。 auto | 1024x1024 | 1536x1024 | 1024x1536 | 2560x1440 | 3840x2160
- `image` (string[]; 按模式填写): 最多 16 张公开图片 URL 或 PNG/JPEG/WebP data URL，每张参考图不超过 20 MiB；编辑至少需要一张参考图。 
- `output_format` (string; 按模式填写): 输出格式 png (default) | jpeg | webp
- `response_format` (string; 按模式填写): 响应格式 url | b64_json
- `quality` (string; 按模式填写): 画质 auto | low | medium | high

FLUX 不接受 mask、background、images、resolution 或 aspect_ratio。请使用 image 和 size；不支持 GIF 和 SVG。

携带 async=true 提交一次并保存 task_id。每 5 秒查询，直到 succeeded、failed 或 expired；仅凭 progress 不能判断完成。

### 请求示例
https://www.oopii.cc/v1/images/generations?async=true
```json
{
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"flux-3-image\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"1024x1024\",\n  \"output_format\": \"png\",\n  \"response_format\": \"url\"\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/generations?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/generations?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 参考图编辑
https://www.oopii.cc/v1/images/edits?async=true
```json
{
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/edits?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"flux-3-image\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"1024x1024\",\n  \"output_format\": \"png\",\n  \"response_format\": \"url\",\n  \"image\": [\n    \"https://your-storage.example.com/reference.png\"\n  ]\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/edits?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/edits?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "flux-3-image",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "1024x1024",
  "output_format": "png",
  "response_format": "url",
  "image": [
    "https://your-storage.example.com/reference.png"
  ]
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "image_task_example",
  "status": "submitted",
  "status_url": "/v1/images/tasks/image_task_example",
  "content_url": "/v1/images/tasks/image_task_example/content"
}
```
```json
{
  "task_id": "image_task_example",
  "status": "succeeded",
  "data": [
    {
      "url": "https://your-storage.example.com/result.png"
    }
  ]
}
```

## 音频生成: seed-audio-1.0

通过文本提示词生成语音、音乐及音效。此接口同步返回包含音频的 JSON。

- POST /jieapi/v1/audio/speech?async=true
- GET /v1/audio/tasks/{task_id}
- GET /v1/audio/tasks/{task_id}/content
- POST /jieapi/v1/audio/speech
- `model` (string; 示例必填): 准确的 API 模型 ID seed-audio-1.0
- `text_prompt` (string; 示例必填): 在提示词中描述音频，并引用参考说话人。 1–3000 Unicode characters; @音频1 / @音频2 / @音频3 / @图片1
- `refs` (object[]; 按模式填写): 最多使用 3 个音频参考或 1 张图片，不可混用音频和图片。 maxItems(audio)=3; maxItems(image)=1; audio ≤30s; file ≤10MiB; image=jpeg/png/webp
- `refs[]` (object; 按模式填写): 每个参考对象只能包含下列字段之一。Base64 数据不带 data URL 前缀。 speaker | audio_data | audio_url | image_data | image_url
- `audio_config.format` (string; 按模式填写): 音频编码格式 mp3 (default) | wav | pcm | ogg_opus
- `audio_config.sample_rate` (integer; 按模式填写): 采样率单位为 Hz，可选值取决于编码格式。 mp3: 8000,16000,24000,32000,44100,48000; wav/pcm: +40000; ogg_opus: 48000
- `audio_config.speech_rate / loudness_rate` (integer; 按模式填写): 语速与响度调整 -50…100
- `audio_config.pitch_rate` (integer; 按模式填写): 音调调整 -12…12
- `audio_config.enable_subtitle` (boolean; 按模式填写): 在响应中返回字幕。 true | false

Seed Audio 也支持 async=true。保存 task_id，轮询 /v1/audio/tasks/{task_id} 至 succeeded、failed 或 expired；成功后通过 /content 下载。不加 async=true 时，直接读取同步音频响应。

路径为 /jieapi/v1/audio/speech，不是 /v1/audio/speech。文本字段为 text_prompt，不是 input。不要发送 duration、seconds、n 或 stream。

从同步响应中读取 audio（base64）或 url。供应商链接为临时链接，请及时保存音频，无需轮询任务。

duration 为处理后的音频时长；original_duration 为计费用的原始时长，大于 0 且不超过 120 秒。

### 异步请求示例
https://www.oopii.cc/jieapi/v1/audio/speech?async=true
```json
{
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000
  }
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi/v1/audio/speech?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000
  }
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seed-audio-1.0\",\n  \"text_prompt\": \"A calm narrator says: Welcome to our story.\",\n  \"audio_config\": {\n    \"format\": \"mp3\",\n    \"sample_rate\": 24000\n  }\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi/v1/audio/speech?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi/v1/audio/speech?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000
  }
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 请求示例
https://www.oopii.cc/jieapi/v1/audio/speech
```json
{
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000,
    "enable_subtitle": true
  }
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi/v1/audio/speech" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000,
    "enable_subtitle": true
  }
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seed-audio-1.0\",\n  \"text_prompt\": \"A calm narrator says: Welcome to our story.\",\n  \"audio_config\": {\n    \"format\": \"mp3\",\n    \"sample_rate\": 24000,\n    \"enable_subtitle\": true\n  }\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi/v1/audio/speech",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi/v1/audio/speech", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seed-audio-1.0",
  "text_prompt": "A calm narrator says: Welcome to our story.",
  "audio_config": {
    "format": "mp3",
    "sample_rate": 24000,
    "enable_subtitle": true
  }
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 音频参考示例
https://www.oopii.cc/jieapi/v1/audio/speech
```json
{
  "model": "seed-audio-1.0",
  "text_prompt": "@音频1 says: Welcome back.",
  "refs": [
    {
      "audio_url": "https://media.example.com/voice.mp3"
    }
  ],
  "audio_config": {
    "format": "mp3"
  }
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/jieapi/v1/audio/speech" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "seed-audio-1.0",
  "text_prompt": "@音频1 says: Welcome back.",
  "refs": [
    {
      "audio_url": "https://media.example.com/voice.mp3"
    }
  ],
  "audio_config": {
    "format": "mp3"
  }
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"seed-audio-1.0\",\n  \"text_prompt\": \"@音频1 says: Welcome back.\",\n  \"refs\": [\n    {\n      \"audio_url\": \"https://media.example.com/voice.mp3\"\n    }\n  ],\n  \"audio_config\": {\n    \"format\": \"mp3\"\n  }\n}")
response = requests.post(
    "https://www.oopii.cc/jieapi/v1/audio/speech",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/jieapi/v1/audio/speech", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "seed-audio-1.0",
  "text_prompt": "@音频1 says: Welcome back.",
  "refs": [
    {
      "audio_url": "https://media.example.com/voice.mp3"
    }
  ],
  "audio_config": {
    "format": "mp3"
  }
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "audio": "<base64>",
  "url": "https://media.example.com/result.mp3",
  "duration": 6.2,
  "original_duration": 6.2
}
```

## Midjourney 独立图片接口: Midjourney v8.2

这是 AI 图片节点中的独立模型，使用 Images API；单独的 Midjourney 任务节点使用 /mj 路由。

- POST /v1/images/generations?async=true
- POST /v1/images/edits?async=true
- GET /v1/images/tasks/{task_id}
- GET /v1/images/tasks/{task_id}/content?index=0
- `model` (string; 示例必填): 准确的 API 模型 ID Midjourney v8.2
- `prompt` (string; 示例必填): prompt 使用纯文本，控制参数放到各自的 JSON 字段。 1–1024 characters; no -- commands
- `n / resolution / response_format` (integer / string / string; 示例必填): 本接入固定值 n=1; resolution="2k"; response_format="url"
- `size` (string; 示例必填): 宽高比与尺寸映射 1:1→2048x2048; 16:9→2048x1152; 9:16→1152x2048; 4:3→2048x1536; 3:4→1536x2048; 3:2→2048x1360; 2:3→1360x2048; 4:5→1632x2040; 5:4→5:4; 21:9→2016x864
- `quality` (string; 按模式填写): quality 必须使用字符串。 "0.25" | "0.5" | "1" | "2"
- `image` (string; 按模式填写): 编辑时必填：一个图片 URL 或 data URL。编辑请求同样使用 application/json。 maxImages=1; file ≤10MiB; https://… | data:image/png;base64,…
- `iw` (number; 按模式填写): 编辑参考图权重 0.5 | 1 | 2 | 3
- `style / stylize` (string / integer; 按模式填写): 风格控制 style=""|"raw"; stylize=0…1000 (default 100)
- `chaos / weird / seed` (integer; 按模式填写): 变化与随机种子控制 chaos=0…100; weird=0…3000; seed=0…4294967295
- `sref / sw` (string / integer; 按模式填写): 风格参考与权重 sref=string; sw=0…1000
- `tile / negative_prompt / output_format` (boolean / string / string; 按模式填写): 可选输出控制 tile=true|false; negative_prompt=string; output_format=jpeg|png
- `extra` (string; 按模式填写): 可选风格代码，不要发送画布内部字段 mj_style_codes。 --p | --profile | --sref

model 必须为 Midjourney v8.2，不带内部前缀 oopii/。Midjourney v8.1 为历史版本。

携带 async=true 提交一次并保存 task_id。每 5 秒查询，直到 succeeded、failed 或 expired；仅凭 progress 不能判断完成。

一次生成可能返回多张图片。成功后读取完整 data 数组，按从 0 开始的 index 分别下载。

轮询超时后，用已保存的任务 ID 继续 GET。网络异常导致提交结果不明确时，不要自动重发计费 POST。

### 文生图示例
https://www.oopii.cc/v1/images/generations?async=true
```json
{
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url"
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/generations?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url"
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"Midjourney v8.2\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"2048x1152\",\n  \"resolution\": \"2k\",\n  \"quality\": \"1\",\n  \"response_format\": \"url\"\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/generations?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/generations?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url"
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 图片编辑示例
https://www.oopii.cc/v1/images/edits?async=true
```json
{
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url",
  "image": "https://media.example.com/reference.jpg",
  "iw": 1
}
```

```curl
curl --fail-with-body "https://www.oopii.cc/v1/images/edits?async=true" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url",
  "image": "https://media.example.com/reference.jpg",
  "iw": 1
}
JSON
```

```python
import json
import os
import requests

payload = json.loads("{\n  \"model\": \"Midjourney v8.2\",\n  \"prompt\": \"A cinematic mountain landscape at sunrise.\",\n  \"n\": 1,\n  \"size\": \"2048x1152\",\n  \"resolution\": \"2k\",\n  \"quality\": \"1\",\n  \"response_format\": \"url\",\n  \"image\": \"https://media.example.com/reference.jpg\",\n  \"iw\": 1\n}")
response = requests.post(
    "https://www.oopii.cc/v1/images/edits?async=true",
    headers={"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"},
    json=payload, timeout=180,
)
response.raise_for_status()
print(response.json())
```

```javascript
const response = await fetch("https://www.oopii.cc/v1/images/edits?async=true", {
  method: 'POST',
  headers: { Authorization: `Bearer ${process.env.NEW_API_KEY}`, 'Content-Type': 'application/json' },
  body: JSON.stringify({
  "model": "Midjourney v8.2",
  "prompt": "A cinematic mountain landscape at sunrise.",
  "n": 1,
  "size": "2048x1152",
  "resolution": "2k",
  "quality": "1",
  "response_format": "url",
  "image": "https://media.example.com/reference.jpg",
  "iw": 1
}),
  signal: AbortSignal.timeout(180000),
})
if (!response.ok) throw new Error(await response.text())
console.log(await response.json())
```

### 响应示例
```json
{
  "task_id": "img_example",
  "status": "submitted",
  "status_url": "/v1/images/tasks/img_example",
  "content_url": "/v1/images/tasks/img_example/content",
  "expires_at": 0
}
```
```json
{
  "task_id": "img_example",
  "status": "succeeded",
  "data": [
    {
      "url": "https://media.example.com/image-1.png"
    },
    {
      "url": "https://media.example.com/image-2.png"
    }
  ]
}
```

# 第三方视频 API 接入指南

Base URL: https://www.oopii.cc

目录已于 2026-10-12 对照启用渠道核对。实际可用模型取决于 API Key 和分组，请先查询 /v1/models。

统一流程：POST /v1/videos 提交 JSON；保存返回的 id（兼容 task_id）；GET /v1/videos/{task_id} 轮询；完成后 GET /v1/videos/{task_id}/content 下载视频二进制。Base URL 只填写站点根地址，如 https://www.oopii.cc，不要重复拼接 /v1。

提交、查询和下载都使用 Authorization: Bearer <NEW_API_KEY>；提交还需 Content-Type: application/json。密钥从环境变量读取。下方 cURL 使用 Bash 语法；Python 需要 requests；JavaScript 使用 Node.js 20+。

给 LLM 的规则：先选准确 model，再使用该分组的字段。duration ≠ seconds、ratio ≠ aspect_ratio、images ≠ image_urls ≠ content ≠ messages；不要跨分组替换字段。除明确列出的兼容字段外不要自行补充 n、seed、fps、negative_prompt、generate_audio 或供应商地址。这里的输入模式是说明概念，不是要发送的 inputMode/input_mode 字段。

参考图片、视频和音频的 URL 均由开发者自行提供，文件存放在开发者自己的存储或第三方存储服务。将 URL 直接填入所选模型的素材字段；不要将参考文件上传至 OOpii 服务器，也不要假设存在 OOpii 素材上传接口。上游服务必须能够在无需登录、无需额外鉴权请求头的情况下拉取 HTTPS 文件直链。可以使用签名 URL，但有效期须覆盖整个生成过程。请将 your-storage.example.com 示例地址替换为实际文件直链，不要使用本地路径、blob:、data:、asset://、登录页或预览页。文生视频时省略素材字段，素材数量及长度遵循对应模型限制。

文生视频：省略所有素材字段（Grok 单图预览模型不支持）。参考生成：按该分组放入素材，数组顺序对应提示词中的编号。首帧/首尾帧：仅按明确支持的分组示例使用，不要把参考图片自动解释成首尾帧。

HTTP 2xx 只表示请求已受理，不表示视频已完成。queued / pending / submitted / not_start 为等待，in_progress / processing / running 为生成中；completed / succeeded / success / done 为成功；failed / failure / error / cancelled / canceled / expired 为失败终态。兼容大小写；每 5 秒查询一次，设置总超时。progress 缺失或为 100 都不能代替终态判断。

提交 POST 超时或网络中断时，任务可能已创建，不要自动重提产生重复计费。拿到任务 ID 后持久保存；轮询超时不代表任务取消，可稍后用原 ID 继续查询。查询出现 429/5xx 可退避重试原 GET，示例为便于排错会直接报告 HTTP 错误。

优先使用本站 /content 下载最终视频，该响应是二进制而非 JSON。不要依赖固定 CDN 域名，也不要把中间参考素材或缩略图当最终结果。如通道返回多个最终视频，软件会解析多个结果 URL；/content 示例只下载主视频。下载第三方结果直链时不要携带本站 API Key。

此处是接入参数说明，不是实时可用性承诺。调用前可用 GET /v1/models 查看当前令牌可见模型，按返回的完整 ID 选择；软件显示名称和内部适配器名称不能替代 API model。不要根据本文推算价格。

- `model` (string): 从下方列表复制完整模型 ID，中文、连字符和大小写必须一致。
- `prompt` (string): 非空提示词。引用素材时使用本分组的标记与顺序。H3 上限及其他已知限制见分组说明。

## HappyWan

### `happywan`

- 时长（秒）: 4–45
- 分辨率: 480p / 720p / 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, adaptive
- 首帧可单独使用，尾帧须配首帧。首尾帧与普通参考素材分开提交。参考音频须配图或视频，自适应画幅须有参考视频。
```json
{
  "maxImages": 50,
  "maxVideos": 10,
  "maxAudios": 10,
  "imageEdgePixels": [
    240,
    8000
  ],
  "maxImageMB": 30,
  "videoSeconds": [
    2,
    45
  ],
  "videoFormats": [
    "mp4",
    "mov"
  ],
  "maxVideoMB": 200,
  "maxPromptCharacters": 20000,
  "defaultResolution": "720p",
  "defaultDuration": 5,
  "defaultRatioWithoutVideo": "16:9"
}
```

- `omni_reference_task_type` (string; 按模式填写): 默认 auto。延长视频时传入原视频，duration 表示新增片段的秒数。
- `images / videos / audios / start_frame / end_frame` (URL[]; 按模式填写): 首帧可单独使用，尾帧须配首帧。首尾帧与普通参考素材分开提交。参考音频须配图或视频，自适应画幅须有参考视频。
- `generate_audio / watermark` (boolean; 按模式填写): 分别控制同步音频生成与水印。

默认组每计费秒 480p ¥0.17、720p ¥0.33、1080p ¥0.60。成片秒数加上参考视频合计时长（四舍五入）。参考图和音频不计时。例如 720p 成片 5 秒，参考视频共 4.67 秒，结算 ¥3.30。

提交时按请求生成时长加上实测参考视频总时长（合计后四舍五入）预留余额。成功后按实际用量结算，失败退还预留额度。无法读取参考视频时长时，提交失败且不扣费。

### HappyWan · 720p

POST /v1/videos

```json
{
  "model": "happywan",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "happywan",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
JSON
```

### HappyWan · extend

POST /v1/videos

```json
{
  "model": "happywan",
  "prompt": "Continue the camera movement in @视频1.",
  "videos": [
    "https://your-storage.example.com/reference.mp4"
  ],
  "omni_reference_task_type": "extend",
  "resolution": "1080p",
  "duration": 6,
  "ratio": "adaptive"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "happywan",
  "prompt": "Continue the camera movement in @视频1.",
  "videos": [
    "https://your-storage.example.com/reference.mp4"
  ],
  "omni_reference_task_type": "extend",
  "resolution": "1080p",
  "duration": 6,
  "ratio": "adaptive"
}
JSON
```

## 全能视频-sd2.5

### `全能视频-sd2.5`

- 时长（秒）: 4–30
- 分辨率: 480p / 720p / 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "firstLastFrame": true,
  "draft": true
}
```

- `duration / resolution / ratio` (integer / string / string; 按模式填写): 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。

### 全能视频-sd2.5

POST /v1/videos

```json
{
  "model": "全能视频-sd2.5",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频-sd2.5",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
JSON
```

## 全能视频-sd2.0

### `全能视频-sd2.0`

- 时长（秒）: 4–15
- 分辨率: 480p / 720p / 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "firstLastFrame": true,
  "draft": false
}
```

- `duration / resolution / ratio` (integer / string / string; 按模式填写): 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。

### 全能视频-sd2.0

POST /v1/videos

```json
{
  "model": "全能视频-sd2.0",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频-sd2.0",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
JSON
```

## 活动seedanco2.5-720

### `活动seedanco2.5-720`

- 时长（秒）: 5–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "firstLastFrame": false,
  "draft": false
}
```

- `duration / resolution / ratio` (integer / string / string; 按模式填写): 从本型号所列范围选择时长、分辨率与画幅。参考素材 URL 分别放入 images、videos、audios 数组。

### 活动seedanco2.5-720

POST /v1/videos

```json
{
  "model": "活动seedanco2.5-720",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "活动seedanco2.5-720",
  "prompt": "A red sailboat crosses a quiet lake at sunrise.",
  "duration": 5,
  "resolution": "720p",
  "ratio": "16:9"
}
JSON
```

## 全能视频2.5-301010-sss

### `全能视频2.5-301010-sss`

- 时长（秒）: 5–30
- 分辨率: 480p / 720p / 1080p
- 画面比例: 16:9, 9:16, 4:3, 3:4, 1:1, 21:9, adaptive
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ],
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50
}
```

- `duration` (integer; 按模式填写): 输出时长为 5 至 30 秒的整数，默认 5 秒。也可使用 seconds。
- `ratio` (string; 按模式填写): 默认 16:9，也可使用 aspect_ratio。
- `resolution` (string; 按模式填写): 输出分辨率可选 480p、720p（默认）或 1080p。
- `images / videos / audios` (string | string[]; 按模式填写): 按类型传入公网可访问的素材 URL，最多 30 张图片、10 段视频和 10 段音频。三个字段也可分别写作 reference_images、reference_videos、reference_audio，每类只用一个字段名。
- `first_frame / last_frame` (string | string[]; 按模式填写): 传入一张首帧图片的 URL，可再传一张尾帧。尾帧必须与首帧配对。别名为 start_frame 和 end_frame，首尾帧不能与参考素材混用。
- `generate_audio / watermark / camera_fixed` (boolean; 按模式填写): 分别控制是否生成音频、添加水印和固定镜头。
- `seed` (integer; 按模式填写): 可选随机种子，取值为 JavaScript 安全整数。

每次 JSON 请求创建一个异步视频任务。n 和 stream 可省略；如需传入，只能使用 n=1 和 stream=false。

default 分组按输出秒数计费。480p 每秒 ¥0.30，720p 每秒 ¥0.39，1080p 每秒 ¥0.85。480p 生成 5 秒为 ¥1.50，当前价格以模型广场为准。

### 请求示例

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "resolution": "480p",
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "resolution": "480p",
  "ratio": "16:9"
}
JSON
```

### 示例：图片 + 运动参考视频 + 音频

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "Show the pictured dancer following the reference movement in time with the music.",
  "images": [
    "https://your-storage.example.com/dancer.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/movement.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/music.mp3"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "Show the pictured dancer following the reference movement in time with the music.",
  "images": [
    "https://your-storage.example.com/dancer.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/movement.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/music.mp3"
  ]
}
JSON
```

### 首尾帧示例

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "Move smoothly from the opening frame to the closing frame.",
  "first_frame": "https://your-storage.example.com/start.jpg",
  "last_frame": "https://your-storage.example.com/end.jpg"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-sss",
  "prompt": "Move smoothly from the opening frame to the closing frame.",
  "first_frame": "https://your-storage.example.com/start.jpg",
  "last_frame": "https://your-storage.example.com/end.jpg"
}
JSON
```

## 全能视频2.5-30-720

### `全能视频2.5-30-720`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 30,
  "maxPromptCharacters": 20000,
  "audioRequiresVisual": false,
  "maxVideoSeconds": 30,
  "maxAudioSeconds": 30,
  "maxTotalVideoSeconds": 30
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

混合参考最多 30 张图片、10 段视频、10 段音频，合计不超过 30 个。每段音视频 2–30 秒，音视频总时长合计不超过 30 秒。包含音视频或超过 9 张图片时，生成时长至少 5 秒。

### 请求示例

POST /v1/videos

```json
{
  "model": "全能视频2.5-30-720",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-30-720",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## 全能视频2.0-fast-720

### `全能视频2.0-fast-720`

- 时长（秒）: 15
- 分辨率: 720p
- 画面比例: 16:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 1,
  "maxVideos": 1,
  "maxAudios": 0,
  "maxTotal": 2,
  "maxVideoSeconds": 15,
  "maxPromptCharacters": 2000,
  "audioRequiresVisual": true
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

此 Fast 型号固定 15 秒、720p、16:9。最多 1 张参考图和 1 段参考视频，不支持音频及首尾帧模式。

### 请求示例

POST /v1/videos

```json
{
  "model": "全能视频2.0-fast-720",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 15,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-fast-720",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 15,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## 全能视频2.5-1055-flash

### `全能视频2.5-1055-flash`

- 时长（秒）: 4–30
- 分辨率: 480p / 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 10,
  "maxVideos": 5,
  "maxAudios": 5,
  "maxTotal": 20,
  "maxPromptCharacters": 45000,
  "audioRequiresVisual": false
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

Flash 支持 480p／720p、4–30 秒，最多 10 张图片、5 段视频、5 段音频，合计 20 个参考素材。在 images、videos、audios 中传公开 URL。

### 请求示例

POST /v1/videos

```json
{
  "model": "全能视频2.5-1055-flash",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-1055-flash",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## MiniMax H3：可选时长

### `Minimax-H3-768p-5-15s`

- 时长（秒）: 5–15
- 分辨率: 768p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 1,
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12
}
```

### `Minimax-H3-1080p-5-15s`

- 时长（秒）: 5–15
- 分辨率: 1080p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 1,
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12
}
```

### `Minimax-H3-1440p-5-15s`

- 时长（秒）: 5–15
- 分辨率: 1440p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 1,
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12
}
```

### `Minimax-H3-768p-933-10s-15s`

- 时长（秒）: 10–15
- 分辨率: 768p
- 画面比例: 16:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 1,
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12
}
```

### `MiniMax-H3-933-1080p-10-15s`

- 时长（秒）: 10–15
- 分辨率: 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 0,
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 12
}
```

### `MiniMax-H3-933-1440p-10-15s`

- 时长（秒）: 10–15
- 分辨率: 1440p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "minImages": 1,
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 12
}
```

- `seconds` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `images` (string[]; 按模式填写): 参考图 URL
- `audio_urls / video_urls` (string[]; 按模式填写): H3 的参考素材限制取决于具体型号。不要传 resolution、videos、audios；清晰度由模型 ID 指定，素材使用 video_urls、audio_urls。1080p 933 也接受 metadata.video_urls 和 metadata.audio_urls。
- `ratio / aspect_ratio` (string; 按模式填写): 从模型行列出的比例中选择，示例显式使用 16:9。

H3 930 必须提供 1–9 张图片，不支持参考视频。H3 933 的 768p 也必须传图且仅支持 16:9；1080p 可纯文本生成；1440p 必须传图。933 的 1080p、1440p 最多支持 3 段视频。各档最多 3 段音频、合计 12 个参考素材。

### Minimax-H3-768p-5-15s

POST /v1/videos

```json
{
  "model": "Minimax-H3-768p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-768p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
JSON
```

### Minimax-H3-1080p-5-15s

POST /v1/videos

```json
{
  "model": "Minimax-H3-1080p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-1080p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
JSON
```

### Minimax-H3-1440p-5-15s

POST /v1/videos

```json
{
  "model": "Minimax-H3-1440p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-1440p-5-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 5,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9"
}
JSON
```

### Minimax-H3-768p-933-10s-15s

POST /v1/videos

```json
{
  "model": "Minimax-H3-768p-933-10s-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-768p-933-10s-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ]
}
JSON
```

### MiniMax-H3-933-1080p-10-15s

POST /v1/videos

```json
{
  "model": "MiniMax-H3-933-1080p-10-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "aspect_ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "MiniMax-H3-933-1080p-10-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "aspect_ratio": "16:9"
}
JSON
```

### MiniMax-H3-933-1440p-10-15s

POST /v1/videos

```json
{
  "model": "MiniMax-H3-933-1440p-10-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "aspect_ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "MiniMax-H3-933-1440p-10-15s",
  "prompt": "A cinematic shot of the reference character.",
  "seconds": 10,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "aspect_ratio": "16:9"
}
JSON
```

## 全能视频：聚合型号

### `全能视频2.0-903-720-聚合`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12,
  "inputModes": [
    "textToVideo",
    "reference"
  ]
}
```

### `全能视频2.5-301010-720-聚合`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "inputModes": [
    "textToVideo",
    "reference"
  ]
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

聚合型号按次计费。参考素材能力取决于所选渠道，请明确填写 duration、ratio 和 resolution。提交阶段的切换不代表上游受理后失败仍会重试。

2.0 聚合采用画布通用参数：最多 9 张图片、3 段音频，不含参考视频或首尾帧模式。2.5 聚合在兼容渠道上最多支持 30 张图片、10 段视频、10 段音频。

### 全能视频2.0-903-720-聚合

POST /v1/videos

```json
{
  "model": "全能视频2.0-903-720-聚合",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-903-720-聚合",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.5-301010-720-聚合

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-720-聚合",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/audio.mp3"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-720-聚合",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/audio.mp3"
  ]
}
JSON
```

## 全能视频：2.5 T 型号

### `全能视频2.5-30010-480-T`

- 时长（秒）: 4–30
- 分辨率: 480p
- 画面比例: 16:9, 9:16, 1:1
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 0,
  "maxAudios": 10,
  "maxTotal": 40,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstLastFrame"
  ]
}
```

### `全能视频2.5-30010-720-T`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 0,
  "maxAudios": 10,
  "maxTotal": 40,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstLastFrame"
  ]
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。
- `start_frame / end_frame` (string[]; 按模式填写): 首帧和尾帧各提供一张，必须同时提供；首尾帧模式不可混用图片或音频参考。

T 型号不支持参考视频。请使用带分辨率的公开 ID，不要使用画布别名 全能视频2.5-30010-T；按上游最终计费秒数结算。

### 全能视频2.5-30010-480-T

POST /v1/videos

```json
{
  "model": "全能视频2.5-30010-480-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "480p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-30010-480-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "480p"
}
JSON
```

### 全能视频2.5-30010-720-T

POST /v1/videos

```json
{
  "model": "全能视频2.5-30010-720-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-30010-720-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 首尾帧示例

POST /v1/videos

```json
{
  "model": "全能视频2.5-30010-720-T",
  "prompt": "A smooth transition between the frames.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "start_frame": [
    "https://your-storage.example.com/start.jpg"
  ],
  "end_frame": [
    "https://your-storage.example.com/end.jpg"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-30010-720-T",
  "prompt": "A smooth transition between the frames.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "start_frame": [
    "https://your-storage.example.com/start.jpg"
  ],
  "end_frame": [
    "https://your-storage.example.com/end.jpg"
  ]
}
JSON
```

## 全能视频：token 后缀型号

### `全能视频2.0-933-token`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ]
}
```

### `全能视频2.5-301010-token`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 10,
  "maxAudios": 3,
  "maxTotal": 22,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ]
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。
- `start_frame / end_frame` (string[]; 按模式填写): 每个帧数组填写一个公开图片 URL。使用尾帧时请同时提供首帧；帧模式最多两张图片，不能带参考视频。

虽然名称带 token 后缀，当前站内仍按生成秒数计费，使用参考视频时采用更高档位。最新价格以价格页为准，不要从模型名称推断计费方式。

这些 token 后缀型号使用 duration 和 URL 数组，不使用 seconds 或 content。2.5 型号实际最多接受 9 张图片、3 段音频，不可按 301010 名称推断上限。

### 全能视频2.0-933-token

POST /v1/videos

```json
{
  "model": "全能视频2.0-933-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-933-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.5-301010-token

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ]
}
JSON
```

## Muse 视频

### `muse-video`

- 时长（秒）: 1–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 10,
  "maxVideos": 0,
  "maxAudios": 0,
  "maxTotal": 10,
  "maxPromptCharacters": 100000,
  "audioRequiresVisual": true
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `images` (string[]; 按模式填写): 素材需使用公网可访问的 HTTP(S) URL，不能使用本地路径、内网地址或需要登录的页面。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。

素材需使用公网可访问的 HTTP(S) URL，不能使用本地路径、内网地址或需要登录的页面。

### 示例：纯文本生成

POST /v1/videos

```json
{
  "model": "muse-video",
  "prompt": "A slow camera push through a sunlit forest.",
  "duration": 6,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "muse-video",
  "prompt": "A slow camera push through a sunlit forest.",
  "duration": 6,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 参考图示例

POST /v1/videos

```json
{
  "model": "muse-video",
  "prompt": "Animate the reference character walking through the scene.",
  "duration": 6,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "muse-video",
  "prompt": "Animate the reference character walking through the scene.",
  "duration": 6,
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## 万能视频 3.0

### `万能视频-3.0-720`

- 时长（秒）: 5–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 10,
  "maxVideos": 5,
  "maxAudios": 5,
  "maxTotal": 20,
  "maxPromptCharacters": 20000,
  "audioRequiresVisual": false,
  "maxTotalAudioSeconds": 15
}
```

### `wan3.0-video`

- 时长（秒）: 2–30
- 分辨率: 480p / 720p / 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ],
  "maxImages": 10,
  "maxVideos": 5,
  "maxAudios": 5,
  "maxTotal": 20,
  "maxPromptCharacters": 20000,
  "maxVideoSeconds": 15,
  "audioRequiresVisual": false,
  "maxTotalVideoSeconds": 15,
  "maxVideoAndOutputSeconds": 30,
  "maxTotalAudioSeconds": 15
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 素材需使用公网可访问的 HTTP(S) URL，不能使用本地路径、内网地址或需要登录的页面。
- `start_frame / end_frame` (string[]; 按模式填写): 只有 wan3.0-video 支持这些帧数组：一张首帧，可选一张尾帧。不要与参考素材数组混用。
- `watermark` (boolean; 按模式填写): 仅对 wan3.0-video 发送 watermark=false。

使用所选模型列出的分辨率。

约束中的时长单位均为秒。若有限制，还需检查参考素材总时长以及参考视频与输出的合计时长。

### 示例：图片 + 运动参考视频 + 音频

POST /v1/videos

```json
{
  "model": "万能视频-3.0-720",
  "prompt": "Animate the character using the reference motion and audio rhythm.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/sound.mp3"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "万能视频-3.0-720",
  "prompt": "Animate the character using the reference motion and audio rhythm.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/sound.mp3"
  ]
}
JSON
```

### wan3.0-video

POST /v1/videos

```json
{
  "model": "wan3.0-video",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "watermark": false
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "wan3.0-video",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "watermark": false
}
JSON
```

### 首尾帧示例

POST /v1/videos

```json
{
  "model": "wan3.0-video",
  "prompt": "A smooth transition between the two frames.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "watermark": false,
  "start_frame": [
    "https://your-storage.example.com/start.jpg"
  ],
  "end_frame": [
    "https://your-storage.example.com/end.jpg"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "wan3.0-video",
  "prompt": "A smooth transition between the two frames.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "watermark": false,
  "start_frame": [
    "https://your-storage.example.com/start.jpg"
  ],
  "end_frame": [
    "https://your-storage.example.com/end.jpg"
  ]
}
JSON
```

## 全能视频：URL 数组格式

### `全能视频2.0-903-720-c`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 4:3, 1:1, 3:4
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12,
  "inputModes": [
    "textToVideo",
    "reference"
  ]
}
```

### `全能视频2.0-933-720-c`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 4:3, 1:1, 3:4
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference"
  ]
}
```

### `全能视频2.5-301010-T`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "maxPromptCharacters": 100000,
  "audioRequiresVisual": false
}
```

### `全能视频2.5-301010-c`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "maxPromptCharacters": 100000,
  "audioRequiresVisual": false
}
```

### `全能视频2.0-903-720-c1`

- 时长（秒）: 5–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 9,
  "maxVideos": 0,
  "maxAudios": 3,
  "maxTotal": 12,
  "maxPromptCharacters": 20000,
  "audioRequiresVisual": false
}
```

### `全能视频2.0-930-720-c1`

- 时长（秒）: 5–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 0,
  "maxTotal": 12,
  "maxPromptCharacters": 20000,
  "audioRequiresVisual": false,
  "maxVideoSeconds": 15
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

提示词标记使用 @Image1、@Video1、@Audio1（首字母大写），分别对应各素材数组第 1 项，从 1 开始独立编号。

不同模型的限制不可通用。c1 模型的素材限制不同；301010-T 和 301010-c 使用 16:9、9:16、1:1 或 21:9。

### 示例：图片 + 运动参考视频 + 音频

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-T",
  "prompt": "@Image1 walks with the camera motion of @Video1 and the rhythm of @Audio1.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/sound.mp3"
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-T",
  "prompt": "@Image1 walks with the camera motion of @Video1 and the rhythm of @Audio1.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "videos": [
    "https://your-storage.example.com/motion.mp4"
  ],
  "audios": [
    "https://your-storage.example.com/sound.mp3"
  ]
}
JSON
```

### 全能视频2.0-903-720-c

POST /v1/videos

```json
{
  "model": "全能视频2.0-903-720-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-903-720-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.0-933-720-c

POST /v1/videos

```json
{
  "model": "全能视频2.0-933-720-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-933-720-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.5-301010-c

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-c",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.0-903-720-c1

POST /v1/videos

```json
{
  "model": "全能视频2.0-903-720-c1",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-903-720-c1",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

### 全能视频2.0-930-720-c1

POST /v1/videos

```json
{
  "model": "全能视频2.0-930-720-c1",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-930-720-c1",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## 全能视频：content 格式

### `全能视频2.5-301010-480`

- 时长（秒）: 4–30
- 分辨率: 480p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "audioRequiresVisual": false
}
```

### `全能视频2.5-301010-720`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "audioRequiresVisual": false
}
```

### `全能视频2.5-301010-1080`

- 时长（秒）: 4–30
- 分辨率: 1080p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "audioRequiresVisual": false
}
```

### `全能视频-2.0-933-480`

- 时长（秒）: 4–15
- 分辨率: 480p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ],
  "audioRequiresVisual": true
}
```

### `全能视频-2.0-933-720`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ],
  "audioRequiresVisual": true
}
```

### `全能视频2.0-参考视频-720-token`

- 时长（秒）: 4–15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame",
    "firstLastFrame"
  ],
  "audioRequiresVisual": true
}
```

### `全能视频2.5-参考视频-720-token`

- 时长（秒）: 4–30
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 30,
  "maxVideos": 10,
  "maxAudios": 10,
  "maxTotal": 50,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "audioRequiresVisual": false
}
```

- `seconds` (integer; 示例必填): 输出时长，整数秒；必须满足模型及分辨率限制。
- `ratio` (string; 示例必填): 按模型行选择；adaptive 仅普通 933 模型带素材时可用，纯文本不能用，无视频参考系列也不能用。
- `content` (object[]; 按模式填写): 素材对象数组，纯文本时省略。每一项必须同时包含 type、role 和与 type 同名的 URL 对象。
- `content[].type` (string; 按模式填写): image_url / video_url / audio_url；不是普通 URL 字符串数组。
- `content[].role` (string; 按模式填写): 参考模式：reference_image / reference_video / reference_audio，与 type 对应。仅 2.0 支持 image_url 配 first_frame / last_frame。
- `content[].image_url / video_url / audio_url` ({ url: string }; 按模式填写): 例如 image_url: {"url":"https://..."}。使用可公开读取的 HTTPS 文件直链。
- `omni_reference_task_type` (string; 按模式填写): 2.5 参考模式填写 reference；301010-480/720 可省略。2.0 或纯文生视频不填写。

2.0 首帧：仅 1 个 first_frame；首尾帧：1 个 first_frame + 1 个 last_frame。不能单独用 last_frame，也不能与 reference_*、视频或音频混用。2.5 只用参考角色。

参考标记使用小写 @image1、@video1、@audio1，按同类素材在 content 中的出现顺序从 1 编号。

输出时长与参考素材时长是不同参数，请遵循所选模型的限制。

分辨率由模型后缀 -480、-720 或 -1080 决定。不要发送 resolution、duration 或顶层素材数组。

2.5 content 模型只使用 reference 类角色，附带素材时设置 omni_reference_task_type 为 reference。

### 示例：2.5 图片与视频参考

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-720",
  "prompt": "@image1 turns toward the camera, following the movement of @video1.",
  "seconds": 5,
  "ratio": "16:9",
  "omni_reference_task_type": "reference",
  "content": [
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {
        "url": "https://your-storage.example.com/reference.jpg"
      }
    },
    {
      "type": "video_url",
      "role": "reference_video",
      "video_url": {
        "url": "https://your-storage.example.com/motion.mp4"
      }
    }
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-720",
  "prompt": "@image1 turns toward the camera, following the movement of @video1.",
  "seconds": 5,
  "ratio": "16:9",
  "omni_reference_task_type": "reference",
  "content": [
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {
        "url": "https://your-storage.example.com/reference.jpg"
      }
    },
    {
      "type": "video_url",
      "role": "reference_video",
      "video_url": {
        "url": "https://your-storage.example.com/motion.mp4"
      }
    }
  ]
}
JSON
```

### 示例：2.0 首尾帧

POST /v1/videos

```json
{
  "model": "全能视频-2.0-933-720",
  "prompt": "A smooth transition from the opening frame to the closing frame.",
  "seconds": 5,
  "ratio": "16:9",
  "content": [
    {
      "type": "image_url",
      "role": "first_frame",
      "image_url": {
        "url": "https://your-storage.example.com/reference.jpg"
      }
    },
    {
      "type": "image_url",
      "role": "last_frame",
      "image_url": {
        "url": "https://your-storage.example.com/end.jpg"
      }
    }
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频-2.0-933-720",
  "prompt": "A smooth transition from the opening frame to the closing frame.",
  "seconds": 5,
  "ratio": "16:9",
  "content": [
    {
      "type": "image_url",
      "role": "first_frame",
      "image_url": {
        "url": "https://your-storage.example.com/reference.jpg"
      }
    },
    {
      "type": "image_url",
      "role": "last_frame",
      "image_url": {
        "url": "https://your-storage.example.com/end.jpg"
      }
    }
  ]
}
JSON
```

### 全能视频2.5-301010-480

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-480",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-480",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
JSON
```

### 全能视频2.5-301010-1080

POST /v1/videos

```json
{
  "model": "全能视频2.5-301010-1080",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-1080",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
JSON
```

### 全能视频-2.0-933-480

POST /v1/videos

```json
{
  "model": "全能视频-2.0-933-480",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频-2.0-933-480",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
JSON
```

### 全能视频2.0-参考视频-720-token

POST /v1/videos

```json
{
  "model": "全能视频2.0-参考视频-720-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.0-参考视频-720-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
JSON
```

### 全能视频2.5-参考视频-720-token

POST /v1/videos

```json
{
  "model": "全能视频2.5-参考视频-720-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-参考视频-720-token",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "seconds": 5,
  "ratio": "16:9"
}
JSON
```

## 全能 fast / MiniMax H3：固定时长格式

### `全能-fast-10s`

- 时长（秒）: 10 / 15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxVideoSeconds": 15,
  "maxAudioSeconds": 15
}
```

### `全能-fast-15s`

- 时长（秒）: 10 / 15
- 分辨率: 720p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 15,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxVideoSeconds": 15,
  "maxAudioSeconds": 15
}
```

### `Minimax-H3-10s`

- 时长（秒）: 10 / 15
- 分辨率: 768p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 12,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxVideoSeconds": 15,
  "maxAudioSeconds": 15,
  "maxPromptCharacters": 7000
}
```

### `Minimax-H3-15s`

- 时长（秒）: 10 / 15
- 分辨率: 768p
- 画面比例: 16:9, 9:16, 1:1, 4:3, 3:4, 21:9, 3:2, 2:3
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 9,
  "maxVideos": 3,
  "maxAudios": 3,
  "maxTotal": 12,
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxVideoSeconds": 15,
  "maxAudioSeconds": 15,
  "maxPromptCharacters": 7000
}
```

- `aspect_ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `images` (string[]; 按模式填写): 图片 URL 数组，最多 9 张。H3 首帧模式仅放 1 张图并省略其他素材。
- `metadata.video_urls` (string[]; 按模式填写): 最多 3 个视频 URL，嵌套在 metadata 对象内。
- `metadata.audio_urls` (string[]; 按模式填写): 最多 3 个音频 URL，嵌套在 metadata 对象内。

model 的 -10s / -15s 决定输出秒数。请求不额外发送 duration、seconds、resolution、size 或 generate_audio。全能 fast 输出 720p；本组 H3 输出 768p，不能套用旧版 1440P 参数。

H3 提示词最多 7,000 个 Unicode 字符；软件建议文字内容控制在约 2,500 字以内。参考素材总数最多 12，不能只检查单类上限。

H3 提示词使用 @图片1、@视频1、@音频1，对应各数组从 1 开始的顺序。全能-fast-10s / 全能-fast-15s 是公网请求 ID，不要填写软件内部的 sd2.0-933-720p-fast-x10s / x15s。

### 示例：H3 10 秒多素材参考（fast 可复用字段结构）

POST /v1/videos

```json
{
  "model": "Minimax-H3-10s",
  "prompt": "@图片1 moves following @视频1, with the rhythm of @音频1.",
  "aspect_ratio": "16:9",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "metadata": {
    "video_urls": [
      "https://your-storage.example.com/motion.mp4"
    ],
    "audio_urls": [
      "https://your-storage.example.com/sound.mp3"
    ]
  }
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-10s",
  "prompt": "@图片1 moves following @视频1, with the rhythm of @音频1.",
  "aspect_ratio": "16:9",
  "images": [
    "https://your-storage.example.com/reference.jpg"
  ],
  "metadata": {
    "video_urls": [
      "https://your-storage.example.com/motion.mp4"
    ],
    "audio_urls": [
      "https://your-storage.example.com/sound.mp3"
    ]
  }
}
JSON
```

### 全能-fast-10s

POST /v1/videos

```json
{
  "model": "全能-fast-10s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能-fast-10s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
JSON
```

### 全能-fast-15s

POST /v1/videos

```json
{
  "model": "全能-fast-15s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能-fast-15s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
JSON
```

### Minimax-H3-15s

POST /v1/videos

```json
{
  "model": "Minimax-H3-15s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "Minimax-H3-15s",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "aspect_ratio": "16:9"
}
JSON
```

## Grok 单图预览：必需一张参考图

### `ok-video-1.5-preview`

- 时长（秒）: 10 / 15
- 分辨率: 720p
- 画面比例: 16:9, 9:16
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 1,
  "maxVideos": 0,
  "maxAudios": 0,
  "maxTotal": 1,
  "inputModes": [
    "reference"
  ]
}
```

- `seconds` (string; 示例必填): 字符串 "10" 或 "15"，与软件实际请求一致。
- `size` (string; 示例必填): 横屏 1280x720；竖屏 720x1280。不额外发送 resolution。
- `input_reference / image_url` (string; 示例必填): 两个兼容字段填同一张图片 URL；照示例同时填写。

不要把多张参考图、messages 或 content 结构套到本模型；软件此路径实际只发送一张图片。

### 示例：Grok 单图转视频

POST /v1/videos

```json
{
  "model": "ok-video-1.5-preview",
  "prompt": "Animate this scene with a slow camera push-in.",
  "seconds": "10",
  "size": "1280x720",
  "input_reference": "https://your-storage.example.com/reference.jpg",
  "image_url": "https://your-storage.example.com/reference.jpg"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "ok-video-1.5-preview",
  "prompt": "Animate this scene with a slow camera push-in.",
  "seconds": "10",
  "size": "1280x720",
  "input_reference": "https://your-storage.example.com/reference.jpg",
  "image_url": "https://your-storage.example.com/reference.jpg"
}
JSON
```

## Grok Imagine：文生 / 首帧 / 多图参考

### `ok-imagine-video`

- 时长（秒）: 10 / 16 / 20
- 分辨率: 480p / 720p
- 画面比例: 16:9, 9:16, 1:1
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "maxImages": 7,
  "maxVideos": 0,
  "maxAudios": 0,
  "maxTotal": 7,
  "inputModes": [
    "textToVideo",
    "reference",
    "firstFrame"
  ]
}
```

- `duration / seconds` (string; 示例必填): 两个字段同时填写相同字符串："10" / "16" / "20"。
- `aspect_ratio / ratio` (string; 示例必填): 两个字段同时填写相同比例：16:9 / 9:16 / 1:1。
- `size` (string; 示例必填): 按比例填写：16:9 → 1280x720；9:16 → 720x1280；1:1 → 1024x1024。这是兼容尺寸字段，清晰度另由 resolution 决定。
- `resolution_name / resolution` (string; 示例必填): resolution_name 与 resolution 必须相同：480p 或 720p。
- `stream` (boolean; 示例必填): 固定 false。此请求创建异步视频任务，不使用 SSE 流式读取。
- `image_url` (string; 按模式填写): 仅首帧模式使用：填写唯一首帧 URL，并在 messages 中放同一张图片。参考模式不填此字段。
- `messages` (object[]; 按模式填写): 首帧/参考时为 [{role:"user",content:[{type:"text",text:prompt},{type:"image_url",image_url:{url:"https://..."}}, ...]}]；纯文本时省略。

此处保留软件实际发送的成对兼容字段，成对值必须一致。虽然包含 messages，提交路径仍是 /v1/videos。要把参考示例改为首帧模式，只保留一张图，并加 image_url 指向同一 URL；不要额外加 input_mode。

### 示例：纯文本生成

POST /v1/videos

```json
{
  "model": "ok-imagine-video",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "stream": false,
  "duration": "10",
  "seconds": "10",
  "aspect_ratio": "16:9",
  "ratio": "16:9",
  "size": "1280x720",
  "resolution_name": "720p",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "ok-imagine-video",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "stream": false,
  "duration": "10",
  "seconds": "10",
  "aspect_ratio": "16:9",
  "ratio": "16:9",
  "size": "1280x720",
  "resolution_name": "720p",
  "resolution": "720p"
}
JSON
```

### 示例：Grok 多图参考

POST /v1/videos

```json
{
  "model": "ok-imagine-video",
  "prompt": "The same character walks through the scene.",
  "stream": false,
  "duration": "10",
  "seconds": "10",
  "aspect_ratio": "16:9",
  "ratio": "16:9",
  "size": "1280x720",
  "resolution_name": "720p",
  "resolution": "720p",
  "messages": [
    {
      "role": "user",
      "content": [
        {
          "type": "text",
          "text": "The same character walks through the scene."
        },
        {
          "type": "image_url",
          "image_url": {
            "url": "https://your-storage.example.com/reference.jpg"
          }
        },
        {
          "type": "image_url",
          "image_url": {
            "url": "https://your-storage.example.com/scene.jpg"
          }
        }
      ]
    }
  ]
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "ok-imagine-video",
  "prompt": "The same character walks through the scene.",
  "stream": false,
  "duration": "10",
  "seconds": "10",
  "aspect_ratio": "16:9",
  "ratio": "16:9",
  "size": "1280x720",
  "resolution_name": "720p",
  "resolution": "720p",
  "messages": [
    {
      "role": "user",
      "content": [
        {
          "type": "text",
          "text": "The same character walks through the scene."
        },
        {
          "type": "image_url",
          "image_url": {
            "url": "https://your-storage.example.com/reference.jpg"
          }
        },
        {
          "type": "image_url",
          "image_url": {
            "url": "https://your-storage.example.com/scene.jpg"
          }
        }
      ]
    }
  ]
}
JSON
```

## Kling Video v4

### `灵动视频-video-v4`

- 时长（秒）: 3–30
- 分辨率: 720p / 1080p
- 画面比例: 16:9, 9:16, 1:1, 21:9
- 同时检查各类素材数量与总数上限。上限为 0 表示不支持该素材类型。
```json
{
  "inputModes": [
    "textToVideo",
    "reference"
  ],
  "maxImages": 10,
  "maxVideos": 5,
  "maxAudios": 3,
  "maxTotal": 15,
  "maxPromptCharacters": 8000,
  "maxVideoSeconds": 30,
  "maxTotalVideoSeconds": 30,
  "maxAudioSeconds": 30,
  "audioRequiresVisual": false
}
```

- `duration` (integer; 示例必填): 输出时长，整数秒；必须在所选模型行的范围内。
- `ratio` (string; 示例必填): 从模型行列出的比例中选择，示例显式使用 16:9。
- `resolution` (string; 示例必填): 使用所选模型列出的分辨率。
- `images / videos / audios` (string[]; 按模式填写): 分别为图片、视频、音频 URL 数组；无该类素材就省略字段。903 模型必须省略 videos。

约束中的时长单位均为秒。若有限制，还需检查参考素材总时长以及参考视频与输出的合计时长。

### 灵动视频-video-v4

POST /v1/videos

```json
{
  "model": "灵动视频-video-v4",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 10,
  "ratio": "16:9",
  "resolution": "720p"
}
```

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "灵动视频-video-v4",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 10,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON
```

## 响应示意（字段可能因通道增加）

提交成功：保存公开任务 ID

```json
{
  "id": "task_example",
  "object": "video",
  "status": "queued"
}
```

生成完成：可以下载内容

```json
{
  "id": "task_example",
  "object": "video",
  "status": "completed",
  "progress": 100
}
```

生成失败：展示错误并停止轮询

```json
{
  "id": "task_example",
  "object": "video",
  "status": "failed",
  "error": {
    "code": "generation_failed",
    "message": "Generation failed"
  }
}
```

## 完整流程：提交一次 → 轮询 → 下载

### curl

```bash
curl --fail-with-body "https://www.oopii.cc/v1/videos" \
  -H "Authorization: Bearer $NEW_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<'JSON'
{
  "model": "全能视频2.5-301010-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
JSON

# Set TASK_ID to the public id from the create response.
TASK_ID='task_replace_me'
curl --fail-with-body "https://www.oopii.cc/v1/videos/""$TASK_ID" \
  -H "Authorization: Bearer $NEW_API_KEY"

# Only after a successful terminal status:
curl --fail-with-body "https://www.oopii.cc/v1/videos/""$TASK_ID/content" \
  -H "Authorization: Bearer $NEW_API_KEY" --output result.mp4
```

### python

```python
import json
import os
import time
from pathlib import Path
from urllib.parse import quote
import requests

base_url = "https://www.oopii.cc"
headers = {"Authorization": f"Bearer {os.environ['NEW_API_KEY']}"}
payload = json.loads("{\"model\":\"全能视频2.5-301010-T\",\"prompt\":\"A cinematic shot of a mountain ridge at sunrise.\",\"duration\":5,\"ratio\":\"16:9\",\"resolution\":\"720p\"}")
# Submit exactly once. Replace payload with a recipe from your model group.
created = requests.post(f"{base_url}/v1/videos", headers=headers, json=payload, timeout=180)
created.raise_for_status()
body = created.json()
task_id = body.get("id") or body.get("task_id")
if not isinstance(task_id, str) or not task_id:
    raise RuntimeError(f"Missing public task ID: {body}")
Path("video-task.json").write_text(json.dumps({"id": task_id, "base_url": base_url}), encoding="utf-8")
print("Saved task ID:", task_id)
task_url = f"{base_url}/v1/videos/{quote(task_id, safe='')}"
deadline = time.monotonic() + 1200
while time.monotonic() < deadline:
    response = requests.get(task_url, headers=headers, timeout=60)
    response.raise_for_status()
    task = response.json()
    status = str(task.get("status", "")).lower()
    if status in {"completed", "succeeded", "success", "done"}:
        with requests.get(f"{task_url}/content", headers=headers, timeout=300, stream=True) as content:
            content.raise_for_status()
            with open("result.mp4", "wb") as output:
                for chunk in content.iter_content(chunk_size=1024 * 1024):
                    output.write(chunk)
        break
    if status in {"failed", "failure", "error", "cancelled", "canceled", "expired"}:
        raise RuntimeError(f"Task {task_id} failed: {task}")
    time.sleep(5)
else:
    raise TimeoutError(f"Polling timed out. Resume GET for {task_id}; do not submit again.")
```

### javascript

```javascript
import { writeFile } from 'node:fs/promises'

const baseURL = "https://www.oopii.cc"
const headers = { Authorization: `Bearer ${process.env.NEW_API_KEY}` }
const payload = {
  "model": "全能视频2.5-301010-T",
  "prompt": "A cinematic shot of a mountain ridge at sunrise.",
  "duration": 5,
  "ratio": "16:9",
  "resolution": "720p"
}
// Submit exactly once. Replace payload with a recipe from your model group.
const created = await fetch(`${baseURL}/v1/videos`, {
  method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' },
  body: JSON.stringify(payload), signal: AbortSignal.timeout(180000),
})
if (!created.ok) throw new Error(await created.text())
const body = await created.json()
const taskId = body.id ?? body.task_id
if (typeof taskId !== 'string' || !taskId) throw new Error('Missing public task ID')
await writeFile('video-task.json', JSON.stringify({ id: taskId, baseURL }))
console.log('Saved task ID:', taskId)
const taskURL = `${baseURL}/v1/videos/${encodeURIComponent(taskId)}`
const deadline = Date.now() + 20 * 60 * 1000
let completed = false
while (Date.now() < deadline) {
  const response = await fetch(taskURL, { headers, signal: AbortSignal.timeout(60000) })
  if (!response.ok) throw new Error(await response.text())
  const task = await response.json()
  const status = String(task.status ?? '').toLowerCase()
  if (['completed', 'succeeded', 'success', 'done'].includes(status)) {
    const content = await fetch(`${taskURL}/content`, { headers, signal: AbortSignal.timeout(300000) })
    if (!content.ok) throw new Error(await content.text())
    await writeFile('result.mp4', Buffer.from(await content.arrayBuffer()))
    completed = true
    break
  }
  if (['failed', 'failure', 'error', 'cancelled', 'canceled', 'expired'].includes(status)) {
    throw new Error(`Task ${taskId} failed: ${JSON.stringify(task)}`)
  }
  await new Promise((resolve) => setTimeout(resolve, 5000))
}
if (!completed) throw new Error(`Polling timed out. Resume GET for ${taskId}; do not submit again.`)
```

## 待确认的模型映射
以下画布别名的公开 API 映射仍需确认，请勿直接按名称推断可用的 model ID。
- 全能视频2.5-301010-c1
- 全能视频2.5-30010-T

## 历史模型与迁移

当前软件目录已隐藏 hj-2.0-fast-480p、hj-2.0-fast-720p、hj-2.0-480p、hj-2.0-720p、hj-2.0-1080p、minimax-h3-multi，本文不把它们列为新接入推荐。旧文档中的 MiniMax-H3、MiniMax-H3-C、OK-video 也不要直接当作当前节点模型 ID。H3 新接入使用 Minimax-H3-10s / Minimax-H3-15s（注意大小写）；旧 ID 能否调用以账号实际模型列表和通道配置为准。
