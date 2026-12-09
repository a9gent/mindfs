# MindFS v0.6.0

## 优化和修复
- 修复 Windows 上文件操作死锁问题
- 修复 codex 普通模式下的 ask user 卡片没有弹出
- 优化打开页面后的 ws 链接速度
- 在线播放视频文件
- 优化 codex toolcall 展示
- antigravity 使用原生 acp 替换原来的 adapter


# MindFS v0.5.9

## 优化和修复
- 修复大文本文件读取截断
- 修复 relay 链接偶发断开回到节点页
- 修复多 session 回复完成还在回复状态
- claude code 模型列表中补全供应商多余模型
- 修复 codex 会话释放后锁定问题
- 增加 直连/更随系统/自动 三种 relay 连接模式设置


# MindFS v0.5.8

## 新功能
- 配置导入导出
- 增加 antigravity, zcode, minimax code 支持

## 优化和修复
- 多项目会话列表增加平铺模式
- fork 时增加子会话/独立会话选项
- 删除会话增加确认弹框
- 修复大文件上传错误
- 修复会话列表分页错误


# MindFS v0.5.7

## 优化和修复
- 会话加载同步性能优化
- 记住最后使用的 agent
- 修复移动端在抽屉视图中编辑最后一条消息时的 ui 异常
- 可以通过包含 ?dir= 的 url 直接打开目录界面
- 可以通过启动参数 -title 设置标签页标题
- 移动端左右侧边栏可以手势滑动控制
- 会话菜单增加交接包
- 更丰富的蓝环动作
- 模型可以置顶，方便快速切换
- codex 切换供应商时添加 gpt 以外的模型


# MindFS v0.5.6

## 新功能
- 自定义蓝环手势
- 加入节点列表，方便多节点切换
- 从会话菜单发起定时任务
- 最后一条用户消息原地编辑

## 优化和修复
- 移动端可以选择显示哪些 agent 回复信息，减少换行空间占用
- 会话菜单中可以复制会话id，会话文件路径
- 修复 markdown 中删除线渲染错误
- 优化任务编排开启提示词
- 修复讯飞输入法输入英文兼容问题
- e2ee 配对码配对限速


# MindFS v0.5.5

## 优化和修复
- 修复开启 https 后 cli的访问错误
- 可以直接用 cli 给任务/会话发送消息
- 优化长会话渲染性能
- 修复子会话无法重命名
- 修复新版 codex 无法 fork 会话


# MindFS v0.5.4

## 优化和修复
- 修复开启 https 后 cli的访问错误
- 可以直接用 cli 给任务/会话发送消息
- 优化长会话渲染性能
- 修复子会话无法重命名
- 修复新版 codex 无法 fork 会话


# MindFS v0.5.3

## 优化和修复
- 修复 windows 上 agent 进程回收泄露
- 修复 刷新页面后 toolcall 行位置下移
- 恢复输入框中蓝环快捷操作，增加上滑快捷切换项目/会话
- 移除 agent 模型选择框中供应商分组
- 增加删除、重命名、移动文件操作


# MindFS v0.5.2

## 新功能
- 文本文件编辑
- 任务编排：通过 cli 进行 agent 无关的任务编排，依托任务看板，大需求拆分更顺手、直观。

## 优化和修复
- api 供应商一键同步：方便新增模型后一键同步到 agent
- 修复dsh 的 token 用量统计错误
- 修复 acp terminal 错误
- 修复访问 markdown 中项目外部文件链接访问错误
- 移除输入框中的蓝点，避免会话消息发送混乱
- mermaid可放大到全屏预览，手机上能放大缩小
- 会话 token 总用量（在agent 回复下方）


# MindFS v0.5.1

## 优化和修复
- 修复以+/-开头行的 git diff 渲染错误
- markdown 增加大纲
- 自定义发送快捷键
- 自定义字体大小
- 修复重连导致的ws状态不稳定
- 修复e2ee 模式下展开 toolcall 需要输入配对码


# MindFS v0.5.0

## 新功能
- 内存占用展示、手动释放会话内存
- 展示 token 用量，缓存命中率

## 优化和修复
- 优化 codex 配置切换，保留 model provider
- 默认视图（kanban/文件）使用最后选择切换的视图
- 修复git 提交信息输入回车时直接提交
- 添加git项目时自动忽略.mindfs目录
- 修复展开 toolcall 时总是输入配对码
- 增加关闭会话自动重命名选项
- 修复流式回复中 mermaid 语法错误


