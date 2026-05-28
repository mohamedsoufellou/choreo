export interface FlowSummary {
  path: string;
  relPath?: string;
  name: string;
  valid: boolean;
  error?: string;
}

export interface FlowsResponse {
  flows: FlowSummary[];
  folders: string[];
}

export interface ReportSummary {
  path: string;
  name: string;
  modified: number;
  reportUrl: string;
}

export interface FileContent {
  path: string;
  name: string;
  content: string;
}

export interface ValidationError {
  line: number;
  message: string;
}

export interface ValidationResult {
  valid: boolean;
  errors: ValidationError[];
}

export interface StudioEvent {
  type: string;
  message?: string;
  flow?: string;
  flowFile?: string;
  stepIndex?: number;
  stepDesc?: string;
  passed?: boolean;
  durationMs?: number;
  error?: string;
  reportPath?: string;
  reportUrl?: string;
  depth?: number;
  runId?: string;
  startStepIndex?: number;
  totalSteps?: number;
}
