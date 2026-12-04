import React, { useState } from "react";
import { desktopAPI, type AppConfig, type HostState } from "../lib/bridge";

interface Props {
  config: AppConfig;
  onSave: (cfg: AppConfig) => Promise<void>;
  onImported?: (st: HostState) => void;
  onClose: () => void;
}

export const SettingsModal: React.FC<Props> = ({ config, onSave, onImported, onClose }) => {
  const [draft, setDraft] = useState<AppConfig>({
    keep_awake: true,
    privacy_screen: false,
    disconnect_action: "keep",
    ...config,
  });
  const [saving, setSaving] = useState(false);
  const [joinInput, setJoinInput] = useState("");
  const [joinFeedback, setJoinFeedback] = useState("");

  const handleCopyJoinLink = async () => {
    const api = desktopAPI();
    if (!api?.ExportJoinLink) return;
    const link = await api.ExportJoinLink();
    if (!link) {
      setJoinFeedback("请先关闭本地模式并保存公网信令地址后再生成入网码");
      return;
    }
    try {
      await navigator.clipboard.writeText(link);
      setJoinFeedback("已复制一键入网码！在新机器的设置里粘贴即可自动入网");
    } catch {
      setJoinFeedback(link);
    }
  };

  const handleApplyJoinLink = async () => {
    const api = desktopAPI();
    if (!api?.ApplyJoinLink || !joinInput.trim()) return;
    setSaving(true);
    setJoinFeedback("");
    try {
      const st = await api.ApplyJoinLink(joinInput.trim());
      setDraft({
        keep_awake: true,
        privacy_screen: false,
        disconnect_action: "keep",
        ...st.config,
      });
      setJoinInput("");
      setJoinFeedback("入网成功！已自动同步私有设备网配置");
      onImported?.(st);
    } catch (err) {
      setJoinFeedback(String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await onSave({
        ...draft,
        device_name: (draft.device_name || "").trim(),
        device_group: (draft.device_group || "").trim() || "默认分组",
        signaling_url: (draft.signaling_url || "").trim(),
        access_key: (draft.access_key || "").trim(),
        custom_turn_url: (draft.custom_turn_url || "").trim(),
        custom_turn_user: (draft.custom_turn_user || "").trim(),
        custom_turn_pass: (draft.custom_turn_pass || "").trim(),
        cf_turn_key_id: (draft.cf_turn_key_id || "").trim(),
        cf_turn_api_token: (draft.cf_turn_api_token || "").trim(),
        fixed_pin: (draft.fixed_pin || "").trim(),
        keep_awake: draft.keep_awake ?? true,
        privacy_screen: Boolean(draft.privacy_screen),
        disconnect_action: draft.disconnect_action || "keep",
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
          <div
            style={{
              background: "rgba(255,175,80,0.06)",
              border: "1px solid rgba(255,175,80,0.22)",
              borderRadius: 10,
              padding: "12px 14px",
              marginBottom: 14,
            }}
          >
            <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 8, color: "#ffaf50" }}>
              私有设备网 · 多机自动组网
            </div>
            <div className="row" style={{ marginBottom: 8 }}>
              <div className="field" style={{ flex: 1, marginBottom: 0 }}>
                <label>本机名称（自动同步到其他设备列表）</label>
                <input
                  className="input"
                  placeholder="例如：公司台式机 / MacBook"
                  value={draft.device_name || ""}
                  onChange={(e) => setDraft({ ...draft, device_name: e.target.value })}
                />
              </div>
              <div className="field" style={{ flex: 1, marginBottom: 0 }}>
                <label>所属分组</label>
                <input
                  className="input"
                  placeholder="办公室 / 家里 / 服务器"
                  value={draft.device_group || ""}
                  onChange={(e) => setDraft({ ...draft, device_group: e.target.value })}
                />
              </div>
            </div>
            <div className="row" style={{ gap: 8, alignItems: "center" }}>
              <button type="button" className="btn" onClick={handleCopyJoinLink}>
                📋 复制一键入网码
              </button>
              <input
                className="input"
                style={{ flex: 1 }}
                placeholder="新机器粘贴 panehop://join?... 一键加入"
                value={joinInput}
                onChange={(e) => setJoinInput(e.target.value)}
              />
              <button
                type="button"
                className="btn btn-primary"
                disabled={saving || !joinInput.trim()}
                onClick={handleApplyJoinLink}
              >
                加入
              </button>
            </div>
            {joinFeedback && (
              <div style={{ fontSize: 12, color: "#ffaf50", marginTop: 6, wordBreak: "break-all" }}>
                {joinFeedback}
              </div>
            )}
          </div>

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

          <hr style={{ border: "none", borderTop: "1px solid var(--border)", margin: "14px 0" }} />

          <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>
            本机屏幕与电源控制（作为被控端时）
          </div>

          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={draft.keep_awake ?? true}
              onChange={(e) => setDraft({ ...draft, keep_awake: e.target.checked })}
            />
            远控期间保持屏幕常亮（防止被控中途自动息屏/休眠）
          </label>

          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={Boolean(draft.privacy_screen)}
              onChange={(e) => setDraft({ ...draft, privacy_screen: e.target.checked })}
            />
            被控时默认开启隐私黑屏（物理显示器变黑防窥，远端画面不受影响）
          </label>

          <div className="field" style={{ marginTop: 8 }}>
            <label>远控断开后屏幕行为</label>
            <select
              className="input"
              value={draft.disconnect_action || "keep"}
              onChange={(e) =>
                setDraft({
                  ...draft,
                  disconnect_action: e.target.value as "keep" | "lock" | "sleep_display",
                })
              }
            >
              <option value="keep">保持原状（默认，绝不自动关闭远端屏幕）</option>
              <option value="lock">断开后自动锁屏</option>
              <option value="sleep_display">断开后关闭显示器</option>
            </select>
          </div>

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
