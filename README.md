# Freq Mixer (Go) · 原生多频率混音器

多频率混音播放器的 Go 移植版：MyGo 原生控件画界面，不套 Webview，也不是游戏引擎。
手机上不再是被缩过的桌面布局，桌面平台上也不用等一个浏览器内核。

同一套模型与音频数学，Web 版（`../freq-mixer`）是功能基准，Godot 版（`../freq-mixer-godot`）是另一条渲染路线。

## 为什么是 MyGo

- **无 cgo**：纯 Go + purego 在运行时 `dlopen` 系统库，所以任何平台都能从任何机器交叉编出来，CI 只用 ubuntu runner（macOS 包除外）。
- **真控件**：文本走 Pango + fontconfig（Linux）/ CoreText / DirectWrite，滑杆和列表按平台的字号与触摸尺寸长，不靠缩放桌面 UI 硬凑。
- **一层 Go 到底**：状态机、混音引擎、界面都在同一个进程、同一个模块里，没有 JS 桥。

## 功能

- 12 路通道，每路正弦/方波/三角/锯齿或白、粉、棕色噪声，独立频率、增益、声像、开关与独奏
- 相位差混音、LFO 颤音与 ADSR 包络
- 混音之后的 11 档环境仿真：直出、车厢、客厅、浴室、楼梯间、地下室、厂房、音乐厅、教堂、隧道、山谷（混响尾巴跨块衰减）
- 4 个外部音频槽：本地文件、循环、静音、独奏联动
- 20 条预设，含常用和弦与四条由代码合成的乐曲（摇滚、民乐、评书、游戏 BGM）
- 12 种语言的文案，右起语言整体镜像布局
- 会话自动持久化，含缩放等偏好
- 安卓音频焦点：被抢焦点时压到 25%，被彻底拿走时停声

## 构建

```sh
go test ./...              # 引擎、模型、接线层
go tool mygo dev           # 带热重载的开发运行
go tool mygo doctor        # 检查本机工具链
go tool mygo build -platform linux/amd64,windows/amd64,android
```

产物落在 `build/<平台>/`：`.exe` 与 NSIS 安装包、`.deb`、`.rpm`、`PKGBUILD`、`tar.gz` + `install.sh`、`.apk` + `.aab`。
Windows 安装包需要系统里有 `makensis`（非 Windows 机器上 mygo 不会自己下载 NSIS）。

## 发版

推一个 `v*` 标签，`.github/workflows/release.yml` 跑：测试 → 建草稿 → Windows / Linux 三包 / Android 并行 → 齐了自动发布。
标签必须等于 `mygo.json` 里 `version` 加前缀 `v`，否则草稿那一步直接失败——产物文件名里的版本取自 `mygo.json`，别让二者错位。

安卓包用调试密钥签名（配置里没有 `android.keystore`），装得上、进不了 Google Play。

## 目录

```
main.go            应用入口、状态订阅、焦点接线
view.go            界面绘制与交互
internal/model/    通道/混音器/预设/环境/会话/焦点状态机 + 12 语文案
internal/engine/   实时混音、离线渲染、外部音频、环境滤波链
internal/music/    预设里那几条合成乐曲
tools/             生成器（预设、文案、图标）与排查工具
```

`tools/gen.mjs` 把 Web 版当功能基准，需要它作为同级目录（`../freq-mixer`）才能跑；
生成结果都已提交进仓库，测试用的是 `internal/model/testdata/web-constants.json` 这份快照，
单独克隆本仓库照样能构建和验证。

分层按 MVC：`model` 不认识 `engine`，`engine` 只吃 `model.Snapshot` 的拷贝，`view.go` 只读状态、只写模型。
UI 线程与音频线程不共享指针，滑杆写到一半不会被读走。

## 协议

本应用自身的代码是 MIT（`LICENSE`）。静态链接进去的第三方代码，其许可原文集中在
`THIRD-PARTY-NOTICES.md`，并由 `mygo.json` 的 `resources` 随每个平台的产物一起分发：
Windows 的 exe 同级目录、deb/rpm 的 `/opt/freq-mixer/`、PKGBUILD 装出来的同一位置、
安卓的 APK assets。仓库根目录放了不等于分发了，这一步才是。

清单不手写：`node tools/notices.mjs` 按 `go list -deps ./...` 实际链接的包目录，
从模块缓存里逐字取最近的许可文件，按内容去重后生成。版本升级后重跑一次即可。

只依赖宽松协议：MyGo(MIT)、purego / go-mp3 / bitio(Apache-2.0)、oggvorbis(MIT)、flac / pkg / mewpkg-term(Unlicense)、go-text/typesetting(Unlicense 与 BSD-3-Clause 任选)、x/image x/net x/text 与 Go 标准库(BSD-3-Clause)。
不引 `audio/aac`、`audio/mp4`（LGPL），不打包任何字体文件，不带任何采样素材——所有声音都由代码生成。
GTK3 / Pango 是运行时 `dlopen` 的系统库，和任何 Linux 上的 GTK 程序同一种用法。

## 未做的事

- macOS 与 iOS 包：需要 mac 机器签名打包，CI 里没有对应 job
- 桌面版的音频焦点桥：桌面上没有这个概念，`focus` 那一层在桌面只记账、不发系统调用
- 安卓原生焦点桥（Kotlin native module）：焦点状态机与引擎侧的让道已经打通，缺的是把平台的 `AudioManager` 回调接进 `model.FocusBridge`
- 真机安装验证：手上没有可连的设备