# MindFS v0.4.9

## 新功能
- 添加 CodeBuddy
- 开机自启（-autostart）

## 优化和修复
- 优化任务看板和会话列表加载速度
- 优化 toolcall 的展示标题
- 优化当前回复 stream 的断点同步
- #号唤起的快捷输入，可以添加、删除
- git 提交后关联文件变更行号继续显示


# MindFS v0.4.8

## 新功能
- 支持用户开机自启，并通过环境快照与 shell rc/profile 恢复 Agent 运行环境
- 空闲会话资源释放，可设置空闲时间，默认 72h
- 添加 dsh(deepseek harness)（需要通过竖点菜单安装依赖）
- 新项目的数据位置可以选择统一放在 ~/.mindfs 下

## 优化和修复
- 移除 claude 思考等级的白名单模型
- 优化抽屉会话ui/ux
- 修复切换普通会话/普通会话中文件修改后侧边栏关联文件未变动
- 修复 codex 会话导入时 toolcall 解析失败
- 修复 codex 周限遮挡排队消息
- 优化提示词注入，注入到 develop(codex)/system(claude) prompt
- 优化请求文件缺失时错误返回
- 优化 mermaid 含竖线(|)时的解析错误
- 侧边栏顶部刷新按钮可以更新当前 tab 下的数据
- 优化 claude 会话导入时的特殊字符处理


# MindFS v0.4.7

## 新功能
- 首次进入 onboarding 引导
- 自定义重命名模型
- 显示 codex 周限，重置时间，可用重置次数

## 优化和修复
- 优化会话加载速度
- 修复claude provider 切换
- 修复搜狗、讯飞输入法兼容问题
- 追加回复格式提示词
- 添加会话重命名确认按钮


# MindFS v0.4.6

## 新功能
- office，pdf 文件支持预览

## 优化和修复
- worktree 选择 ui 优化
- 修复任务开始后一直展示为排队中
- 优化Windows 上 -status 展示
- agent 选择框默认展开模型选择


# MindFS v0.4.5

## 新功能
- 会话置顶
- 新会话可创建 worktree

## 优化和修复
- 修复用户消息时间不准问题
- 回复内容拷贝：只拷贝最后轮次文本
- 优化回复 markdown 中的 diff 展示
- 修复 Windows claude 的命令弹窗
- 修复任务会话中不显示模型


# MindFS v0.4.4

## 优化和修复
- 删除项目目录后自动移除项目
- 命令模式只显示命令输出
- 移动端按钮点击去掉蓝底
- codex/claude 会话导入增加 toolcall
- 插件加载增加确认流程
- 配置切换时清理残留环境变量
- agent 配置切换中增加重启按钮
- 回复下面展示回复所用时长
- 优化 git diff 展示效果
- 修复 Window 下关闭终端导致 mindfs 被关闭
- 任务卡片显示是否开启 worktree
- 服务重启上下文窗口不丢失


# MindFS v0.4.3

## 优化和修复
- 修复启动时任务加载死锁问题
- 修复项目呼吸灯状态问题
- 修复英文无法切回中文问题


# MindFS v0.4.2

## 新功能
- 支持 grok build
- 国际化：支持英文

## 优化和修复
- 修复 plan 模式后执行/goal 仍在 plan 模式问题
- 修复一次出现多个 ask user 后标题未显示问题
- 并发排队任务可以立即执行
- 保持最后使用模型，无需刷新页面
- 修复codex 请求头Originator，和 cli 保持一致
- 内置bugfix、优化改进、新功能三个默认任务模版
- 文件上传进度展示
- 会话中可以通过上下按键选择历史输入


# MindFS v0.4.1

## 新功能
- 添加/切换 api 供应商
- 内置 token station，实时余额，一键配置生效

## 优化和修复
- 用户消息快速定位展示到当前位置消息
- 修复移动端展开文件夹后侧边栏收起问题
- 修复 relayer 节点错误误判
- relay 访问时浏览器标签页展示节点名
- 兼容还在使用老版本 acp 协议的 agent
- 展示完整的 execute toolcall 命令
- 修复多轮次的 /goal 执行错误
- 修复 claude code 任务状态错误，sub-session 消息丢失
- 修复新会话中侧边栏关联文件不自动展示问题
- 修复 codex 不展示隐藏模型问题


# MindFS v0.4.0

