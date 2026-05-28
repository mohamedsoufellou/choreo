export interface NotificationConfig {
  slack_webhook_url?: string;
  teams_webhook_url?: string;
  enabled: boolean;
  notify_on_success: boolean;
  notify_on_failure: boolean;
}

export interface StudioSettings {
  provider: string;
  model: string;
  hasApiKey: boolean;
}

export interface StudioSettingsUpdate {
  provider?: string;
  apiKey?: string;
  anthropicApiKey?: string;
  model?: string;
  clearApiKey?: boolean;
}
