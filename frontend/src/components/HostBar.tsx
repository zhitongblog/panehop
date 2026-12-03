import React, { useState } from "react";
import type { HostState } from "../lib/bridge";

interface Props {
  state: HostState;
  onRefreshPin: () => void;
  onOpenPermission: (kind: "screen" | "accessibility") => void;
  onRefreshPermissions: () => void;
}

export const HostBar: React.FC<Props> = ({
  state,
  onRefreshPin,
  onOpenPermission,
  onRefreshPermissions,
}) => {
  const [copied, setCopied] = useState(false);
  const [showPin, setShowPin] = useState(true);

  const copyInfo = async () => {
    try {
      await navigator.clipboard.writeText(
        `PaneHop 设备码: ${state.device_id}\n访问密码: ${state.pin}`
      );
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {}
  };

  const missingMacPerm =
    state.permissions.platform === "darwin" &&
    (!state.permissions.screen_recording || !state.permissions.accessibility);

  return (
    <div className="host-bar">
      <div className="host-bar-main">
        <span className={`badge ${state.connected ? "ok" : "warn"}`}>
          <span className="dot" />
          {state.connected
            ? state.active_viewers > 0
              ? `本机在线 (${state.active_viewers} 人连接中)`
              : "本机在线"
            : "信令连接中..."}
        </span>

        <div className="host-kv">
          <span className="host-k">本机码</span>
          <strong className="host-v">{state.device_id}</strong>
        </div>

        <div className="host-kv">
          <span className="host-k">密码</span>
          <strong className="host-v">{showPin ? state.pin : "••••••"}</strong>
        </div>

        <div className="row" style={{ marginLeft: "auto" }}>
          <button type="button" className="btn btn-sm" onClick={() => setShowPin((v) => !v)}>
            {showPin ? "隐藏" : "显示"}
          </button>
          <button type="button" className="btn btn-sm" onClick={copyInfo}>
            {copied ? "已复制 ✓" : "复制本机码"}
          </button>
          <button type="button" className="btn btn-sm" onClick={onRefreshPin}>
            刷新密码
          </button>
        </div>
      </div>

      {state.last_error && (
        <div className="error-banner" style={{ marginTop: 10, marginBottom: 0 }}>
          {state.last_error}
        </div>
      )}

      {missingMacPerm && (
        <div className="perm-inline">
          <span>⚠️ macOS 被控权限未开启：</span>
          {!state.permissions.screen_recording && (
            <button type="button" className="btn btn-sm" onClick={() => onOpenPermission("screen")}>
              开启屏幕录制
            </button>
          )}
          {!state.permissions.accessibility && (
            <button type="button" className="btn btn-sm" onClick={() => onOpenPermission("accessibility")}>
              开启辅助功能
            </button>
          )}
          <button type="button" className="btn btn-sm" onClick={onRefreshPermissions}>
            刷新
          </button>
        </div>
      )}
    </div>
  );
};
