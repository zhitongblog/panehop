import React, { useState } from "react";
import type { AppConfig } from "../lib/bridge";

interface Props {
  config: AppConfig;
  onSave: (cfg: AppConfig) => Promise<void>;
  onClose: () => void;
}

export const SettingsModal: React.FC<Props> = ({ config, onSave, onClose }) => {
  const [draft, setDraft] = useState<AppConfig>({ ...config });
  const [saving, setSaving] = useState(false);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await onSave({
        ...draft,
        signaling_url: (draft.signaling_url || "").trim(),
        access_key: (draft.access_key || "").trim(),
        custom_turn_url: (draft.custom_turn_url || "").trim(),
        custom_turn_user: (draft.custom_turn_user || "").trim(),
        custom_turn_pass: (draft.custom_turn_pass || "").trim(),
        cf_turn_key_id: (draft.cf_turn_key_id || "").trim(),
        cf_turn_api_token: (draft.cf_turn_api_token || "").trim(),
        fixed_pin: (draft.fixed_pin || "").trim(),
      });
      onClose();
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="card-header">
          <div className="card-title">服务器与网络设置（支持免费自建）</div>
          <button className="btn" onClick={onClose}>
            关闭
          </button>
        </div>

        <form onSubmit={handleSave}>
          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={draft.use_local_mode}
              onChange={(e) => setDraft({ ...draft, use_local_mode: e.target.checked })}
            />
            启用内置局域网/本地信令模式（免云端服务器，开箱即测）
          </label>

          {draft.use_local_mode ? (
            <div className="field">
              <label>本地监听端口</label>
              <input
                className="input"
                type="number"
                value={draft.local_port}
                onChange={(e) => setDraft({ ...draft, local_port: Number(e.target.value) || 8080 })}
              />
            </div>
          ) : (
            <>
              <div className="field">
                <label>公网信令地址（Cloudflare Workers 或自建 panehop-signal）</label>
                <input
                  className="input"
                  placeholder="wss://panehop-signal.your-subdomain.workers.dev/ws"
                  value={draft.signaling_url}
                  onChange={(e) => setDraft({ ...draft, signaling_url: e.target.value })}
                />
              </div>
              <div className="field">
                <label>信令访问密钥 Access Key（可选，防陌生人盗用你的信令/TURN 额度）</label>
                <input
                  className="input"
                  type="password"
                  placeholder="若服务端设置了 ACCESS_KEY，请在此填入"
                  value={draft.access_key}
                  onChange={(e) => setDraft({ ...draft, access_key: e.target.value })}
                />
              </div>
            </>
          )}

          <hr style={{ border: "none", borderTop: "1px solid var(--border)", margin: "16px 0" }} />

          <div className="field">
            <label>Cloudflare Realtime TURN Key ID（可选，个人免费 1TB/月）</label>
            <input
              className="input"
              placeholder="留空则使用信令端下发或纯 P2P/IPv6 直连"
              value={draft.cf_turn_key_id}
              onChange={(e) => setDraft({ ...draft, cf_turn_key_id: e.target.value })}
            />
          </div>

          <div className="field">
            <label>Cloudflare Realtime TURN API Token（可选）</label>
            <input
              className="input"
              type="password"
              placeholder="仅保存在本机配置文件中"
              value={draft.cf_turn_api_token}
              onChange={(e) => setDraft({ ...draft, cf_turn_api_token: e.target.value })}
            />
          </div>

          <div className="field">
            <label>自定义 TURN 服务器（可选，如自建 coturn）</label>
            <input
              className="input"
              placeholder="turn:your-vps.example.com:3478"
              value={draft.custom_turn_url}
              onChange={(e) => setDraft({ ...draft, custom_turn_url: e.target.value })}
            />
          </div>

          {draft.custom_turn_url && (
            <div className="row">
              <div className="field" style={{ flex: 1 }}>
                <label>TURN 用户名</label>
                <input
                  className="input"
                  value={draft.custom_turn_user}
                  onChange={(e) => setDraft({ ...draft, custom_turn_user: e.target.value })}
                />
              </div>
              <div className="field" style={{ flex: 1 }}>
                <label>TURN 密码</label>
                <input
                  className="input"
                  type="password"
                  value={draft.custom_turn_pass}
                  onChange={(e) => setDraft({ ...draft, custom_turn_pass: e.target.value })}
                />
              </div>
            </div>
          )}

          <hr style={{ border: "none", borderTop: "1px solid var(--border)", margin: "16px 0" }} />

          <div className="field">
            <label>固定无人值守密码（可选，设置后重启电脑密码不变；留空则每次随机生成）</label>
            <input
              className="input"
              type="password"
              placeholder="例如：设置一串 8 位以上强密码"
              value={draft.fixed_pin || ""}
              onChange={(e) => setDraft({ ...draft, fixed_pin: e.target.value })}
            />
          </div>

          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={Boolean(draft.auto_start)}
              onChange={(e) => setDraft({ ...draft, auto_start: e.target.checked })}
            />
            开机自动启动 PaneHop（支持 Windows / macOS 无人值守）
          </label>

          <div className="row">
            <div className="field" style={{ flex: 1 }}>
              <label>目标帧率 (FPS)</label>
              <input
                className="input"
                type="number"
                min={10}
                max={60}
                value={draft.target_fps}
                onChange={(e) => setDraft({ ...draft, target_fps: Number(e.target.value) || 30 })}
              />
            </div>
            <div className="field" style={{ flex: 1 }}>
              <label>目标码率 (Kbps)</label>
              <input
                className="input"
                type="number"
                min={500}
                max={15000}
                value={draft.bitrate_kbps}
                onChange={(e) => setDraft({ ...draft, bitrate_kbps: Number(e.target.value) || 2500 })}
              />
            </div>
          </div>

          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={draft.read_only}
              onChange={(e) => setDraft({ ...draft, read_only: e.target.checked })}
            />
            只读观看模式（禁止远端操控本机鼠标键盘）
          </label>

          <div className="row" style={{ justifyContent: "flex-end", marginTop: 18 }}>
            <button type="button" className="btn" onClick={onClose}>
              取消
            </button>
            <button type="submit" className="btn btn-primary" disabled={saving}>
              {saving ? "保存并重连中..." : "保存配置"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
