import { DurableObject } from "cloudflare:workers";

export interface Env {
  ROOMS: DurableObjectNamespace<PaneHopRoomHub>;
  ASSETS?: Fetcher;
  ACCESS_KEY?: string;
  CF_TURN_KEY_ID?: string;
  CF_TURN_API_TOKEN?: string;
}

interface SignalingMessage {
  type: string;
  room_id?: string;
  peer_id?: string;
  target_id?: string;
  pin_hash?: string;
  payload?: unknown;
  error?: string;
}

interface HostMeta {
  name?: string;
  os?: string;
  group?: string;
  version?: string;
  local_ip?: string;
}

interface StoredDevice {
  room_id: string;
  name: string;
  os: string;
  group: string;
  version: string;
  local_ip: string;
  last_seen: number;
}

interface SessionMeta {
  id: string;
  role: "host" | "viewer" | "";
  roomId: string;
  pinHash?: string;
}

const CORS_HEADERS: Record<string, string> = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, POST, DELETE, OPTIONS",
  "Access-Control-Allow-Headers": "Content-Type, Authorization",
};

function normalizeRoomId(raw?: string): string {
  return (raw ?? "").trim().replace(/[-\s]/g, "");
}

function isAuthorized(request: Request, env: Env): boolean {
  const expected = (env.ACCESS_KEY ?? "").trim();
  if (!expected) return true;
  const url = new URL(request.url);
  const queryKey = (url.searchParams.get("key") ?? "").trim();
  if (queryKey === expected) return true;
  const auth = request.headers.get("Authorization") ?? "";
  if (auth.startsWith("Bearer ") && auth.slice(7).trim() === expected) return true;
  return false;
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    if (request.method === "OPTIONS") {
      return new Response(null, { status: 204, headers: CORS_HEADERS });
    }

    const url = new URL(request.url);

    if (url.pathname === "/healthz") {
      return Response.json(
        { ok: true, service: "panehop-cf-signal", protected: Boolean(env.ACCESS_KEY) },
        { headers: CORS_HEADERS }
      );
    }

    if (url.pathname === "/api/ice-servers") {
      if (!isAuthorized(request, env)) {
        return Response.json(
          { error: "unauthorized: invalid or missing access key" },
          { status: 401, headers: CORS_HEADERS }
        );
      }
      return handleIceServers(env);
    }

    if (url.pathname === "/api/presence" || url.pathname === "/api/devices") {
      if (!isAuthorized(request, env)) {
        return Response.json(
          { error: "unauthorized: invalid or missing access key" },
          { status: 401, headers: CORS_HEADERS }
        );
      }
      const id = env.ROOMS.idFromName("global-hub");
      const stub = env.ROOMS.get(id);
      return stub.fetch(request);
    }

    if (url.pathname === "/ws") {
      if (!isAuthorized(request, env)) {
        return new Response("Unauthorized: invalid or missing access key", {
          status: 401,
          headers: CORS_HEADERS,
        });
      }
      if (request.headers.get("Upgrade") !== "websocket") {
        return new Response("Expected WebSocket upgrade", { status: 426 });
      }
      const id = env.ROOMS.idFromName("global-hub");
      const stub = env.ROOMS.get(id);
      return stub.fetch(request);
    }

    if (env.ASSETS) {
      return env.ASSETS.fetch(request);
    }

    return new Response("PaneHop Signaling Worker is running. Connect via /ws", {
      status: 200,
      headers: { "Content-Type": "text/plain", ...CORS_HEADERS },
    });
  },
};

