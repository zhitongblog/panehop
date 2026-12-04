import React, { useState } from "react";

const CodeBlock: React.FC<{ code: string }> = ({ code }) => {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {}
  };

  return (
    <div className="guide-code-wrap">
      <pre className="guide-code">
        <code>{code}</code>
      </pre>
      <button type="button" className="btn guide-copy" onClick={copy}>
        {copied ? "已复制 ✓" : "复制"}
      </button>
    </div>
  );
};

export const GuideSection: React.FC = () => {
  return (
    <section className="guide-section">
      <div className="guide-hero">
        <h2>3 分钟上手 · 永久免费的开源远程桌面</h2>
        <p>
          PaneHop 优先走 <strong>IPv6 / UDP P2P 直连（0 流量费）</strong>，支持 Windows / macOS 双平台原生硬件编码（无需安装 FFmpeg），并且人人都能把信令与 1TB/月免费中转部署到自己的 Cloudflare 账号，真正摆脱商业软件限速和会员费。
        </p>
      </div>

      <div className="card download-banner">
        <div className="card-header" style={{ marginBottom: 14 }}>
          <div>
            <div className="card-title">下载桌面客户端（v0.4.4 · Windows 键鼠控制修复 · 自动 TURN 回退）</div>
            <div className="hint" style={{ marginTop: 4 }}>
              支持标准安装向导（自动建桌面与开始菜单快捷方式）、关闭窗口缩到托盘挂机、固定无人值守密码与开机自启。
            </div>
          </div>
          <a
            className="btn"
            href="https://github.com/zhitongblog/panehop/releases"
            target="_blank"
            rel="noreferrer"
            style={{ textDecoration: "none" }}
          >
            查看全部版本 →
          </a>
        </div>
        <div className="download-grid">
          <a
            className="download-item primary"
            href="https://github.com/zhitongblog/panehop/releases/latest/download/PaneHop-amd64-installer.exe"
          >
            <div className="download-os">Windows 安装包（推荐 · 64位）</div>
            <div className="download-desc">PaneHop-amd64-installer.exe · 自动建桌面快捷方式 & 托盘常驻</div>
          </a>
          <a
            className="download-item"
            href="https://github.com/zhitongblog/panehop/releases/latest/download/PaneHop-windows-amd64-portable.exe"
          >
            <div className="download-os">Windows 绿色便携版</div>
            <div className="download-desc">PaneHop-windows-amd64-portable.exe · 免安装直接运行</div>
          </a>
          <a
            className="download-item"
            href="https://github.com/zhitongblog/panehop/releases/latest/download/PaneHop-0.4.4-arm64.dmg"
          >
            <div className="download-os">macOS (Apple Silicon M1–M4)</div>
            <div className="download-desc">PaneHop-0.4.4-arm64.dmg · Apple 签名公证版</div>
          </a>
          <a
            className="download-item"
            href="https://github.com/zhitongblog/panehop/releases/latest/download/PaneHop-macos-universal.dmg"
          >
            <div className="download-os">macOS (Universal 通用版)</div>
            <div className="download-desc">PaneHop-macos-universal.dmg · Intel & Apple Silicon</div>
          </a>
        </div>
      </div>

      <div className="guide-grid">
        <div className="card">
          <div className="guide-step-num">方式一 · 零配置</div>
          <h3 className="guide-card-title">局域网 / 同 Wi-Fi 开箱即用</h3>
          <ol className="guide-list">
            <li>在被控电脑安装并打开 <strong>PaneHop</strong>（Windows 双击 <code>PaneHop.exe</code>，macOS 打开 <code>PaneHop.app</code>）。</li>
            <li>默认开启「内置局域网模式」，左侧会自动显示 <strong>9 位设备码</strong>、<strong>6 位随机密码</strong> 和局域网浏览器地址。</li>
            <li>在另一台电脑或手机浏览器打开该地址，输入设备码和密码即可秒连操控！</li>
          </ol>
          <p className="hint">
            macOS 首次被控：点击界面里的「前往开启」按钮，在系统设置中勾选「屏幕录制」与「辅助功能」即可。
          </p>
        </div>

        <div className="card">
          <div className="guide-step-num">方式二 · 0 元跨公网（推荐）</div>
          <h3 className="guide-card-title">部署你自己的免费 Cloudflare 信令</h3>
          <ol className="guide-list">
            <li>注册一个免费的 <strong>Cloudflare</strong> 账号（无需绑卡），本机安装 Node.js 18+。</li>
            <li>克隆源码并一键部署到你的 Cloudflare 账号（没有自己的域名时，删除 <code>wrangler.toml</code> 里的 <code>routes</code> 即可自动获得免费 <code>*.workers.dev</code> 域名）：</li>
          </ol>
          <CodeBlock
            code={`cd frontend && pnpm install && pnpm run build
cd ../signaling/cf-worker && pnpm install
npx wrangler login
npx wrangler deploy`}
          />
        </div>

        <div className="card">
          <div className="guide-step-num">第 3 步 · 防陌生人蹭额度</div>
          <h3 className="guide-card-title">开启 ACCESS_KEY 私人防盗用保护</h3>
          <p className="hint" style={{ marginTop: 0, marginBottom: 10 }}>
            强烈建议给自己的信令加上访问密钥：未带正确密钥的陌生人会被 Cloudflare 边缘直接拦截（401），完全不消耗你的任何额度。
          </p>
          <CodeBlock code={`npx wrangler secret put ACCESS_KEY`} />
          <p className="hint">
            然后在你所有电脑的 PaneHop 客户端右上角点 <strong>「⚙️ 服务器与中转设置」</strong> → 取消勾选本地模式 → 填入你的 <code>wss://.../ws</code> 地址和刚才设置的密钥保存即可。
          </p>
        </div>

        <div className="card">
          <div className="guide-step-num">第 4 步 · 可选 1TB/月免费中转</div>
          <h3 className="guide-card-title">绑定 Cloudflare Realtime TURN</h3>
          <p className="hint" style={{ marginTop: 0, marginBottom: 10 }}>
            国内家庭宽带与手机流量大多自带 IPv6，默认就能 P2P 直连；若经常在严格公司/校园内网使用，可开启 Cloudflare 免费 <strong>1,000 GB/月</strong> TURN 中转兜底：
          </p>
          <ol className="guide-list">
            <li>登录 Cloudflare 控制台 → <strong>Realtime → TURN</strong> → 创建 TURN Key。</li>
            <li>把获得的 Key ID 与 API Token 绑定到你的 Worker：</li>
          </ol>
          <CodeBlock
            code={`npx wrangler secret put CF_TURN_KEY_ID
npx wrangler secret put CF_TURN_API_TOKEN`}
          />
        </div>
      </div>

      <div className="card" style={{ marginTop: 18 }}>
        <h3 className="guide-card-title">常见问题排查</h3>
        <ul className="guide-list">
          <li><strong>提示「invalid or missing access key」</strong>：服务端开启了 <code>ACCESS_KEY</code> 防盗用，请在客户端「设置」或网页端「自定义信令服务器」中填入一致的访问密钥。</li>
          <li><strong>一直卡在「正在建立 P2P 加密通道」</strong>：说明两端处于严格对称 NAT 下且未配置 TURN，请按上方「第 4 步」绑定免费的 Cloudflare TURN，或在设置中填入自建 <code>coturn</code>。</li>
          <li><strong>画面黑屏或静止</strong>：点击顶部悬浮条的「刷新画面」强制请求关键帧；macOS 被控端请确认已开启「屏幕录制」权限并重启 App。</li>
        </ul>
      </div>
    </section>
  );
};
