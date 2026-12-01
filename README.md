# PaneHop

> **开源、免费、零服务器成本的 P2P 远程桌面（Windows / macOS 桌面客户端 + 浏览器免安装直控）**
>
> 官网示例：`https://panehop.doaipm.com`

PaneHop 专为解决「商业远控动不动收费限速」的痛点而生：
- **普通用户开箱即用**：提供 Windows（`PaneHop-Setup.exe` / 绿色版 `PaneHop.exe`）与 macOS（`PaneHop.app` / `.dmg`）安装包，双击打开即见 **9 位本机设备码 + 6 位随机密码**，零命令行门槛。
- **浏览器免安装直控**：手机、iPad 或临时电脑无需装软件，打开网页输入设备码即可操控。
- **双平台零外部依赖硬件加速**：
  - **Windows**：原生 `DXGI Desktop Duplication` + `Media Foundation H.264` 硬件编码 + `user32.dll` `SendInput`（无需安装 FFmpeg）。
  - **macOS**：原生 `ScreenCaptureKit` + `VideoToolbox` 硬件 H.264 编码 + `CoreGraphics`。
- **真正 0 元跨公网（每人独享免费额度，不蹭作者服务器）**：
  - 优先 **IPv6 / UDP P2P 直连**（直连 0 流量费）。
  - 支持 3 分钟把信令一键免费部署到**你自己的 Cloudflare 账号**（每天 10 万次免费请求）+ 绑定 **Cloudflare Realtime TURN（每月 1,000 GB 免费中转流量）**。
  - 内置 **`ACCESS_KEY` 私人防盗用保护**：给你的信令和 TURN 加上私人密钥，陌生人无法蹭用你的任何额度。

---

## 一、普通用户怎么用？（零折腾）

### 场景 1：局域网 / 同一个 Wi-Fi 下互控（默认开箱即用）
1. 在被控电脑上安装并打开 **PaneHop**（默认开启「局域网/本地模式」）。
2. 界面左侧会自动显示：
   - **本机设备码**（9 位数字）
   - **临时访问密码**（6 位数字）
   - **浏览器免安装直控地址**（如 `http://192.168.x.x:8080`）
3. 在另一台电脑（Windows/Mac）或手机浏览器中打开该地址，输入设备码和密码即可立刻流畅远控！
4. *(macOS 首次被控)*：点击界面提示里的两个「前往开启」按钮，勾选 **屏幕录制** 和 **辅助功能** 权限即可。

---

## 二、其他人如何 0 元搭建自己的公网远程桌面？（3 分钟教程）

为了让每位用户都彻底免费、且彼此不互相占用带宽额度，推荐用自己的免费 Cloudflare 账号部署一套专属信令（全程 **0 元**，无需买服务器、无需备案）：

### 第 1 步：准备环境
- 一个免费的 [Cloudflare](https://dash.cloudflare.com/) 账号（无需绑卡即可用 Workers 免费版）
- 本机安装 [Node.js](https://nodejs.org/)（18+）

### 第 2 步：一键部署你自己的免费信令 + 网页控端
```bash
git clone https://github.com/<your-repo>/panehop.git
cd panehop/frontend && pnpm install && pnpm run build
cd ../signaling/cf-worker && pnpm install

# 登录你自己的 Cloudflare 账号
npx wrangler login

# 修改 wrangler.toml：
# 如果你有托管在 Cloudflare 的域名，把 routes 改成你自己的子域名；
# 如果没有自己的域名，直接删掉 routes 字段，Cloudflare 会自动送你一个免费 *.workers.dev 域名！
npx wrangler deploy
```
部署成功后，你会获得一个专属地址（例如 `https://panehop-signal.你的名字.workers.dev`）。

### 第 3 步：设置私人防盗用密钥（强烈推荐）
防止陌生人连上你的 Worker 消耗免费额度：
```bash
npx wrangler secret put ACCESS_KEY
# 输入一串你自己记得住的复杂密钥，例如：my-secret-panehop-2026
```
设置后，未携带正确密钥的连接会被 Cloudflare 边缘直接拦截（返回 `401`），不会唤醒 Durable Object，也不会消耗你的 TURN 流量。

### 第 4 步：（可选）绑定每月 1,000 GB 免费 Cloudflare TURN 中转
绝大多数情况下 PaneHop 会通过 **IPv6 / UDP P2P 直连**（不花任何流量）。如果你经常在公司/校园等严格对称 NAT 网络下使用，可以免费开启 Cloudflare Realtime TURN：
1. 登录 Cloudflare 控制台 → 左侧 **Realtime → TURN** → 创建一个 TURN Key，记下 `TURN Token ID` 和 `API Token`（每月 **1,000 GB 免费出站流量**）。
2. 在 `signaling/cf-worker` 目录执行：
   ```bash
   npx wrangler secret put CF_TURN_KEY_ID
   npx wrangler secret put CF_TURN_API_TOKEN
   ```

### 第 5 步：在你的所有电脑上填入一次即可永久使用
1. 打开 **PaneHop** 桌面客户端 → 点击右上角 **「⚙️ 服务器与中转设置」**。
2. 取消勾选「启用内置局域网/本地信令模式」。
3. 填入你的公网信令地址：`wss://panehop-signal.你的名字.workers.dev/ws`。
4. 在「信令访问密钥 Access Key」填入你第 3 步设置的密钥 → 点击「保存配置」。
5. 以后你所有的 Windows / macOS 电脑打开 PaneHop 就会自动跨公网互联；用手机或临时电脑浏览器打开 `https://panehop-signal.你的名字.workers.dev`（展开「自定义信令服务器」填入密钥）也能免安装远控！

---

## 三、有自己的 VPS / 喜欢 Docker 自建？

如果你有自己的 Linux 服务器（如甲骨文云免费 ARM 鸡）或内网服务器，可以直接运行单文件 Go 信令服务：

```bash
go build -o bin/panehop-signal ./cmd/panehop-signal

# 启动自建信令（带防盗用密钥 + 可选自定义 coturn 或 Cloudflare TURN）
./bin/panehop-signal \
  --addr :8080 \
  --access-key "my-secret-key" \
  --turn-url "turn:your-vps.example.com:3478" \
  --turn-user "panehop" \
  --turn-pass "your-turn-pass"
```

---

## 四、开发者本地构建与发版

```bash
# 运行 Go 单元测试 + 端到端 WebRTC 集成测试
make test

# 构建前端 + 桌面客户端（macOS 生成 PaneHop.app，Windows 生成 PaneHop.exe）
make build-app

# macOS 正式开发者证书签名 + 生成 .dmg
SIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" make sign-macos
```

推送代码到 GitHub 后，[`.github/workflows/build.yml`](./.github/workflows/build.yml) 会自动在云端构建：
- **Windows**：`PaneHop-Setup.exe`（NSIS 安装包）+ `PaneHop.exe` + `panehop-agent.exe`
- **macOS**：`PaneHop.app`（Universal）

---

## 开源协议

[MIT License](./LICENSE)
