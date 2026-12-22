# STEPX Neo 手机连接指南

[返回 Amoo Desk 首页](../README.md) · [下载 macOS 安装包](https://github.com/iyinhai/AmooDesk/releases/download/v1.0.0/Amoo-Desk-1.0.0-macOS.zip)

如果你想在 Mac 上读写 STEPX Neo 的 Amoo 对话，或者直接在手机原生 Amoo 里给 Mac 派任务，请先完成下面的连接。**手机使用自带的 Amoo，无需另装 Amoo Desk。**

如果你只想在手机浏览器给 Mac 派任务，可以跳过本指南。在同一可信 Wi-Fi 下，打开 Mac 上的「手机扫码」→「仅派任务」即可。

## 1. 在 Mac 上准备好 ADB

ADB 是 Android 提供的设备调试工具。Amoo Desk 通过已授权的 ADB 连接访问手机上的 Amoo。只在自己信任的 Mac 上授权。

先在 Mac 的「终端」运行 `adb version`。如果已有版本号，直接进入下一步。

- 已经安装 Homebrew 的用户可以按 [Homebrew 的安装说明](https://formulae.brew.sh/cask/android-platform-tools)运行 `brew install --cask android-platform-tools`。
- 也可以下载 Google 提供的 [Mac 版 SDK Platform-Tools](https://developer.android.com/tools/releases/platform-tools?hl=zh-cn)，解压后将 `platform-tools` 文件夹放到 `~/Library/Android/sdk/` 下。若终端找不到 `adb`，先运行下面这行命令，让当前终端识别它。

```sh
export PATH="$HOME/Library/Android/sdk/platform-tools:$PATH"
```

## 2. 在 STEPX Neo 上选择一种连接方式

先解锁手机，确认能在 Amoo 中正常对话。在手机「设置」里搜索「开发者选项」。如果还没有这个选项，通常可以在「关于手机」中连续点按「版本号」七次。不同系统版本的菜单名称可能有差异，详见 [Android 开发者选项说明](https://developer.android.com/studio/debug/dev-options?hl=zh-cn)。

### 第一次建议用 USB 数据线

1. 在手机的「开发者选项」里打开「USB 调试」。
2. 用支持传输数据的 USB 线连接手机和 Mac。
3. 在 Mac 终端运行 `adb devices -l`。当手机弹出是否允许 USB 调试的提示时，确认是自己的 Mac 后允许，再运行一次命令。
4. 如果看到一条状态为 `device` 且带有 `model:PZ261A` 的记录，即可进入第 3 步。USB 直连时，只有使用扫码网页才需要手机和 Mac 接入同一局域网。

### 日常也可以用无线调试

1. 将手机和 Mac 接入同一可信 Wi-Fi，拔掉 USB 线。
2. 在手机「开发者选项」中打开「无线调试」，点进详情页，选「使用配对码配对设备」。保持配对窗口打开。
3. 在 Mac 终端输入 `adb pair 手机IP:配对端口`，把地址和端口替换为**配对窗口**中显示的值。按回车，按提示输入手机显示的配对码。
4. 运行 `adb devices -l`。如果还没看到手机，回到手机「无线调试」**主页面**，查看「IP 地址和端口」，运行 `adb connect 手机IP:连接端口`，再检查设备列表。连接端口可能与刚才的配对端口不同。

无线配对请参考 [Android 官方 ADB 指南](https://developer.android.com/tools/adb?hl=zh-cn)。Amoo Desk 里的「手机扫码」用于打开浏览器网页，不能代替这一步的系统调试授权。

## 3. 确认 Mac 已连接 Amoo

1. 在 STEPX Neo 上打开 Amoo，保持亮屏。启动 Mac 上的 Amoo Desk。
2. 查看窗口左下角的「StepX Neo」。显示 **已连接 · ADB** 就可以使用，无需填写 StepLink 密钥。如果没有连上，点设备名，选择「使用 ADB 直连并刷新」。
3. 在 Mac 输入框选择「手机 Amoo」，试着发送「请只回复连接成功」。收到回复就说明能正常收发。测试会使用手机的 Amoo 账号，可能消耗额度。

如果看不到历史会话，先确认「展示模式」已关闭。日常只需点「最近对话」旁的刷新。重新选择连接方式会停止当前派单接收，并撤回已扫码手机的 Amoo 对话权限。

## 4. 试着在手机原生 Amoo 里派一次任务

在 Mac 上先安装并登录要使用的 DSH 或 Codex，再进行以下操作。

1. **手机上**，在 Amoo 里新建一条专用对话，先发一句「你好」，方便在 Mac 上找到它。
2. **Mac 上**，回到对话页，点「接收派单」，选择刚才的对话，再点「开始接收」。如果看到「退出展示并选择会话」，请先确认周围的人可以看到会话列表。
3. **手机上**，回到同一条对话，输入「DSH，帮我写三条手机摄影课标题」。如果用语音输入，发送前检查工具名有没有识别正确。
4. **Mac 上**，点「电脑任务」。看到「待确认」说明指令已经送达，核对后点「确认运行」。完成后可以点「回到 Amoo」，检查草稿并手动发送。

Amoo 也可能直接回复你的原消息。以 Mac「电脑任务」中的状态判断 DSH 或 Codex 是否执行。

## 遇到问题

| 看到的情况 | 先试这一步 |
| --- | --- |
| 设备状态为 `unauthorized` | 解锁手机，确认这台 Mac 的 USB 调试授权。 |
| 状态为 `offline` 或找不到设备 | 重新连接数据线，或检查无线调试是否开启，按手机当前显示的地址和端口连接。 |
| 提示检测到多个连接 | USB 和无线只保留一种。1.0 只接受一条在线的 `model:PZ261A` 连接。 |
| 终端找到 ADB，应用却找不到 | 核对安装位置。应用会检查 Homebrew 默认路径以及 `~/Library/Android/sdk/platform-tools/`，并不会读取终端的 `.zshrc`。 |
| 只看到常用指令，没有手机会话 | 退出展示模式，点「最近对话」旁的刷新。优先使用从手机上新建的对话。 |
| 没看到「接收派单」 | 先点左侧「新建对话」回到对话页，再看右上角。 |
| Amoo 有回复，Mac 没有任务 | 检查是否显示「正在接收派单」，再从选定会话发送一条以「DSH，」或「Codex，」开头的新消息。开启前的消息不会补发。 |
| 手机熄屏，Amoo 暂停响应 | 点亮解锁并打开 Amoo，等待应用重试。Mac 上已经开始运行的电脑任务不需要手机持续亮屏，但 Mac 本身需要保持运行。 |

结束使用后，可以在 Mac 停止接收派单、关闭扫码入口，并在手机上关闭不再使用的调试选项。不要公开配对码、调试地址或个人二维码。
