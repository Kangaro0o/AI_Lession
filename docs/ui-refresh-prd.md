# 《光源》课堂前端 Liquid Glass 视觉与结构重构 PRD

> 结论先行：把 web/ 下三个用户页面（teacher.html / student.html / cast.html）及其主样式改成 liquidglass.onemorethink.dev 的视觉语言（近黑底、极光色晕、磨砂玻璃面板、亮边、胶囊控件），同时重排结构：教师顶栏改悬浮玻璃命令栏、页签改分段控件、组号条改浮动 dock、内容区用玻璃容器包住课件。**所有 JS 绑定的钩子原样保留，行为零变化；只动 HTML 结构与 CSS，JS 仅在结构必需处做最小同步改动。** 课件 iframe 内部不在范围内。全暗色单主题，不做亮色，不引任何外部资源。

参考基准：https://liquidglass.onemorethink.dev（/、/docs/card、/docs/button；截图 /tmp/lgshots/*.png）。要点：近黑背景 + 极细网格线、磨砂半透明玻璃卡片、顶部 1px 亮边高光、16–24px 大圆角、胶囊按钮、Geist 风格无衬线大标题、克制动效。

## 1. 范围与优先级

| 页面/界面 | 范围 | 优先级 |
|---|---|---|
| 教师首页（home-page：hero、开始上课、扫码入口） | 在 | P1 |
| 教师上课界面（顶栏+页签、内容区四课件区、空态、加载态、作答横幅、组号条、全部退回、批注浮层） | 在 | **P0** |
| 组号弹层 group-pop、下课弹窗 finishDlg、截图查看 shot-view、saves-bar、toast | 在 | P1 |
| 投屏层 cast-layer（guide 引导 + live 实况） | 在 | P1 |
| 学生端 student.html（顶栏、任务卡、暂停遮罩、选组号遮罩 waitMask、断线条） | 在 | **P0** |
| 手机投屏页 cast.html | 在 | P1 |
| diag.html、task1-mock.html 内部诊断页 | 不在 | P2（本次不做） |
| 课件 iframe 内部（assets/task1/3/4.html、earth.html） | **不在** | — |

改动的文件：web/assets/style.css（重写为主样式体系）、web/teacher.html、web/student.html、web/cast.html（结构与内嵌样式）。不改 Go 后端、不改接口、不改 teacher.js / student.js 的逻辑（仅在钩子选择器命中的结构必须保留前提下，允许随结构做等价的最小调整）。

## 2. 结构重构要求（产品要求，不含实现）

- F-1（P0）教师顶栏 → 悬浮玻璃命令栏：品牌「光源」、连接状态（#live）、二维码入口、下课按钮收进一条悬浮于内容之上的玻璃命令栏；七个页签（首页/寻光/辨光/造光/溯光/投屏/暂停任务）合并为该栏内的玻璃分段控件，当前页签以高亮胶囊可辨识；「下课」为红色胶囊，「暂停任务」沿用现有接受/恢复两态文案与行为。
- F-2（P0）底部组号 → 浮动玻璃 dock：15 个组号芯片排入底部悬浮玻璃 dock，胶囊造型、可点；「全部退回重选」（#kickAllBtn）并入 dock 右端，仍为独立按钮。
- F-3（P0）内容区玻璃容器：四个课件区（含标题行、iframe、加载态、作答横幅 ans-banner）各自包进玻璃容器；空态 t-empty 也改为玻璃面板。iframe 本身保持整块可用区域，容器边距不得吃掉课件可操作面积（1080p 下课件区净高不低于改前 90%）。
- F-4（P1）教师首页：hero 图 + 「开始上课」改为主玻璃胶囊按钮；「扫码进入」与书本信息改玻璃胶囊/玻璃条；整页近黑底加极光色晕。
- F-5（P1）弹层与浮层玻璃化：group-pop、finishDlg（下课四输入框）、shot-view、saves-bar、批注按钮/工具条、toast 统一为玻璃面板/胶囊；批注浮动按钮保持可拖动。
- F-6（P0）学生端：顶栏精简为一条玻璃条（品牌 + 只读任务指示 + 组号选择）；任务卡玻璃容器包住 iframe 与提交行；waitMask 选组号改玻璃面板（15 格仍一屏放下）；暂停遮罩、断线条 net-bar 玻璃化。
- F-7（P1）投屏层：cast-guide 改玻璃引导面板（二维码、步骤、照片墙照常）；cast-live 保持整屏画面，状态条/工具按钮改玻璃胶囊悬浮。
- F-8（P1）手机投屏页 cast.html：暗底玻璃卡片化，按钮胶囊化。

