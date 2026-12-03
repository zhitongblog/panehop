import React, { useEffect, useState } from "react";
import { formatRoomId } from "../lib/webrtc";

interface Props {
  defaultSignalingUrl: string;
  defaultAccessKey?: string;
  prefillRoomId?: string;
  showSignalingInput: boolean;
  connecting: boolean;
  statusText: string;
  errorText: string;
  onConnect: (params: {
    roomId: string;
    pin: string;
    signalingUrl: string;
    accessKey: string;
    rememberPin: boolean;
  }) => void;
}

export const ConnectCard: React.FC<Props> = ({
  defaultSignalingUrl,
  defaultAccessKey = "",
  prefillRoomId = "",
  showSignalingInput,
  connecting,
  statusText,
  errorText,
  onConnect,
}) => {
  const [roomId, setRoomId] = useState("");
  const [pin, setPin] = useState("");
  const [rememberPin, setRememberPin] = useState(true);
  const [signalingUrl, setSignalingUrl] = useState(defaultSignalingUrl);
  const [accessKey, setAccessKey] = useState(defaultAccessKey);
  const [showAdvanced, setShowAdvanced] = useState(false);

  useEffect(() => {
    if (prefillRoomId) {
      setRoomId(formatRoomId(prefillRoomId));
      setPin("");
    }
  }, [prefillRoomId]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!roomId.trim() || !pin.trim()) return;
    onConnect({
      roomId: roomId.trim(),
      pin: pin.trim(),
      signalingUrl: (signalingUrl || defaultSignalingUrl).trim(),
      accessKey: (accessKey || defaultAccessKey).trim(),
      rememberPin,
    });
  };

  return (
    <div className="card">
      <div className="card-header">
        <div className="card-title">控制远程设备</div>
        <span className="badge">IPv6 / P2P 优先</span>
      </div>

      {errorText && <div className="error-banner">{errorText}</div>}

      <form onSubmit={handleSubmit}>
        <div className="field">
          <label>对方设备码（9 位数字）</label>
          <input
            className="input"
            placeholder="例如：482-910-374"
            value={roomId}
            onChange={(e) => setRoomId(formatRoomId(e.target.value))}
            disabled={connecting}
          />
        </div>

        <div className="field">
          <label>访问密码</label>
          <input
            className="input"
            type="password"
            placeholder="输入对方显示的访问密码"
            value={pin}
            onChange={(e) => setPin(e.target.value)}
            disabled={connecting}
          />
        </div>

        <label className="checkbox-row" style={{ marginTop: -4, marginBottom: 12 }}>
          <input
            type="checkbox"
            checked={rememberPin}
            onChange={(e) => setRememberPin(e.target.checked)}
            disabled={connecting}
          />
          记住密码并保存到历史记录（下次一键直连）
        </label>

        {showSignalingInput && (
          <div style={{ marginBottom: 14 }}>
            <button
              type="button"
              className="btn"
              style={{ fontSize: 12, padding: "5px 10px" }}
              onClick={() => setShowAdvanced((v) => !v)}
            >
              {showAdvanced ? "收起自定义服务器" : "自定义信令服务器"}
            </button>
            {showAdvanced && (
              <>
                <div className="field" style={{ marginTop: 10 }}>
                  <label>信令 WebSocket 地址</label>
                  <input
                    className="input"
                    value={signalingUrl}
                    onChange={(e) => setSignalingUrl(e.target.value)}
                    placeholder="wss://panehop-signal.xxx.workers.dev/ws"
                  />
                </div>
                <div className="field">
                  <label>服务器访问密钥 Access Key（若服务端开启了防盗用保护）</label>
                  <input
                    className="input"
                    type="password"
                    value={accessKey}
                    onChange={(e) => setAccessKey(e.target.value)}
                    placeholder="可选"
                  />
                </div>
              </>
            )}
          </div>
        )}

        <button
          type="submit"
          className="btn btn-primary btn-full"
          disabled={connecting || !roomId.trim() || !pin.trim()}
        >
          {connecting ? statusText || "连接中..." : "发起远程控制"}
        </button>
      </form>

      <div className="hint">
        支持 Windows / macOS 互控及浏览器免安装直控。端到端 WebRTC DTLS/SRTP 加密，默认优先 P2P/IPv6 直连，打洞失败自动切换免费中转。
      </div>
    </div>
  );
};
