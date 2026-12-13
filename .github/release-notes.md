原生 GUI 的多频率混音器，Go + MyGo 版。纯 Go 实现、无 cgo；第三方依赖全部为 MIT / Apache-2.0 / BSD-3-Clause / Unlicense，音频内容由代码实时合成，不带任何采样素材。

每个平台的产物里都放了 `LICENSE` 与 `THIRD-PARTY-NOTICES.md`：前者是本应用自己的 MIT 许可，后者静态链接的每个依赖的许可原文（按 `go list -deps` 实际进二进制的包目录生成）。安装后在程序同级目录、`/opt/freq-mixer/`，或 APK 的 assets 里能拿到。

## Windows

`freq-mixer-setup-1.0.0-amd64.exe` 是安装包，同目录的 `Freq.Mixer.exe` 为免安装版（源文件名是 `Freq Mixer.exe`，GitHub 把资产名里的空格换成了点），双击即用。未做代码签名，SmartScreen 会提示未知发布者。

## Debian / Ubuntu

```sh
sudo dpkg -i freq-mixer_1.0.0_amd64.deb
```

依赖 GTK3 与 `fonts-noto-cjk`。MyGo 内嵌零字体，中文有没有字形由 fontconfig 决定，所以包里必须写明字体依赖。

## Fedora / RHEL / openSUSE

```sh
sudo rpm -i freq-mixer-1.0.0-1.x86_64.rpm
```

字体依赖对应为 `google-noto-sans-cjk-fonts`。

## Arch

```sh
sudo pacman -U freq-mixer-1.0.0-1-x86_64.pkg.tar.zst
```

也可以拿 release 里的 `PKGBUILD` 加同名 `tar.gz` 与两张图标放在同一目录，`makepkg -i` 重建——
source 全是本地文件，校验和由 PKGBUILD 自带。

## Android

`freq-mixer-1.0.0.apk` 可直接安装到 arm64 机器（minSdk 26）；`.aab` 供上架。配置的 `android` 段没有 `keystore`，两者都以调试密钥签名——能装，但进不了 Google Play。

## tar.gz

解压 `freq-mixer-1.0.0-linux-amd64.tar.gz` 后运行其中的 `install.sh`，适用于不便用包管理器的发行版。