## 3. 视觉方向与课堂可读性底线

- 底色近黑（参考站 #0A0A0A 级别），页面加 1–2 处低饱和极光色晕（蓝/青/紫径向渐变）与极细网格线。
- 玻璃层级：磨砂半透明面板（backdrop 模糊 + 半透明填充）分两层——顶层命令栏/dock/弹层更亮更实，内容容器更透；面板顶边 1px 亮边高光。
- 大圆角 16–24px，按钮一律胶囊；主按钮高对比实底（开始上课/提交任务/保存并下课），危险操作红胶囊。
- 字体不引外部资源：用系统无衬线栈近似 Geist；标题大而克制，正文常规字重。
- 动效克制：仅透明度/位移/模糊 150–250ms 过渡，hover/按压反馈，尊重 prefers-reduced-motion；禁止循环动画（去掉现有 heroGlow 常亮呼吸）。
- 可读性底线（投屏距离 ≥3m）：正文 ≥18px、容器标题 ≥22px；玻璃面板上文字对比度 ≥4.5:1（大标题 ≥3:1）；学生端与手机端触控目标 ≥44×44px；投屏层 live 状态下画面整屏铺满、状态条不遮画面主体。
- 明暗主题：仅暗色，不跟随系统（假设，见 §7）。

## 4. 功能保留清单（重构时必须原样保留）

- 全部 ID 与 data-* 钩子。教师端 JS 绑定（querySelector）：#homePage 内 #homeQrBtn/#startLessonBtn、#qrLayer/#qrBig、#live、#studentUrl、#headQrBtn、#finishBtn、#homeBtn、#introBtn、.t-tab[data-view]、#acceptBtn、#castBtn、#castLayer/#castGuide/#castClose/#castHint/#castQr/#castQrCap/#castCount/#castAddr/#castHttps/#castGrid/#castEmpty、#castLive/#castLiveImg/#castStatus/#castStatusTxt/#castLiveTip/#castNotConn/#castNotConnSub/#castRotate/#castBack、#tEmpty、#secIntro/#stageIntro/#loadIntro、#sec1/#stage1/#load1/#ansBanner1/#ansTxt1、#sec3/#stage3/#load3/#ansBanner3/#ansTxt3、#sec4/#stage4/#load4/#ansBanner4/#ansTxt4、.ans-back[data-back]、#cnt1、#groupBar、#kickAllBtn、#annotBtn/#annotTools/#annotCanvas、[data-annot]、#groupPop/#groupPopTitle/#groupPopBody/#groupPopClose、#finishDlg/#finSchool/#finClass/#finTeacher/#finDir/#finishSave/#finishTip、[data-dlg-close]、#savesBar、#shotView/#shotViewImg/#shotViewClose、#toast、#homeGroups。
- 学生端：#taskTabs/.tab[data-tab]、#groupSel、#waitMask/#waitIco/#waitTitle/#waitSub/#pickGrid/#pickTip、.task 各节与 #stageBox*/#stage*/#pause*、button[data-act=submit|save]、#hint1/#hint3/#hint4、#stuAnnot、#netBar、#toast。
- 行为：实时状态轮询显示、二维码（首页/顶栏/放大层/投屏引导）、页签切换与 view 同步、暂停任务两态、投屏引导↔实况切换与 Esc 退出、旋转/返回、手机照片墙（最近 3 张）、组号点击弹层与多选截图、全部退回重选、批注画/擦/撤/清与可拖动、下课四字段导出与保存提示、学生端提交/保存一次、已提交锁定（不可再画）、断线自动重连提示条出现与消失、toast。

