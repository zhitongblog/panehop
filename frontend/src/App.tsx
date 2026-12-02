import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  defaultBrowserSignalingURL,
  desktopAPI,
  isDesktopApp,
  type AppConfig,
  type HostState,
} from "./lib/bridge";
import { formatRoomId, RemoteSession, type StreamStats } from "./lib/webrtc";
import { ConnectCard } from "./components/ConnectCard";
import { GuideSection } from "./components/GuideSection";
import { HostCard } from "./components/HostCard";
import { RemoteStage } from "./components/RemoteStage";
import { SettingsModal } from "./components/SettingsModal";

const EMPTY_STATS: StreamStats = {
  connectionType: "CONNECTING",
  ipVersion: "-",
  rttMs: 0,
  fps: 0,
  bitrateMbps: 0,
};

export default function App() {
  const desktop = isDesktopApp();
  const [hostState, setHostState] = useState<HostState | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [webTab, setWebTab] = useState<"connect" | "guide">("connect");

  const [connecting, setConnecting] = useState(false);
  const [statusText, setStatusText] = useState("");
  const [errorText, setErrorText] = useState("");
  const [activeRoom, setActiveRoom] = useState("");
  const [remoteStream, setRemoteStream] = useState<MediaStream | null>(null);
  const [stats, setStats] = useState<StreamStats>(EMPTY_STATS);
  const sessionRef = useRef<RemoteSession | null>(null);

  const pollHostState = useCallback(async () => {
    const api = desktopAPI();
    if (!api) return;
    try {
      const st = await api.GetHostState();
      setHostState(st);
    } catch {
      // Ignore transient bridge errors
    }
  }, []);

  useEffect(() => {
    if (!desktop) return;
    pollHostState();
    const timer = window.setInterval(pollHostState, 2000);
    return () => clearInterval(timer);
  }, [desktop, pollHostState]);

  const handleRefreshPin = async () => {
    const api = desktopAPI();
    if (!api) return;
    const st = await api.RefreshPIN();
    setHostState(st);
  };

  const handleSaveConfig = async (cfg: AppConfig) => {
    const api = desktopAPI();
    if (!api) return;
    const st = await api.SaveConfig(cfg);
    setHostState(st);
  };

  const handleOpenPermission = async (kind: "screen" | "accessibility") => {
    const api = desktopAPI();
    if (!api) return;
    await api.OpenPrivacySettings(kind);
  };

  const handleConnect = async (params: {
    roomId: string;
    pin: string;
    signalingUrl: string;
    accessKey: string;
  }) => {
    setErrorText("");
    setConnecting(true);
    setStatusText("初始化连接...");
    setStats(EMPTY_STATS);
    setActiveRoom(formatRoomId(params.roomId));

    const customTurn = hostState?.config.custom_turn_url
      ? {
          url: hostState.config.custom_turn_url,
          username: hostState.config.custom_turn_user,
          credential: hostState.config.custom_turn_pass,
        }
      : undefined;

    const sess = new RemoteSession({
      signalingUrl: params.signalingUrl,
      accessKey: params.accessKey || hostState?.config.access_key || "",
      roomId: params.roomId,
      pin: params.pin,
      customTurn,
      onStream: (stream) => {
        setRemoteStream(stream);
        setConnecting(false);
      },
      onStats: (s) => setStats(s),
      onStateChange: (msg) => setStatusText(msg),
      onError: (err) => {
        setErrorText(err);
        setConnecting(false);
        setRemoteStream(null);
      },
      onClosed: () => {
        setConnecting(false);
        setRemoteStream(null);
        sessionRef.current = null;
      },
    });
    sessionRef.current = sess;
    await sess.start();
  };

  const handleDisconnect = () => {
    sessionRef.current?.close();
    sessionRef.current = null;
    setRemoteStream(null);
    setConnecting(false);
  };

  if (remoteStream && sessionRef.current) {
    return (
      <RemoteStage
        roomId={activeRoom}
        stream={remoteStream}
        session={sessionRef.current}
        stats={stats}
        onDisconnect={handleDisconnect}
      />
    );
  }

  const activeSignalingUrl = hostState?.signaling_url || defaultBrowserSignalingURL();

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">
          <img src="/logo.png" alt="PaneHop" className="brand-icon" style={{ objectFit: "cover" }} />
          <div>
            <h1>PaneHop</h1>
            <span>开源免费 · P2P/IPv6 优先 · 支持自建与免费中转</span>
          </div>
        </div>
        {desktop && hostState ? (
          <button className="btn" onClick={() => setSettingsOpen(true)}>
            ⚙️ 服务器与中转设置
          </button>
        ) : (
          <div className="row">
            <button
              className={`btn ${webTab === "connect" ? "btn-primary" : ""}`}
              onClick={() => setWebTab("connect")}
            >
              在线远控
            </button>
            <button
              className={`btn ${webTab === "guide" ? "btn-primary" : ""}`}
              onClick={() => setWebTab("guide")}
            >
              下载与 0 元教程
            </button>
            <a
              className="btn"
              href="https://github.com/zhitongblog/panehop/releases/latest"
              target="_blank"
              rel="noreferrer"
              style={{ textDecoration: "none" }}
            >
              ⬇️ 下载客户端
            </a>
            <a
              className="btn"
              href="https://github.com/zhitongblog/panehop"
              target="_blank"
              rel="noreferrer"
              style={{ textDecoration: "none" }}
            >
              GitHub
            </a>
          </div>
        )}
      </header>

      {desktop && hostState ? (
        <main className="grid-two">
          <HostCard
            state={hostState}
            onRefreshPin={handleRefreshPin}
            onOpenPermission={handleOpenPermission}
            onRefreshPermissions={pollHostState}
          />
          <ConnectCard
            defaultSignalingUrl={activeSignalingUrl}
            defaultAccessKey={hostState.config.access_key}
            showSignalingInput={false}
            connecting={connecting}
            statusText={statusText}
            errorText={errorText}
            onConnect={handleConnect}
          />
        </main>
      ) : webTab === "guide" ? (
        <main>
          <GuideSection />
        </main>
      ) : (
        <main>
          <div className="grid-single">
            <ConnectCard
              defaultSignalingUrl={activeSignalingUrl}
              showSignalingInput={true}
              connecting={connecting}
              statusText={statusText}
              errorText={errorText}
              onConnect={handleConnect}
            />
          </div>
          <GuideSection />
        </main>
      )}

      {settingsOpen && hostState && (
        <SettingsModal
          config={hostState.config}
          onSave={handleSaveConfig}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  );
}
