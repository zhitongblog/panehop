import React, { useState } from "react";
import type { HostState } from "../lib/bridge";

interface Props {
  state: HostState;
  onRefreshPin: () => void;
  onOpenPermission: (kind: "screen" | "accessibility") => void;
  onRefreshPermissions: () => void;
}

export const HostCard: React.FC<Props> = ({
  state,
  onRefreshPin,
  onOpenPermission,
  onRefreshPermissions,
}) => {
  const [copied, setCopied] = useState(false);

  const copyCredentials = async () => {
    const text = `PaneHop 设备码: ${state.device_id}\n访问密码: ${state.pin}`;
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // Ignore clipboard failures in restricted contexts
    }
  };

  const missingMacPerm =
    state.permissions.platform === "darwin" &&
    (!state.permissions.screen_recording || !state.permissions.accessibility);

  return (
    <div className="card">
      <div className="card-header">
        <div className="card-title">允许他人控制本机</div>
        <span className={`badge ${state.connected ? "ok" : "warn"}`}>
          <span className="dot" />
          {state.connected
            ? state.active_viewers > 0
              ? `已连接 (${state.active_viewers} 人控制中)`
              : "就绪 · 等待连接"
            : "正在连接信令..."}
        </span>
      </div>

      {state.last_error && <div className="error-banner">{state.last_error}</div>}

      <div className="code-box">
        <div>
          <div className="code-label">本机设备码</div>
          <div className="code-value">{state.device_id}</div>
        </div>
        <button className="btn" onClick={copyCredentials}>
          {copied ? "已复制 ✓" : "复制信息"}
        </button>
      </div>

      <div className="code-box">
        <div>
          <div className="code-label">临时访问密码</div>
          <div className="code-value">{state.pin}</div>
        </div>
        <button className="btn" onClick={onRefreshPin}>
          刷新密码
        </button>
      </div>

      <div className="hint">
        信令地址：<code>{state.signaling_url}</code>
        {state.local_browser_url && (
          <>
            <br />
            浏览器免安装直控：<code>{state.local_browser_url}</code>
          </>
        )}
      </div>

      {missingMacPerm && (
        <div className="perm-box">
          <strong>macOS 隐私权限尚未完整开启</strong>（开启后其他设备才能看到屏幕与操控键鼠）：
          {!state.permissions.screen_recording && (
            <div className="perm-row">
              <span>• 屏幕录制权限</span>
              <button className="btn" onClick={() => onOpenPermission("screen")}>
                前往开启
              </button>
            </div>
          )}
          {!state.permissions.accessibility && (
            <div className="perm-row">
              <span>• 辅助功能权限（键鼠控制）</span>
              <button className="btn" onClick={() => onOpenPermission("accessibility")}>
                前往开启
              </button>
            </div>
          )}
          <div className="perm-row">
            <span className="hint" style={{ marginTop: 0 }}>
              授权后点击刷新状态
            </span>
            <button className="btn" onClick={onRefreshPermissions}>
              刷新权限状态
            </button>
          </div>
        </div>
      )}
    </div>
  );
};