async function handleIceServers(env: Env): Promise<Response> {
  const defaultStun = [{ urls: ["stun:stun.cloudflare.com:3478"] }];

  if (!env.CF_TURN_KEY_ID || !env.CF_TURN_API_TOKEN) {
    return Response.json(
      {
        iceServers: [
          ...defaultStun,
          { urls: ["stun:stun.l.google.com:19302"] },
        ],
      },
      { headers: CORS_HEADERS }
    );
  }

  try {
    const resp = await fetch(
      `https://rtc.live.cloudflare.com/v1/turn/keys/${env.CF_TURN_KEY_ID}/credentials/generate-ice-servers`,
      {
        method: "POST",
        headers: {
          Authorization: `Bearer ${env.CF_TURN_API_TOKEN}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ ttl: 86400 }),
      }
    );
    if (!resp.ok) {
      return Response.json({ iceServers: defaultStun }, { headers: CORS_HEADERS });
    }
    const data = (await resp.json()) as {
      iceServers?: Array<{ urls?: string | string[]; username?: string; credential?: string }>;
    };

    // Keep only 1 UDP TURN (3478) + 1 TLS-443 TURN to avoid candidate pair explosion
    // (6 TURN URLs x 6 TURN URLs = 100+ relay pairs that cause 15-20s ICE timeouts).
    const trimmedTurn = (data.iceServers ?? [])
      .filter((s) => Boolean(s.username && s.credential))
      .map((s) => {
        const list = Array.isArray(s.urls) ? s.urls : s.urls ? [s.urls] : [];
        const preferred = list.filter(
          (u) =>
            u === "turn:turn.cloudflare.com:3478?transport=udp" ||
            u === "turns:turn.cloudflare.com:443?transport=tcp"
        );
        return {
          urls: preferred.length > 0 ? preferred : list.slice(0, 2),
          username: s.username,
          credential: s.credential,
        };
      });

    return Response.json(
      { iceServers: [...defaultStun, ...trimmedTurn] },
      { headers: CORS_HEADERS }
    );
  } catch {
    return Response.json({ iceServers: defaultStun }, { headers: CORS_HEADERS });
  }
}

export class PaneHopRoomHub extends DurableObject<Env> {
  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/api/presence") {
      const idsParam = url.searchParams.get("ids") ?? "";
      const ids = idsParam
        .split(",")
        .map((s) => normalizeRoomId(s))
        .filter(Boolean);
      const online: Record<string, boolean> = {};
      for (const id of ids) {
        online[id] = Boolean(this.findHost(id));
      }
      return Response.json({ online }, { headers: CORS_HEADERS });
    }

    if (url.pathname === "/api/devices") {
      if (request.method === "DELETE") {
        const roomId = normalizeRoomId(url.searchParams.get("id") ?? "");
        if (roomId) {
          await this.ctx.storage.delete(`dev:${roomId}`);
        }
        return Response.json({ ok: true }, { headers: CORS_HEADERS });
      }
      const entries = await this.ctx.storage.list<StoredDevice>({ prefix: "dev:" });
      const devices: Array<StoredDevice & { online: boolean }> = [];
      for (const dev of entries.values()) {
        devices.push({
          ...dev,
          online: Boolean(this.findHost(dev.room_id)),
        });
      }
      // Also include any currently online host that hasn't been persisted yet
      for (const sock of this.ctx.getWebSockets()) {
        const m = this.getMeta(sock);
        if (m.role === "host" && m.roomId && !devices.some((d) => d.room_id === m.roomId)) {
          devices.push({
            room_id: m.roomId,
            name: "",
            os: "",
            group: "",
            version: "",
            local_ip: "",
            last_seen: Date.now(),
            online: true,
          });
        }
      }
      devices.sort((a, b) => Number(b.online) - Number(a.online) || b.last_seen - a.last_seen);
      return Response.json({ devices }, { headers: CORS_HEADERS });
    }

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);

    const meta: SessionMeta = {
      id: crypto.randomUUID(),
      role: "",
      roomId: "",
      pinHash: "",
    };
    this.ctx.acceptWebSocket(server);
    server.serializeAttachment(meta);

    return new Response(null, { status: 101, webSocket: client });
  }

  private getMeta(ws: WebSocket): SessionMeta {
    return (ws.deserializeAttachment() as SessionMeta) ?? { id: "", role: "", roomId: "" };
  }

  private setMeta(ws: WebSocket, meta: SessionMeta) {
    ws.serializeAttachment(meta);
  }

  private send(ws: WebSocket, msg: SignalingMessage) {
    try {
      ws.send(JSON.stringify(msg));
    } catch {
      // Ignore closed socket
    }
  }

  async webSocketMessage(ws: WebSocket, raw: string | ArrayBuffer) {
    if (typeof raw !== "string") return;
    let msg: SignalingMessage;
    try {
      msg = JSON.parse(raw) as SignalingMessage;
    } catch {
      this.send(ws, { type: "error", error: "invalid JSON" });
      return;
    }

    const meta = this.getMeta(ws);

    switch (msg.type) {
      case "ping":
        this.send(ws, { type: "pong" });
        return;

      case "host_register": {
        const roomId = normalizeRoomId(msg.room_id);
        if (!roomId || !msg.pin_hash) {
          this.send(ws, { type: "error", error: "room_id and pin_hash are required" });
          return;
        }
        // Close any previous host in the same room.
        for (const sock of this.ctx.getWebSockets()) {
          if (sock === ws) continue;
          const other = this.getMeta(sock);
          if (other.roomId === roomId && other.role === "host") {
            try {
              sock.close(1000, "replaced by new host");
            } catch {}
          }
        }
        meta.role = "host";
        meta.roomId = roomId;
        meta.pinHash = msg.pin_hash;
        this.setMeta(ws, meta);

        // Persist device metadata into Durable Object storage for zero-config multi-device fleet discovery.
        const rawMeta = (msg.payload && typeof msg.payload === "object" ? msg.payload : {}) as HostMeta;
        const prev = await this.ctx.storage.get<StoredDevice>(`dev:${roomId}`);
        const record: StoredDevice = {
          room_id: roomId,
          name: (rawMeta.name ?? prev?.name ?? "").trim(),
          os: (rawMeta.os ?? prev?.os ?? "").trim(),
          group: (rawMeta.group ?? prev?.group ?? "").trim(),
          version: (rawMeta.version ?? prev?.version ?? "").trim(),
          local_ip: (rawMeta.local_ip ?? prev?.local_ip ?? "").trim(),
          last_seen: Date.now(),
        };
        await this.ctx.storage.put(`dev:${roomId}`, record);

        this.send(ws, { type: "registered", room_id: roomId, peer_id: meta.id });
        return;
      }

      case "viewer_join": {
        const roomId = normalizeRoomId(msg.room_id);
        const hostWs = this.findHost(roomId);
        if (!hostWs) {
          this.send(ws, { type: "error", error: "device offline or not found" });
          return;
        }
        const hostMeta = this.getMeta(hostWs);
        const expectedHash = hostMeta.pinHash;
        if (!expectedHash || expectedHash !== msg.pin_hash) {
          this.send(ws, { type: "error", error: "invalid access PIN" });
          return;
        }
        meta.role = "viewer";
        meta.roomId = roomId;
        this.setMeta(ws, meta);

        this.send(ws, { type: "viewer_joined", room_id: roomId, peer_id: meta.id });
        this.send(hostWs, { type: "viewer_joined", room_id: roomId, peer_id: meta.id });
        return;
      }

      case "offer":
      case "answer":
      case "ice_candidate": {
        if (!meta.roomId) {
          this.send(ws, { type: "error", error: "not joined to any room" });
          return;
        }
        const target =
          meta.role === "host"
            ? this.findByPeerId(meta.roomId, msg.target_id ?? "")
            : this.findHost(meta.roomId);
        if (!target) return;
        this.send(target, {
          ...msg,
          room_id: meta.roomId,
          peer_id: meta.id,
        });
        return;
      }

      default:
        this.send(ws, { type: "error", error: "unknown message type" });
    }
  }

  async webSocketClose(ws: WebSocket) {
    const meta = this.getMeta(ws);
    if (!meta.roomId) return;

    if (meta.role === "host") {
      for (const sock of this.ctx.getWebSockets()) {
        if (sock === ws) continue;
        const other = this.getMeta(sock);
        if (other.roomId === meta.roomId && other.role === "viewer") {
          this.send(sock, { type: "peer_left", room_id: meta.roomId, peer_id: meta.id });
        }
      }
    } else if (meta.role === "viewer") {
      const hostWs = this.findHost(meta.roomId);
      if (hostWs) {
        this.send(hostWs, { type: "peer_left", room_id: meta.roomId, peer_id: meta.id });
      }
    }
  }

  private findHost(roomId: string): WebSocket | undefined {
    for (const sock of this.ctx.getWebSockets()) {
      const m = this.getMeta(sock);
      if (m.roomId === roomId && m.role === "host") return sock;
    }
    return undefined;
  }

  private findByPeerId(roomId: string, peerId: string): WebSocket | undefined {
    for (const sock of this.ctx.getWebSockets()) {
      const m = this.getMeta(sock);
      if (m.roomId === roomId && m.id === peerId) return sock;
    }
    return undefined;
  }
}