## 新功能
- 增加任务看板，可自定义任务阶段及每阶段提示词
- 侧边栏布局调整，增加 worktree 和关联文件
- 会话、任务、worktree关联展示，review 时更加清晰
- 增加 git diff 双栏视图
- 用户消息快速定位浮钮
- 服务启动可指定 webhook 通知脚本
- 增加两款配色主题

## 优化和修复
- 子会话默认折叠，展示数量角标
- 增加 git push/pull/commit 操作
- 过滤shell命令脏历史
- 修复ios触底回滚
- 多项目会话搜索
- 关联文件包含项目外文件，提交后 diff 仍然可用
- 优化 acp 会话加载速度
- 优化会话卡片展示
- claude 会话导入忽略 subagent


# MindFS v0.3.8

## 新功能
- 多项目会话列表（需要主动勾选）
- 左右测变化位置交换（需要主动勾选）
- codex 增加 /login，方便远程登录

## 优化和修复
- 修复同名项目移除在添加后 git 历史缺失问题
- 优化 web push 内容
- 会话列表中正在回复会话添加呼吸灯效果
- 子会话过多时折叠展示
- 优化codex /status 展示
- 修复 codex /compact 立刻返回问题
- 增加 codex skill 候选扫描目录
- 修复执行命令创建脏文件问题
- 修复切换会话时的额外提示音


# MindFS v0.3.7

## 新功能
- codex 支持 ask user，todolist, plan 卡片/toolcall
- cc 支持 subagent
- web push 通知（需要菜单中手动打开）
- 从历史消息 fork 新会话

## 优化和修复
- 修复 markdown 中本地文件无法预览
- 修复 e2ee 模式下无法下载文件
- acp 协议新版本适配，修复无法设置模型
- 修复 ask user 刷新页面后回答丢失
- 修复 cc 模型名称显示问题
- 修复无法添加 nas/网络盘 项目


# MindFS v0.3.6

## 新功能
- 从公网访问本地服务，可以实现本地服务的一键公网访问
- codex/claude 支持/plan 命令

## 优化和修复
- 修复未安装 agent 出现在选择列表中
- 修复 e2ee 模式【从公网访问】按钮灰色
- 修复 Windows 上被识别为病毒
- 修复新开/刷新页面时未补拉已有回复
- 修复新开/刷新页面时 thought 重复
- 修复 acp agent 有时候一致处于正在回复
- 识别不可恢复错误，优化自动重试


# MindFS v0.3.5

## 新功能
- 通过前端安装和更新agent
- cli通过-agent-config 可自定义agent/shell
- cli增加-config 配置文件选项

## 优化和修复
- 取消回复时冻结队列，不在自动发送
- 优化更新包下载
- cli 增加 -update 更新选项
- markdown 渲染数学公式
- 文件权限错误返回到前端
- 修复移动端长时间切后台后一直正在回复的问题
- codex skill 扫描目录增加.agent/skills


# MindFS v0.3.4

## 新功能
- 当前链接状态圆点提示
- 错误信息框中可以刷新重启后台agent
- 普通 toolcall 结果从后台获取
- 回复中可以发送新消息、发送后排队、可打断发送
- 定时任务
- agent 增加 reasonix

## 优化和修复
- 修复 relay 下的 ws 链接错误
- 修复 切换 project 后的 ws 状态错误
- ask user中增加自定义回答
- 侧边栏可折叠收回
- 会话导入增加全选
- 修复 cc 导入会话项目匹配问题
- 修复项目发现时加入临时目录问题
- 修复有的 ui 组件颜色模式不一致问题
- 修复 cc 默认模型无法设置思考等级问题
- 修复导入阶段卡主问题
- e2ee 安全加固
- 自升级安装包签名验证


# MindFS v0.3.1

## 优化和修复
- 命令执行结果自适应屏幕宽度
- 命令执行结果UI优化
- 历史消息增加编辑快捷按钮
- 修复 git diff 中的中文乱码
- 优化git diff 中的关联文件展示


# MindFS v0.3.0

## 新功能
- 增加 shell【命令执行】交互模式
- 支持 codex subagent

## 优化和修复
- 修复 skill 目录不存在错误
- 修复 claude code ask user 回答无效
- 修复语言输入后，键盘输入错误
- 修复 /goal 权限审批卡主问题
- 修复Windows 上项目重命名错误


# MindFS v0.2.9

## 优化和修复
- 修复重启后重复输入 e2ee配对码问题
- markdown 代码块增加拷贝按钮
- 修复移动端某些浏览器拷贝报错
- 修复点击搜索结果的定位和回底错误
- 增加深色/浅色/跟随系统模式切换
- 修复 cc-switch 切换配置后 skill 无法识别问题
- 目录树中点击项目不再展开，便于快速切换项目


