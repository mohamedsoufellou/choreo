export interface DeviceSummary {
  id: string;
  name: string;
  platform: string;
  state: string;
  type: string;
}

export interface PlatformInfo {
  platform: string;
  osVersion: string;
  deviceName: string;
  deviceId: string;
  isSimulator: boolean;
  screenWidth?: number;
  screenHeight?: number;
  appId?: string;
  appVersion?: string;
}

export interface ActionRequest {
  action: string;
  appId?: string;
  direction?: string;
  text?: string;
  clearState?: boolean;
  startX?: number;
  startY?: number;
  endX?: number;
  endY?: number;
}

export interface ActionResponse {
  status: string;
  message: string;
  action: string;
}

export interface DiagnosticAVD {
  name: string;
  running: boolean;
}
