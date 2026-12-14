# 前端开发规范

适用于 `web/`，下文路径与命令以该目录为准。同时遵循[根规则](../AGENTS.md)，涉及认证、计费或数据库行为时先读相应专项规则。默认首页及 `src/styles/home.css` 还须遵循[首页设计基准](src/features/home/AGENTS.md)。

## 开发与验收

依赖和脚本以 [package.json](package.json) 为准。使用 Bun、React 19、TypeScript、Rsbuild、TanStack、Zustand、Base UI 与 Tailwind CSS。用 `bun install` 安装依赖，`bun run dev` 启动开发服务。开发代理默认指向 `http://localhost:3000`，更换目标前核对 [rsbuild.config.ts](rsbuild.config.ts) 和 `VITE_REACT_APP_SERVER_URL`。

| 改动范围 | 必须验证 |
| --- | --- |
| 功能、缺陷或行为变化 | 同步更新测试。修复缺陷先用稳定失败用例复现，再改代码，重跑并确认转绿。用 `bun run test <测试路径>` 至少跑受影响文件，按影响范围扩大到 `bun run test`。 |
| TypeScript 或 TSX | 每次改动后运行 `bun run typecheck`（`bun check -b`），修复类型错误至通过。 |
| 前端代码 | 对涉及文件执行 lint，可用 `bun run lint` 覆盖全项目。涉及文件的 error 必须清零，warning 按风险处理。 |
| 布局、交互或可访问性 | 补行为回归测试。能运行界面时，在对应视口操作改动路径，检查相关语言、键盘、焦点与异常状态，区分浏览器实测和模拟结果。 |
| 发布前 | 执行类型检查、`bun run lint`、`bun run format:check`、相关测试和 `bun run build`，检查产物体积及公开环境变量。`bun run format` 会写文件。 |

只报告本次实际验证结果。遇到既有失败，核对基线，在范围内解决并重跑，未通过的检查列明原因。提交信息说明变更与原因，语言统一。审查质量、性能和安全。重大功能或规范变化同步维护相关文档及规则，遵守根目录文档限制。

## UI 先检索再复用

1. 新增或修改 UI 前，通读项目 [shadcn-ui 技能](../.agents/skills/shadcn-ui/SKILL.md)。用 `rg --files` 和 `rg` 按行为检索 `src/components/`、相关 `src/features/`，通用交互还要查 `src/hooks/`。读候选实现、props 和实际调用处，不能只搜组件名或查外部 registry。
2. 先用共享业务封装，依次评估现有参数、插槽、组合与兼容扩展，再用 `src/components/ui/` 的基础组件组合。已有封装覆盖的控件不得手写或绕过封装直接调用底层库。布局语义元素、隐藏字段及有明确能力缺口的特殊控件可使用原生元素。
3. feature 组件承载业务数据、权限和事件。扩展共享组件须保持原有调用行为，避免混入单页逻辑。项目内确有缺口才评估已安装依赖、维护良好的库或自建实现。
4. 交付前审查新增组件、基础控件导入和手写交互。发现重复就在本次范围内改为复用。保留新实现时在变更说明或 PR 写出候选路径、缺少的能力及不能组合或兼容扩展的原因。文案、图标、尺寸、颜色及所在页面差异都不足以支持重复实现。

| 需要的行为 | 优先检查 |
| --- | --- |
| 弹窗布局、确认或删除 | `@/components/dialog`、`@/components/confirm-dialog`（`ConfirmDialog`） |
| 复制 | `@/components/copy-button`（`CopyButton`）、`@/hooks/use-copy-to-clipboard` |
| 空、加载、错误 | `@/components/empty-state`、`@/components/loading-state`、`@/components/error-state` |
| 表格、分页、工具栏、列表 | 先读 [data-table README](src/components/data-table/README.md) 及公开导出 |
| 按钮、输入、选择、提示 | `@/components/ui/`、[components.json](components.json) 及本地实现 |

## 文案、数字和语言切换

- 改动用户文案、翻译或静态键前先读 [i18n-translate 技能](../.agents/skills/i18n-translate/SKILL.md)。`src/i18n/locales/*.json` 的 `translation` 下使用扁平英文原文键。新增时不要创建层级键，也不要顺带重命名既有键。按技能模板用 `add-missing-keys.mjs` 写入七种语言（`en`、`zh`、`zh-TW`、`fr`、`ru`、`ja`、`vi`），再执行 `bun run i18n:sync` 并核对差异。禁止手改语言包。保留插值变量和命名空间。
- 每个展示文案的 React 组件独立调用 `useTranslation()`，用 `t('English key')` 渲染。非响应式工具可从 `i18next` 导入 `t`。品牌和术语沿用约定译法。消息常量存键，展示时调用 `t()`。同一模块统一用 `labelKey` 或存键的 `label`。动态键登记在 `src/i18n/static-keys.ts`，或确保能被字面量扫描提取。
- 普通与紧凑数字优先用 `@/lib/format` 的 `formatNumber`、`formatCompactNumber`。金额、余额和额度用 `@/lib/currency` 或业务封装，保留单位、精度和换算。仅封装无法表达时直接使用 `Intl.NumberFormat`。
- [语言配置](src/i18n/config.ts) 使用 `zhCN`（回退）和 `zhTW`。渲染时用 `@/i18n/languages` 的 `toIntlLocale(i18n.resolvedLanguage || i18n.language)` 得到 locale。所有源自界面语言的值，包括别名和跨函数传参，传入 `Intl.*`、`toLocale*String` 或格式化函数前必须转换。禁止自建映射、在模块或初始 state 固定语言。明确采用环境默认值或固定协议标签的场景可直接用合法值。
- 不得禁用 `project/intl-locale`。改转换或数字格式化时覆盖七种界面语言和非法值降级，响应式组件还测切换。改 lint 规则时验证违规被拦截、合法调用通过。

