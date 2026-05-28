export interface ManualCaptureEntry {
  at: string;
  screen: string;
  action?: string;
  elements?: number;
  source: string;
}

export interface AppMapElement {
  text?: string;
  id?: string;
  role?: string;
}

export interface AppMapScreen {
  fingerprint?: string;
  activity?: string;
  screen?: string;
  elements?: AppMapElement[];
  seenCount?: number;
  lastSeen?: string;
}

export interface AppMapNavEdge {
  from: string;
  step: string;
  to: string;
  source?: string;
}

export interface AppMapPath {
  steps: string[];
  updatedAt?: string;
}

export interface AppMapData {
  version?: number;
  appId: string;
  platform?: string;
  updatedAt?: string;
  screens?: Record<string, AppMapScreen>;
  nav?: AppMapNavEdge[];
  paths?: Record<string, AppMapPath>;
  manualLog?: ManualCaptureEntry[];
}

export interface AppMapCaptureResponse {
  screen: string;
  elementCount: number;
  action?: string;
  screenSummary?: string;
  file?: string;
}

export interface AppMapSummary {
  appId: string;
  file: string;
  platform?: string;
  updatedAt?: string;
  screenCount: number;
  pathCount: number;
  navCount: number;
  manualCount?: number;
}

export interface AppMapListResponse {
  maps: AppMapSummary[];
  count: number;
}

export interface AppMapDetailResponse {
  appId: string;
  file: string;
  summary: string;
  map: AppMapData;
}

export interface AppProfileKnownFlow {
  name: string;
  ref?: string;
}

export interface AppProfile {
  appId?: string;
  name?: string;
  description?: string;
  capabilities?: string[];
  knownFlows?: AppProfileKnownFlow[];
  constraints?: string[];
  notes?: string;
  updatedAt?: string;
}

export interface AppProfileResponse {
  appId: string;
  file: string;
  hasManualProfile: boolean;
  discoverySnapshot: string;
  discoveryScreenCount?: number;
  discoveryPathCount?: number;
  profile?: AppProfile;
  summary?: string;
  hint?: string;
}
