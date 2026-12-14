export interface RecentPeer {
  room_id: string;
  name: string;
  os?: "windows" | "macos" | "linux";
  group?: string;
  pinned?: boolean;
  pin?: string;
  signaling_url?: string;
  access_key?: string;
  last_connected_at: number;
}

export interface AppConfig {
  device_id: string;
  device_name?: string;
  device_group?: string;
  signaling_url: string;
  access_key: string;
  local_port: number;
  use_local_mode: boolean;
  custom_turn_url: string;
  custom_turn_user: string;
  custom_turn_pass: string;
  cf_turn_key_id: string;
  cf_turn_api_token: string;
  fixed_pin: string;
  auto_start: boolean;
  read_only: boolean;
  keep_awake?: boolean;
  privacy_screen?: boolean;
  disconnect_action?: "keep" | "lock" | "sleep_display";
  target_fps: number;
  bitrate_kbps: number;
  recent_peers?: RecentPeer[];
}

export interface PermissionStatus {
  screen_recording: boolean;
  accessibility: boolean;
  platform: string;
}

export const APP_VERSION = "0.6.6";

export interface HostState {
  version?: string;
  device_id: string;
  pin: string;
  connected: boolean;
  signaling_url: string;
  local_browser_url: string;
  active_viewers: number;
  last_error: string;
  permissions: PermissionStatus;
  system_service_installed?: boolean;
  system_service_running?: boolean;
  config: AppConfig;
}

interface WailsAppAPI {
  GetHostState(): Promise<HostState>;
  RefreshPIN(): Promise<HostState>;
  SaveConfig(cfg: AppConfig): Promise<HostState>;
  SaveRecentPeers(peers: RecentPeer[]): Promise<HostState>;
  ExportJoinLink(): Promise<string>;
  ApplyJoinLink(raw: string): Promise<HostState>;
  OpenPrivacySettings(kind: string): Promise<void>;
  CheckPermissions(): Promise<PermissionStatus>;
  InstallSystemService(): Promise<HostState>;
  UninstallSystemService(): Promise<HostState>;
  ReadClipboard(): Promise<string>;
  WriteClipboard(text: string): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppAPI;
      };
    };
  }
}

export function isDesktopApp(): boolean {
  return Boolean(window.go?.main?.App);
}

export function desktopAPI(): WailsAppAPI | null {
  return window.go?.main?.App ?? null;
}

export async function readLocalClipboard(): Promise<string> {
  const api = desktopAPI();
  if (api?.ReadClipboard) {
    try {
      return (await api.ReadClipboard()) || "";
    } catch {
      return "";
    }
  }
  try {
    return (await navigator.clipboard.readText()) || "";
  } catch {
    return "";
  }
}

export async function writeLocalClipboard(text: string): Promise<void> {
  if (!text) return;
  const api = desktopAPI();
  if (api?.WriteClipboard) {
    try {
      await api.WriteClipboard(text);
      return;
    } catch {
      // Fallback to browser API
    }
  }
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // Ignore restricted clipboard contexts
  }
}

export function defaultBrowserSignalingURL(): string {
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
  if (window.location.host && !window.location.host.startsWith("wails")) {
    return `${proto}//${window.location.host}/ws`;
  }
  return "ws://127.0.0.1:8080/ws";
}
