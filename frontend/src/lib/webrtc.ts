export interface StreamStats {
  connectionType: "P2P" | "TURN" | "CONNECTING";
  ipVersion: "IPv6" | "IPv4" | "-";
  rttMs: number;
  fps: number;
  bitrateMbps: number;
}

export interface ConnectOptions {
  signalingUrl: string;
  accessKey?: string;
  roomId: string;
  pin: string;
  customTurn?: {
    url: string;
    username?: string;
    credential?: string;
  };
  onStream: (stream: MediaStream) => void;
  onStats: (stats: StreamStats) => void;
  onStateChange: (state: string) => void;
  onClipboard?: (text: string) => void;
  onError: (err: string) => void;
  onClosed: () => void;
}

export function normalizeRoomId(raw: string): string {
  return raw.trim().replace(/[-\s]/g, "");
}

export function formatRoomId(raw: string): string {
  const c = normalizeRoomId(raw);
  if (c.length === 9) {
    return `${c.slice(0, 3)}-${c.slice(3, 6)}-${c.slice(6, 9)}`;
  }
  return c;
}

// Pure-JS SHA-256 fallback so HTTP LAN connections (non-secure context where crypto.subtle is unavailable) still work.
function sha256Fallback(ascii: string): string {
  const rightRotate = (value: number, amount: number) => (value >>> amount) | (value << (32 - amount));
  const maxWord = Math.pow(2, 32);
  let result = "";
  const words: number[] = [];
  const asciiBitLength = ascii.length * 8;

  const hash: number[] = [];
  const k: number[] = [];
  let primeCounter = 0;
  const isComposite: Record<number, boolean> = {};
  for (let candidate = 2; primeCounter < 64; candidate++) {
    if (!isComposite[candidate]) {
      for (let i = 0; i < 313; i += candidate) isComposite[i] = true;
      hash[primeCounter] = (Math.pow(candidate, 0.5) * maxWord) | 0;
      k[primeCounter++] = (Math.pow(candidate, 1 / 3) * maxWord) | 0;
    }
  }

  let msg = ascii + "\x80";
  while ((msg.length % 64) - 56) msg += "\x00";
  for (let i = 0; i < msg.length; i++) {
    const j = msg.charCodeAt(i);
    words[i >> 2] |= j << (((3 - i) % 4) * 8);
  }
  words[words.length] = (asciiBitLength / maxWord) | 0;
  words[words.length] = asciiBitLength;

  for (let j = 0; j < words.length; ) {
    const w = words.slice(j, (j += 16));
    const oldHash = hash.slice(0);
    for (let i = 0; i < 64; i++) {
      const w15 = w[i - 15],
        w2 = w[i - 2];
      const a = hash[0],
        e = hash[4];
      const temp1 =
        hash[7] +
        (rightRotate(e, 6) ^ rightRotate(e, 11) ^ rightRotate(e, 25)) +
        ((e & hash[5]) ^ (~e & hash[6])) +
        k[i] +
        (w[i] =
          i < 16
            ? w[i]
            : (w[i - 16] +
                (rightRotate(w15, 7) ^ rightRotate(w15, 18) ^ (w15 >>> 3)) +
                w[i - 7] +
                (rightRotate(w2, 17) ^ rightRotate(w2, 19) ^ (w2 >>> 10))) |
              0);
      const temp2 =
        (rightRotate(a, 2) ^ rightRotate(a, 13) ^ rightRotate(a, 22)) +
        ((a & hash[1]) ^ (a & hash[2]) ^ (hash[1] & hash[2]));
      hash[7] = hash[6];
      hash[6] = hash[5];
      hash[5] = hash[4];
      hash[4] = (hash[3] + temp1) | 0;
      hash[3] = hash[2];
      hash[2] = hash[1];
      hash[1] = hash[0];
      hash[0] = (temp1 + temp2) | 0;
    }
    for (let i = 0; i < 8; i++) hash[i] = (hash[i] + oldHash[i]) | 0;
  }

  for (let i = 0; i < 8; i++) {
    for (let j = 3; j + 1; j--) {
      const b = (hash[i] >> (j * 8)) & 255;
      result += (b < 16 ? "0" : "") + b.toString(16);
    }
  }
  return result;
}

