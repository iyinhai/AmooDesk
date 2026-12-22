# Amoo Desk · STEPX Neo 手机的 Mac 桌面助手

Amoo Desk 是为阶跃 STEPX Neo 手机开发的第三方 macOS 桌面助手。你可以在 Mac 上继续手机里的 Amoo 对话，也可以直接在手机自带的 Amoo 里给 Mac 上的 DSH 或 Codex 派任务。

**只需在 Mac 安装 Amoo Desk，手机无需另装 App。** 1.0 支持 USB 直连和同一局域网内使用。Amoo 直连已在 STEPX Neo（`PZ261A`）上实测，当前版本仅识别这一型号。

**照相机先生-王崟海** · 混沌上海 · [13071879111@qq.com](mailto:13071879111@qq.com) · [@iyinhai](https://github.com/iyinhai)

[下载 macOS 版](https://github.com/iyinhai/AmooDesk/releases/download/v1.0.0/Amoo-Desk-1.0.0-macOS.zip) · [STEPX Neo 手机连接指南](docs/STEPX-Neo.md) · [版本说明与校验文件](https://github.com/iyinhai/AmooDesk/releases/tag/v1.0.0) · [手机端预览](展示/手机演示图.png)

![桌面与手机](展示/预览.png)

## 第一次使用

[下载并解压 macOS 安装包](https://github.com/iyinhai/AmooDesk/releases/download/v1.0.0/Amoo-Desk-1.0.0-macOS.zip)，将 **Amoo Desk.app** 拖到「应用程序」。支持 macOS 13 及以上版本，兼容 Apple 芯片和 Intel。应用使用本地临时签名，未经 Apple 公证，macOS 可能提示无法验证开发者。

| 你想做什么 | 从哪里开始 | 需要手机调试授权吗 |
| --- | --- | --- |
| 在 Mac 上继续 STEPX Neo 的 Amoo 对话 | [连接 STEPX Neo](docs/STEPX-Neo.md)，关闭「展示模式」，在「最近对话」里选择会话 | 需要 |
| 在手机原生 Amoo 里让 Mac 干活 | [连接 STEPX Neo](docs/STEPX-Neo.md)，在 Mac 点「接收派单」 | 需要 |
| 用手机网页和 Amoo 聊天，再转给电脑 | 先连接 STEPX Neo，再点「手机扫码」→「我的手机」 | 需要 |
| 只用浏览器给 Mac 派任务 | 手机和 Mac 连同一可信 Wi-Fi，点「手机扫码」→「仅派任务」 | 无需授权 |

连接后，如果只用 Amoo 聊天，无需另装电脑端模型工具。要运行电脑任务，请在 Mac 安装并登录需要使用的 Codex CLI 或 DSH。**所有电脑任务均需在 Mac 确认后才会运行。**

> 「手机扫码」用于打开手机网页。首次使用原生 Amoo 派单，请先按[连接指南](docs/STEPX-Neo.md)完成 USB 调试授权或无线调试配对。个人二维码允许使用你的 Amoo 账号，请勿公开。扫码网页使用未加密的 HTTP，请仅在可信私人网络使用。

## 在 STEPX Neo 自带的 Amoo 里派任务

1. **连接手机。** 解锁 STEPX Neo，打开 Amoo。确认 Mac 窗口左下角显示「已连接 · ADB」。
2. **选一条对话。** 在手机的 Amoo 里新建一条专用对话，先发一句「你好」。建议从手机新建，部分系统版本不会在手机列表里显示 Mac 创建的对话。
3. **开始接收。** 在 Mac 的对话页点右上角「接收派单」，选中刚才的对话，点「开始接收」。如处于展示模式，先点「退出展示并选择会话」。
4. **发出指令。** 在手机同一条 Amoo 对话里输入下面任意一句。也可以用语音输入，发出前核对工具名。
5. **确认运行。** 在 Mac 的「电脑任务」核对指令，点「确认运行」。完成后点「回到 Amoo」，核对草稿并发送，就能把结果带回原对话。

> DSH，给我写一段 60 秒的手机摄影课开场白。

> Codex，写一个按日期整理视频文件的脚本，先不要执行。

> 电脑执行，列一份户外拍摄清单。

「电脑执行」默认交给 Codex。只有开启接收后这条对话里的新用户消息才会触发派单。从 Mac 发到同一条对话里的消息也算。原消息会送到 Amoo，它也可能单独回复。切换连接、开启展示模式或退出应用会停止接收。每次重新打开应用都需要重新选择要接收的会话。

## 在手机浏览器里用 Amoo 或派任务

![手机对话与派单](展示/手机预览.png)

- 在 Mac 点「手机扫码」→「我的手机」，用自己的手机扫码，在浏览器中打开。个人码允许使用你的 Amoo 账号和额度。手机进入「Amoo 对话」后可以发消息、追问、复制回答或新建对话，不需要回 Mac 确认每条聊天。
- 网页只显示这次配对新建的对话。点「新对话」会切换到空白会话，之前的记录仍由 Amoo 保存。关闭标签页、换浏览器或退出 Mac 应用后，可能需要重新配对。
- 点回答下方的「转给 DSH」或「转给 Codex」会生成可编辑的任务草稿。也可以直接点「交给电脑」，写好要求再点「发送任务」。Mac 确认运行后，结果会回到该手机网页的「我的任务」。点「带回 Amoo 继续聊」可把结果填入对话，核对后再发送。
- 展示给别人时选「仅派任务」。扫码者只能提交任务和查看自己这次配对的结果。开启 Mac 左下角「展示模式」会隐藏既有对话和之前的任务，扫码默认也会切换到「仅派任务」。它不会撤回之前的个人码授权。需要清场时，先点「手机扫码」→「关闭入口」，再生成新码。
- 配对码三分钟内有效，使用一次即失效。关闭弹窗不会关闭连接。「换一个码」仅替换未用的码。「关闭入口」或退出应用才会断开全部扫码手机。局域网网页使用未加密的 HTTP，请勿在公共网络使用或转发个人码。

## 从 Mac 开始

直接在主界面发消息给 Amoo。关闭「展示模式」可以搜索和继续手机上的文字对话。点击回答旁的「交给电脑」或底部工具名就能创建电脑任务。

| 工具 | 在 Mac 确认后 | 结果 |
| --- | --- | --- |
| Codex | 通过已登录的 Codex 命令行执行 | 返回文字，可交给 DSH |
| DSH | 通过本机 DeepSeek Harness 的 headless 模式执行 | 返回文字，可交给 Codex |
| WorkBuddy、豆包工作 | 打开应用并将任务放入 Mac 剪贴板 | 需手动粘贴、发送，在对应应用查看结果 |

DSH 和 Codex 默认只读。需要生成文件时，在确认前勾选「允许写入本任务目录」，结束后点「查看文件」。每项任务有自己的工作目录，不会自动带入电脑上的其他项目。只读仍可能允许读取文件，请仔细核对指令。一次运行一项，模型执行约 10 分钟超时。模型调用取决于各自账号和网络，可能消耗额度。

任务内容和文字结果以明文存放在 `~/Amoo Desk/tasks.json`，文件在 `~/Amoo Desk/工作文件/`。点「移除记录」保留生成的文件。扫码凭证仅在本次服务运行期间有效。退出会取消正在运行的任务，并停止局域网服务。

## 连接与另一台 Mac

- STEPX Neo 熄屏可能使 Amoo 暂停响应。点亮解锁并打开 Amoo，应用会重试。无线调试断开后，请在手机确认电脑已配对并联网。也可使用已授权的数据线，只保留一种连接方式。
- 切换到已配置的 StepLink 采集端可使用同网段 IPv4、8687 端口和配对密钥。此通道做了模拟测试。原生 Amoo 会话派单仅支持 ADB 直连。
- 在第二台 Mac 上安装同一版 Amoo Desk。扫描哪台 Mac 的配对码，任务就交给哪台电脑。
- 在另一台 Mac 上分别安装和登录所需的 Codex、DSH。手机网页只给该 Mac 派任务时，无需配置 ADB。要使用 Amoo，还需要 Android Platform Tools 和这台 Mac 的手机调试授权。只在要接收派单的电脑上启用接收，避免同一条指令在两台电脑上各创建一份任务。
- 1.0 只做同一局域网。每台 Mac 独立运行和保存任务。外网远程控制尚未实现。

## 构建与验证

需要 Go 1.26.4 或兼容工具链，以及 macOS 上的 Swift 编译器与 Xcode 命令行工具。

```sh
go test -race ./...
go vet ./...
mac/build.sh
```

普通测试使用模拟设备、模拟任务和临时目录。真机读取测试与可能产生费用的模型测试都需要显式启用。打包产物为 `dist/Amoo Desk.app`，第三方许可位于 `licenses/`。

## 致谢

手机连接与会话交互参考了 [StepLink](https://github.com/aiguo1949/steplink)。本项目使用 Go 运行时、[go-qrcode](https://github.com/skip2/go-qrcode) 和 [Tabler Icons](https://github.com/tabler/tabler-icons)。相关声明见 [StepLink](licenses/StepLink.txt)、[Go](licenses/Go.txt)、[go-qrcode](licenses/QRCode.txt) 和 [Tabler](licenses/Tabler.txt)。

## 作者与联系

**照相机先生-王崟海** · 混沌上海

[13071879111@qq.com](mailto:13071879111@qq.com) · [GitHub](https://github.com/iyinhai)