## 数据、路由与错误

- 用 `@/lib/http-client` 的 `api` 实例，保留 `withCredentials`、默认 GET 去重、认证刷新和重试机制。特殊请求按现有配置关闭去重。一次性授权禁止重放。
- React Query 读取用 `useQuery` 和唯一分层 `queryKey`，写入用 `useMutation`，成功时用 `invalidateQueries` 更新相关缓存。保留响应契约，对 `success: false` 用 `requireServerSuccess` 或抛出 `createServerError` 并保留来源。直接调用同时处理业务失败和 Promise 拒绝，不能误报保存成功。
- 由 `createAppQueryClient` 在最终失败时调用 `handleServerError(error, fallbackMessage?)`。普通拦截器、重试中及主动取消时不弹 Toast。Mutation 自定义 `onError` 自行负责提示或字段错误，`meta.errorToast: false` 关闭自动提示。沿同一 `cause` 只提示一次，独立失败分别提示。优先保留安全的具体原因，维持错误码和 `AuthOperationError` 的屏蔽，不记录完整 Axios 错误对象。
- React Hook Form 配合 Zod 和 `@hookform/resolvers/zod`。在功能模块 `lib/` 定义 schema，用 `z.infer` 导出类型。`onSubmit` 展示加载和错误，`form.setError` 将错误映射到字段下方，成功后按场景重置或关闭。
- `src/routes/` 用 `createFileRoute`，用 Zod 和 `validateSearch` 校验搜索参数。`beforeLoad` 处理认证和重定向，布局路由用 `_authenticated`、`<Outlet />`，导航用 `Link` 或 `useNavigate`，路由错误由 `errorComponent` 展示并保留安全诊断信息。
- `src/stores/` 按职责用 Zustand `create` 定义带类型的状态与动作，通过选择器订阅。仅在 store 内持久化和恢复必要的非敏感本地状态。路由与服务端均校验权限和输入，敏感操作二次确认。遵循后端 CSRF 要求，保留 React 转义，慎用 `dangerouslySetInnerHTML`。`.env` 中的 `VITE_` 配置可能公开，禁止放密钥。

## 组件与样式

- 功能放 `src/features/<feature>/`，按需设 `components/`、`lib/`、`hooks/`、`api.ts`、`types.ts`、`constants.ts`。通用组件放 `src/components/`，通用工具和类型放 `src/lib/`。组件文件默认用 PascalCase，已有 kebab-case 目录沿用现有命名，工具用 kebab-case，类型用 PascalCase 和 `export type`。生成文件遵循工具约定。
- 函数组件与 Hooks 各尽其责。显式标注参数、返回值和 props 类型，仅类型导入用 `import type`。优先具体类型或 `unknown`，避免 `any`。非必要不解构，优先 `props.xxx`。禁止嵌套三元表达式，复杂分支用提前返回。单文件超过约 200 行评估拆分。
- 用 Tailwind 和 `cn()`，静态样式避免内联。移动优先，使用断点、CSS 变量、`dark:` 和 `src/styles/`。语义化布局，输入关联 label，保持键盘操作和焦点顺序，重要信息提供文本等价，装饰图标用 `aria-hidden="true"`，按需使用 ARIA。满足 WCAG 2.1 AA，正文对比度至少 4.5:1。
- 避免无效订阅和渲染中反复创建不必要的对象，按需用 `useMemo`、`useCallback`、`React.memo`。路由或重模块按需加载，大列表考虑虚拟滚动，图片选择合适的格式、尺寸、压缩和懒加载。
- 新依赖先评估维护、体积和许可。用 `bun add` 或 `bun add -d` 区分生产与开发，遵循项目版本范围并维护安全更新。

## 回归测试

- Vitest 测纯逻辑，React Testing Library 测用户行为。模块测试放本模块 `__tests__/`，按职责命名 `*.test.ts` 或 `*.test.tsx`。每个用例写清条件与预期，准备、操作和断言围绕同一行为。优先标准查询和断言，仅为可复用业务约束抽取辅助函数。
- 覆盖成功路径及相关边界，如空数据、单项、多项、超长文本、无效输入、禁用、加载、异步失败和降级。布局改动验证尺寸、排列、溢出、滚动目标和响应式行为，避免依赖像素误差、DOM 层级和完整 class 快照。
- 从用户视角点击、输入、按键和移动焦点。断言可见结果、回调、可访问名称和相应的 `aria-expanded`、`aria-selected`、`aria-disabled`、`aria-invalid` 状态。优先用角色、label 或翻译键语义定位。翻译属于契约时验证切换与回退。
- 最小显式 fixture，每例独立初始化并清理缓存、全局状态、localStorage、mock 和计时器。仅模拟网络、时间、随机、存储或浏览器等不可控边界。等待明确状态或 Promise，禁用固定等待、耗时比较和随机输入。不得模拟被测模块、复制生产逻辑算预期或断言内部状态。
- 快照只用于稳定且易审查的输出。合并重复测试时保留真实契约。关键流程补集成与 E2E，核心功能覆盖率目标 80% 以上，禁止用仅渲染、仅日志或无行为断言的用例凑数。