export async function hashPin(roomId: string, pin: string): Promise<string> {
  const input = `${normalizeRoomId(roomId)}:${pin.trim()}`;
  if (window.crypto?.subtle) {
    const enc = new TextEncoder().encode(input);
    const digest = await window.crypto.subtle.digest("SHA-256", enc);
    return Array.from(new Uint8Array(digest))
      .map((b) => b.toString(16).padStart(2, "0"))
      .join("");
  }
  return sha256Fallback(input);
}

function wsToHttpOrigin(wsUrl: string): string {
  const trimmed = wsUrl.trim();
  try {
    const parsed = new URL(trimmed);
    const proto = parsed.protocol === "wss:" ? "https:" : parsed.protocol === "ws:" ? "http:" : parsed.protocol;
    return `${proto}//${parsed.host}`;
  } catch {
    return trimmed
      .replace(/^wss:\/\//, "https://")
      .replace(/^ws:\/\//, "http://")
      .replace(/\?.*$/, "")
      .replace(/\/ws\/?$/, "")
      .replace(/\/$/, "");
  }
}

function appendAccessKey(rawUrl: string, key?: string): string {
  const k = (key ?? "").trim();
  if (!k) return rawUrl;
  try {
    const u = new URL(rawUrl);
    u.searchParams.set("key", k);
    return u.toString();
  } catch {
    return rawUrl;
  }
}

async function fetchIceServers(opts: ConnectOptions): Promise<RTCIceServer[]> {
  const defaults: RTCIceServer[] = [
    { urls: ["stun:stun.cloudflare.com:3478"] },
    { urls: ["stun:stun.l.google.com:19302"] },
  ];
  let servers = [...defaults];

  try {
    const iceUrl = appendAccessKey(`${wsToHttpOrigin(opts.signalingUrl)}/api/ice-servers`, opts.accessKey);
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 5000);
    let resp: Response;
    try {
      resp = await fetch(iceUrl, { signal: controller.signal });
    } finally {
      window.clearTimeout(timer);
    }
    if (resp.ok) {
      const data = (await resp.json()) as { iceServers?: RTCIceServer[] };
      if (Array.isArray(data.iceServers) && data.iceServers.length > 0) {
        servers = data.iceServers;
      }
    }
  } catch {
    // Fallback cleanly to free STUN servers
  }

  if (opts.customTurn?.url) {
    servers.push({
      urls: [opts.customTurn.url],
      username: opts.customTurn.username || undefined,
      credential: opts.customTurn.credential || undefined,
    });
  }
  return servers;
}

export class RemoteSession {
  private ws: WebSocket | null = null;
  private pc: RTCPeerConnection | null = null;
  private dc: RTCDataChannel | null = null;
  private videoReceiver: RTCRtpReceiver | null = null;
  private statsTimer: number | null = null;
  private wsPingTimer: number | null = null;
  private disconnectGraceTimer: number | null = null;
  private reconnectTimer: number | null = null;
  private lastBytes = 0;
  private lastTs = 0;
  private zeroFpsStreak = 0;
  private lastSelfHealTs = 0;
  private closed = false;
  private hasConnectedOnce = false;
  private reconnectAttempts = 0;
  private activePolicy: RTCIceTransportPolicy = "all";
  private pendingCandidates: RTCIceCandidateInit[] = [];
  private remoteSet = false;
  private iceServers: RTCIceServer[] = [];
  private retriedRelay = false;

  constructor(private opts: ConnectOptions) {}

  async start(): Promise<void> {
    this.opts.onStateChange("正在获取网络路由与免费中转配置...");
    this.iceServers = await fetchIceServers(this.opts);
    if (this.closed) return;
    await this.connectAttempt("all");
  }

  private countTurnServers(): number {
    return this.iceServers.filter((s) => {
      const urls = Array.isArray(s.urls) ? s.urls : [s.urls];
      return urls.some((u) => u.startsWith("turn:") || u.startsWith("turns:"));
    }).length;
  }

  private clearReconnectTimers() {
    if (this.disconnectGraceTimer !== null) {
      clearTimeout(this.disconnectGraceTimer);
      this.disconnectGraceTimer = null;
    }
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  private cleanupTransport() {
    if (this.statsTimer !== null) {
      clearInterval(this.statsTimer);
      this.statsTimer = null;
    }
    if (this.wsPingTimer !== null) {
      clearInterval(this.wsPingTimer);
      this.wsPingTimer = null;
    }
    if (this.disconnectGraceTimer !== null) {
      clearTimeout(this.disconnectGraceTimer);
      this.disconnectGraceTimer = null;
    }
    try {
      this.dc?.close();
    } catch {}
    try {
      this.pc?.close();
    } catch {}
    try {
      this.ws?.close();
    } catch {}
    this.dc = null;
    this.pc = null;
    this.ws = null;
    this.videoReceiver = null;
    this.lastBytes = 0;
    this.lastTs = 0;
    this.zeroFpsStreak = 0;
    this.pendingCandidates = [];
    this.remoteSet = false;
  }

  private scheduleReconnect(reason: string): boolean {
    if (this.closed || this.reconnectTimer !== null) return false;
    const maxAttempts = 4;
    if (this.reconnectAttempts >= maxAttempts) {
      return false;
    }
    this.reconnectAttempts++;
    const delays = [1500, 3000, 6000, 10000];
    const delayMs = delays[Math.min(this.reconnectAttempts - 1, delays.length - 1)];
    this.opts.onStateChange(
      `${reason}，${Math.round(delayMs / 1000)}秒后自动重连 (${this.reconnectAttempts}/${maxAttempts})...`
    );
    this.cleanupTransport();
    this.reconnectTimer = window.setTimeout(async () => {
      this.reconnectTimer = null;
      if (this.closed) return;
      this.iceServers = await fetchIceServers(this.opts);
      if (this.closed) return;
      await this.connectAttempt(this.activePolicy);
    }, delayMs);
    return true;
  }

  private applyReceiverBufferHint(delaySeconds: number) {
    const recv = this.videoReceiver as (RTCRtpReceiver & {
      playoutDelayHint?: number;
      jitterBufferTarget?: number;
    }) | null;
    if (!recv) return;
    try {
      if ("playoutDelayHint" in recv) recv.playoutDelayHint = delaySeconds;
      if ("jitterBufferTarget" in recv) recv.jitterBufferTarget = Math.round(delaySeconds * 1000);
    } catch {
      // Ignore on browsers that restrict playoutDelayHint
    }
  }

  private async connectAttempt(policy: RTCIceTransportPolicy): Promise<void> {
    if (this.closed) return;
    this.activePolicy = policy;
    this.cleanupTransport();

    const turnCount = this.countTurnServers();
    const localCounts = { host: 0, srflx: 0, relay: 0 };
    const remoteCounts = { host: 0, srflx: 0, relay: 0 };
    const countCand = (candStr: string | undefined, bucket: { host: number; srflx: number; relay: number }) => {
      if (!candStr) return;
      if (candStr.includes(" typ relay")) bucket.relay++;
      else if (candStr.includes(" typ srflx")) bucket.srflx++;
      else if (candStr.includes(" typ host")) bucket.host++;
    };

    const pc = new RTCPeerConnection({
      iceServers: this.iceServers,
      iceTransportPolicy: policy,
    });
    this.pc = pc;

    pc.ontrack = (ev) => {
      if (ev.track.kind === "video") {
        this.videoReceiver = ev.receiver;
        // Start with minimal jitter buffer for P2P; relax slightly if TURN relay is active.
        this.applyReceiverBufferHint(policy === "relay" ? 0.04 : 0);
      }

      if (ev.streams && ev.streams[0]) {
        this.opts.onStream(ev.streams[0]);
      } else {
        const s = new MediaStream([ev.track]);
        this.opts.onStream(s);
      }
    };

    pc.ondatachannel = (ev) => {
      this.dc = ev.channel;
      this.dc.onopen = () => {
        this.requestKeyframe();
      };
      this.dc.onmessage = (msgEv) => {
        try {
          const parsed = JSON.parse(String(msgEv.data)) as { t?: string; text?: string };
          if (parsed.t === "clipboard_set" && typeof parsed.text === "string" && parsed.text.length > 0) {
            this.opts.onClipboard?.(parsed.text);
          }
        } catch {
          // Ignore malformed control packets
        }
      };
    };

    pc.onicecandidate = (ev) => {
      if (ev.candidate && this.ws?.readyState === WebSocket.OPEN) {
        countCand(ev.candidate.candidate, localCounts);
        this.ws.send(
          JSON.stringify({
            type: "ice_candidate",
            payload: ev.candidate.toJSON(),
          })
        );
      }
    };

    const handleFailure = () => {
      if (this.closed || this.pc !== pc) return;
      // Auto-retry once in pure relay mode when TURN is available (avoids WebKit/TURN CreatePermission 403 on private 10.x IPs).
      if (policy === "all" && !this.retriedRelay && turnCount > 0) {
        this.retriedRelay = true;
        this.opts.onStateChange("直连受阻，正在自动切换纯 TURN 中转通道...");
        void this.connectAttempt("relay");
        return;
      }
      if (this.hasConnectedOnce && this.scheduleReconnect("连接中断")) {
        return;
      }
      const diag = `mode=${policy} TURN=${turnCount} 本地(h:${localCounts.host}/s:${localCounts.srflx}/r:${localCounts.relay}) 远端(h:${remoteCounts.host}/s:${remoteCounts.srflx}/r:${remoteCounts.relay}) ICE=${pc.iceConnectionState}`;
      this.opts.onError(`WebRTC 连接失败（${diag}）`);
    };

    pc.onconnectionstatechange = () => {
      if (this.pc !== pc) return;
      const st = pc.connectionState ?? "closed";
      if (st === "connected") {
        this.hasConnectedOnce = true;
        this.reconnectAttempts = 0;
        if (this.disconnectGraceTimer !== null) {
          clearTimeout(this.disconnectGraceTimer);
          this.disconnectGraceTimer = null;
        }
        this.opts.onStateChange("已连接");
        this.startStatsLoop();
      } else if (st === "failed") {
        handleFailure();
      } else if (st === "disconnected") {
        this.opts.onStateChange("网络波动，正在尝试恢复连接...");
        if (this.disconnectGraceTimer === null) {
          this.disconnectGraceTimer = window.setTimeout(() => {
            this.disconnectGraceTimer = null;
            if (this.closed || this.pc !== pc) return;
            if (pc.connectionState !== "connected") {
              if (!this.scheduleReconnect("网络中断")) {
                this.opts.onStateChange("连接已断开");
              }
            }
          }, 4000);
        }
      } else if (st === "closed") {
        this.opts.onStateChange("连接已断开");
      }
    };

    pc.oniceconnectionstatechange = () => {
      if (this.pc !== pc) return;
      if (pc.iceConnectionState === "failed") {
        handleFailure();
      }
    };

    this.opts.onStateChange(
      policy === "relay" ? "正在通过 Cloudflare TURN 建立加密中转..." : "正在连接信令服务器..."
    );
    const pinHash = await hashPin(this.opts.roomId, this.opts.pin);
    if (this.closed || this.pc !== pc) return;

    const ws = new WebSocket(appendAccessKey(this.opts.signalingUrl, this.opts.accessKey));
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      this.opts.onStateChange("正在校验设备码与访问密码...");
      ws.send(
        JSON.stringify({
          type: "viewer_join",
          room_id: normalizeRoomId(this.opts.roomId),
          pin_hash: pinHash,
        })
      );
      if (this.wsPingTimer !== null) {
        clearInterval(this.wsPingTimer);
      }
      this.wsPingTimer = window.setInterval(() => {
        if (this.ws === ws && ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ type: "ping" }));
        }
      }, 20000);
    };

    ws.onerror = () => {
      if (this.ws !== ws) return;
      // Once WebRTC media/control is connected, signaling WS is no longer needed.
      if (this.pc === pc && pc.connectionState === "connected") {
        return;
      }
      if (this.hasConnectedOnce && this.scheduleReconnect("信令连接中断")) {
        return;
      }
      this.opts.onError(`无法连接到信令服务器: ${this.opts.signalingUrl}`);
    };

    ws.onmessage = async (event) => {
      if (this.ws !== ws || this.pc !== pc) return;
      let msg: { type: string; payload?: unknown; error?: string };
      try {
        msg = JSON.parse(String(event.data));
      } catch {
        return;
      }

      if (msg.type === "error") {
        this.opts.onError(msg.error || "连接被拒绝");
        this.close();
        return;
      }

      if (msg.type === "peer_left") {
        // Ignore transient signaling WS blips on the host while WebRTC media is actively connected.
        if (this.pc === pc && pc.connectionState === "connected") {
          return;
        }
        if (this.hasConnectedOnce && this.scheduleReconnect("被控端暂时离线")) {
          return;
        }
        this.opts.onError("被控端已断开连接");
        this.close();
        return;
      }

      if (msg.type === "offer" && msg.payload && this.pc === pc) {
        this.opts.onStateChange(
          policy === "relay" ? "正在建立 TURN 加密中转通道..." : "正在建立 P2P 加密通道..."
        );
        const offer = msg.payload as RTCSessionDescriptionInit;
        await pc.setRemoteDescription(offer);
        this.remoteSet = true;
        for (const c of this.pendingCandidates) {
          await pc.addIceCandidate(c).catch(() => {});
        }
        this.pendingCandidates = [];

        const answer = await pc.createAnswer();
        await pc.setLocalDescription(answer);
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(
            JSON.stringify({
              type: "answer",
              payload: { type: answer.type, sdp: answer.sdp },
            })
          );
        }
      }

      if (msg.type === "ice_candidate" && msg.payload && this.pc === pc) {
        const cand = msg.payload as RTCIceCandidateInit;
        countCand(cand.candidate, remoteCounts);
        // On pure relay retry, ignore private/host candidates so Cloudflare TURN never hits CreatePermission 403.
        if (policy === "relay" && cand.candidate && !cand.candidate.includes(" typ relay")) {
          return;
        }
        if (!this.remoteSet) {
          this.pendingCandidates.push(cand);
        } else {
          await pc.addIceCandidate(cand).catch(() => {});
        }
      }
    };
  }

  sendControl(payload: Record<string, unknown>) {
    if (this.dc && this.dc.readyState === "open") {
      this.dc.send(JSON.stringify(payload));
    }
  }

  requestKeyframe() {
    this.sendControl({ t: "request_keyframe" });
  }

  sendClipboard(text: string) {
    if (!text) return;
    this.sendControl({ t: "clipboard_set", text });
  }

  private startStatsLoop() {
    if (this.statsTimer !== null) return;
    const poll = async () => {
      if (!this.pc) return;
      try {
        const report = await this.pc.getStats();
        let connectionType: StreamStats["connectionType"] = "CONNECTING";
        let ipVersion: StreamStats["ipVersion"] = "-";
        let rttMs = 0;
        let fps = 0;
        let bitrateMbps = 0;

        const candidates = new Map<string, { candidateType?: string; address?: string; ip?: string }>();
        report.forEach((stat) => {
          if (stat.type === "local-candidate" || stat.type === "remote-candidate") {
            candidates.set(stat.id, stat);
          }
        });

        report.forEach((stat) => {
          if (stat.type === "candidate-pair" && stat.state === "succeeded" && (stat.nominated || stat.selected)) {
            rttMs = Math.round((stat.currentRoundTripTime ?? 0) * 1000);
            const local = candidates.get(stat.localCandidateId);
            const remote = candidates.get(stat.remoteCandidateId);
            const isRelay = local?.candidateType === "relay" || remote?.candidateType === "relay";
            connectionType = isRelay ? "TURN" : "P2P";
            const addr = remote?.address || remote?.ip || local?.address || local?.ip || "";
            if (addr.includes(":")) ipVersion = "IPv6";
            else if (addr.includes(".")) ipVersion = "IPv4";
          }
          if (stat.type === "inbound-rtp" && stat.kind === "video") {
            fps = Math.round(stat.framesPerSecond ?? 0);
            const bytes = stat.bytesReceived ?? 0;
            const now = stat.timestamp ?? performance.now();
            if (this.lastTs > 0 && now > this.lastTs) {
              const dtSec = (now - this.lastTs) / 1000;
              bitrateMbps = Number((((bytes - this.lastBytes) * 8) / dtSec / 1_000_000).toFixed(2));
            }
            this.lastBytes = bytes;
            this.lastTs = now;
          }
        });

        const isTurn = (connectionType as StreamStats["connectionType"]) === "TURN";
        this.applyReceiverBufferHint(isTurn || rttMs > 60 ? 0.04 : 0);

        if (this.pc?.connectionState === "connected") {
          if (fps === 0) {
            this.zeroFpsStreak++;
            const nowMs = Date.now();
            if (this.zeroFpsStreak >= 3 && nowMs - this.lastSelfHealTs > 10000) {
              this.lastSelfHealTs = nowMs;
              this.zeroFpsStreak = 0;
              this.requestKeyframe();
            }
          } else {
            this.zeroFpsStreak = 0;
          }
        }

        this.opts.onStats({ connectionType, ipVersion, rttMs, fps, bitrateMbps });
      } catch {
        // Ignore transient stats errors
      }
    };
    void poll();
    this.statsTimer = window.setInterval(poll, 1000);
  }

  close() {
    if (this.closed) return;
    this.closed = true;
    this.clearReconnectTimers();
    this.cleanupTransport();
    this.opts.onClosed();
  }
}