# MindFS v0.2.8

## 新功能
- 项目菜单增加重命名
- codex/claude 追踪项目自动加入
- 单个导入改为批量导入
- 项目重命名

## 优化和修复
- 修复直接下载安装包解压运行时静态文件缺失错误
- 优化mindfs 命令行为：没有目录参数时不添加当前目录
- 服务器上可以直接通过 mindfs -bind-relay 获取绑定 url
- 修复无项目时无法添加项目的问题
- 修复 Windows 下路径解决错误
- 修复 Windows 添加本地项目的目录导航错误
- Windows 添加项目的目录导航中增加盘符切换
- 修复 Windows 下 -stop/-restart 错误
- claude 增加 xhigh/max 思考等级


# MindFS v0.2.7

## 新功能
- codex 增加 /goal, /shell 命令
- 项目菜单增加worktree 切换
- 增加内置 agent：omp，hermes
- 增加桌面快捷键：esc取消会话
- 增加手机全局设置：回车键发送

## 优化和修复
- agent 错误不影响继续交互
- 添加项目时如果已有同名项目，错误提醒
- 支持目录软连接
- 修复重启后重复输入 e2ee配对码问题
- 修复开启e2ee时 Android 通知卡主问题
- 修复开启-tls 时，mindfs -stop无效问题
- 已有同名备份时可覆盖备份


# MindFS v0.2.6

## 新功能
- 查看 git commit 历史，git 分支切换
- agent 配置备份和切换

## 优化和修复
- 修复输入框粘贴多行内容异常
- 文件变更监控性能优化
- 回复下面显示当前使用模型


# MindFS v0.2.5

## 新功能
- 添加/删除 git worktree

## 优化和修复
- 增加codex fast模式开关
- 完善e2ee 接口保护，未配对访问直接 401
- 修复老版本Android 中进入节点白屏
- 视图插件中交互时添加当前视图上下文
- 静态文件缺失警告（Windows有时候会缺失）


# MindFS v0.2.4

## 新功能
- Android 通知栏和锁屏通知
- Android 版本更新检查
- e2ee 覆盖全部接口

## 优化和修复
- 从 release-notes.md 拉取更新版本，避免 github api 限频问题
- 修复safari 总输入框被键盘顶飞
- 移除agent主动探测，出错时依然可以选择和发送
- 修复 codex 交互时的错误识别不准确
- 修复 codex 切换 provider 后老 session 交互报错


# MindFS v0.2.3

## 优化和修复
- 修复safari中输入框被遮挡
- Android 中外部链接跳转系统浏览器
- 重装 Android 后保留已有节点
- 只保留重要 toolcall 的内容详情，避免 session 数据太大导致 relay加载太慢
- 预防codex 可能的重复


# MindFS v0.2.2

## 新功能
- 增加 Android 版本
- 错误恢复：自动重试
- mindfs 中已有的codex/claude 会话自动/手动同步

## 优化和修复
- 项目根目录高亮
- 移动端发送后收起键盘
- 探测复用 session，避免出现很多 session
- 避免代码文件被识别为二进制
- 刷新后保持 effort
- 修复新session的消息跑到正在回复 session 中


# MindFS v0.2.1

## 优化和修复
- 记住 model/effort 偏好选择
- claude ask user 交互回答
- 修复claude 上下文窗口显示
- 修复可能的导入错误，增加错误信息


# MindFS v0.2.0

## 新增功能
- 端到端加密（需主动开启）
- thought/toolcall持久化，刷新后保持会话完整
- 最新回复下面增加实时上下文窗口余额
- markdown 支持图片展示

## 修复和优化
- claude toolcall 卡片展示优化
- 修复mermaid 渲染错误
- 修复切视图后回复展示不稳定


# MindFS v0.1.8

## 新增功能
- 会话搜索
- 正在回复状态，添加呼吸灯效果
- session 重命名
- 回复结果可以复制为 markdown 文本
- 输入框可以直接粘贴图片
- 增加 qoder 和 pi

## 修复和优化
- relay 模式资源加载优化
- 关联文件移动端默认折叠
- windows 系统目录下打开 mindfs 空白页
- Windows 下退出终端 mindfs 退出
- 切换项目后显示最后选中会话
- agent 标记为不可用时仍然可以发送