## 5. 验收标准

- AC-1（F-1/F-2/F-3，视觉一致性）1920×1080 教师上课截图：顶栏为悬浮玻璃命令栏、页签为分段控件、组号为底部浮动 dock、课件区为玻璃容器；全部呈磨砂玻璃 + 亮边 + 胶囊，底色近黑，无旧蓝灰实底色块残留。
- AC-2（可读性）同一截图抽查 5 处正文（页签、组号芯片、容器标题、状态文字、弹层文字）与面板对比度 ≥4.5:1；正文 ≥18px。
- AC-3（F-1，结构+功能）依次点击七个分段页签：对应视图切换、空态出现、当前项高亮变化，均与改前一致（对照改前截图）。
- AC-4（F-2，功能）点击任意组号芯片，作答弹层照常打开且内容正确；点「全部退回重选」，学生端回到选组状态。
- AC-5（钩子保留）对 teacher.html/student.html/cast.html 运行 §4 清单核对脚本/人工比对：钩子数量与名称改前改后完全一致，student.js 的 .tab/.task/[data-act] 命中数不变。
- AC-6（F-7，功能）教师点「投屏」：玻璃引导面板显示二维码、步骤与照片墙；模拟手机连接后整屏出画面，Esc 退出、旋转、返回、断连提示均可用。
- AC-7（F-5，功能）下课弹窗四输入框可输入、「保存并下课」成功提示照旧、「返回」可关；saves-bar 与 shot-view 玻璃化且开关正常。
- AC-8（F-5，功能）批注：浮动按钮可拖动，画笔/擦除/撤回/清除/关闭四区绘制结果与改前一致。
- AC-9（F-6，响应式）1024×768 学生端截图：顶栏玻璃条一行放下（组号选择可见）、任务卡完整、无横向滚动；「提交任务」后按钮变绿禁用、课件锁定，行为照旧。
- AC-10（F-6，功能）学生端首屏玻璃选组面板显示 15 格，一屏放下；选后出现等待文案；重复组号提示照旧。
- AC-11（F-8，响应式）390×844 下 cast.html 无横向溢出，主按钮触控 ≥44px；暂停遮罩玻璃化且出现时 iframe 不可操作（F-6）。
- AC-12（F-6，功能）断开网络后 net-bar 玻璃样式提示条出现，恢复后自动消失，时序与改前一致。
- AC-13（动效克制）改后全站无循环动画；页面过渡 ≤250ms（录屏或代码检查确认）。

## 6. 非目标、风险

非目标：不改课件 iframe 内部、不改后端/接口、不做亮色主题、不做诊断页、不引外部字体/CDN/框架依赖（无 React/WebGL）、不新增功能。

风险：① teacher.js/student.js 用 querySelector 绑定，重排 HTML 时必须保持选择器命中（结构改动的唯一硬约束）；② teacher.html 内嵌样式含与旧顶栏高度耦合的定位（cast-layer top:104px、saves-bar 等），顶栏改悬浮后需同步；③ 学生端旧注释「style.css 不许改」约束随本次全局重构解除，需在实现时整体替换而非增补；④ 离线无法内置 Geist，只能系统字体近似，标题观感与参考站存在已知差异。

## 7. 假设与待用户决定

- 假设 A：仅暗色单主题（课堂大屏固定暗环境，参考站的亮色主题不适用）——如需亮色请指出。
- 假设 B：诊断页（diag.html、task1-mock.html）本次不做。
- 待用户决定：无。
