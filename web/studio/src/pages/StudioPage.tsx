import { useEffect, useMemo, useRef, useState } from "react";
import { ExternalLink, Coins, Globe, Map, Settings, LayoutTemplate } from "lucide-react";
import { detachDevice } from "@/features/device/api";
import { fetchSettings } from "@/features/settings/api";
import { AgentPanel } from "@/features/agent/AgentPanel";
import { AgentUsagePage } from "@/features/agent/AgentUsagePage";
import { AppMapDebugModal } from "@/features/app-map/AppMapDebugModal";
import { ControlsPanel } from "@/features/device/ControlsPanel";
import { DeviceCard } from "@/features/device/DeviceCard";
import { EditorPanel, type EditorPanelHandle } from "@/features/flows/EditorPanel";
import { EventsPanel } from "@/features/flows/EventsPanel";
import { FlowExplorer } from "@/features/flows/FlowExplorer";
import { MirrorPanel } from "@/features/device/MirrorPanel";
import { NetworkPanel } from "@/features/network/NetworkPanel";
import { ReportsPanel } from "@/features/flows/ReportsPanel";
import { SettingsModal } from "@/features/settings/SettingsModal";
import { SplitPane } from "@/shared/components/SplitPane";
import { TemplatesGallery } from "@/features/flows/TemplatesGallery";
import { useEventStream } from "@/shared/hooks/useEventStream";
import { useKeyboard } from "@/shared/hooks/useKeyboard";
import { useNetworkStream } from "@/shared/hooks/useNetworkStream";
import { useSecurityStream } from "@/shared/hooks/useSecurityStream";
import { useUxExplore } from "@/features/ux/hooks/useUxExplore";
import { UxAuditPanel } from "@/features/ux/UxAuditPanel";
import { VisualRegressionPanel } from "@/features/visual-regression/VisualRegressionPanel";
import type { PlatformInfo, StudioSettings, UxExploreRequest, ValidationError } from "@/shared/types";

type CenterTab = "mirror" | "editor" | "network" | "ux" | "visual";

const DEFAULT_APPS: Record<string, string> = {
  ios: "com.apple.Preferences",
  android: "com.android.settings",
};

export default function StudioPage() {
  const [attached, setAttached] = useState(false);
  const [platformInfo, setPlatformInfo] = useState<PlatformInfo | null>(null);
  const [running, setRunning] = useState(false);
  const [centerTab, setCenterTab] = useState<CenterTab>("mirror");
  const [activeFile, setActiveFile] = useState<string | null>(null);
  const [editorContent, setEditorContent] = useState("");
  const [savedContent, setSavedContent] = useState("");
  const [editorErrors, setEditorErrors] = useState<ValidationError[]>([]);
  const [editorSaving, setEditorSaving] = useState(false);
  const [editorStatus, setEditorStatus] = useState<"saved" | "modified" | "error" | "">("");
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [usageOpen, setUsageOpen] = useState(false);
  const [appMapOpen, setAppMapOpen] = useState(false);
  const [templatesOpen, setTemplatesOpen] = useState(false);
  const [studioSettings, setStudioSettings] = useState<StudioSettings | null>(null);
  const [appId, setAppId] = useState("");
  const [discoveryRecording, setDiscoveryRecording] = useState(false);
  const [appMapRefreshKey, setAppMapRefreshKey] = useState(0);
  const [flowsRefreshKey, setFlowsRefreshKey] = useState(0);
  const [runFromStepIndex, setRunFromStepIndex] = useState<number | null>(null);
  const [focusStepIndex, setFocusStepIndex] = useState<number | null>(null);
  const [uxLaunchRequest, setUxLaunchRequest] = useState<UxExploreRequest | null>(null);
  const { events, connected, clear } = useEventStream();
  const network = useNetworkStream();
  const security = useSecurityStream(centerTab === "network");
  const editorRef = useRef<EditorPanelHandle>(null);
  const uxExplore = useUxExplore(platformInfo);

  const platform = platformInfo?.platform ?? "ios";

  const latestReport = useMemo(() => {
    for (let i = events.length - 1; i >= 0; i--) {
      const e = events[i];
      if (e.type === "report" && e.reportUrl) return e;
    }
    return undefined;
  }, [events]);

  useEffect(() => {
    fetchSettings()
      .then(setStudioSettings)
      .catch(() => {});
  }, []);

  useEffect(() => {
    const saved = localStorage.getItem(`choreo-appId-${platform}`);
    setAppId(saved || DEFAULT_APPS[platform] || "");
  }, [platform]);

  useEffect(() => {
    if (running && events.some((e) => e.type === "run_end")) setRunning(false);
  }, [events, running]);

  useEffect(() => {
    if (events.some((e) => e.type === "discovery_capture")) {
      setAppMapRefreshKey((k) => k + 1);
    }
  }, [events]);

  useEffect(() => {
    if (!attached) setDiscoveryRecording(false);
  }, [attached]);

  const handleAttach = (info: PlatformInfo) => {
    setPlatformInfo(info);
    setAttached(true);
    if (info.appId) {
      setAppId(info.appId);
      localStorage.setItem(`choreo-appId-${info.platform}`, info.appId);
    }
  };

  const handleDetach = async () => {
    await detachDevice();
    setAttached(false);
    setPlatformInfo(null);
  };

  const handleSelectFile = (path: string) => {
    setActiveFile(path);
    setRunFromStepIndex(null);
    setFocusStepIndex(null);
    setCenterTab("editor");
  };

  const handleFlowDeleted = (path: string) => {
    if (activeFile !== path) return;
    setActiveFile(null);
    setEditorContent("");
    setSavedContent("");
    setEditorErrors([]);
    setEditorStatus("");
  };

  const handleAgentFileOpen = (path: string, content: string) => {
    setActiveFile(path);
    setEditorContent(content);
    setSavedContent(content);
    setEditorErrors([]);
    setEditorStatus("");
    setRunFromStepIndex(null);
    setFocusStepIndex(null);
    setCenterTab("editor");
  };

  const handleContinueFromStep = (stepIndex: number, flowFile?: string) => {
    if (flowFile) {
      setActiveFile(flowFile);
    }
    setRunFromStepIndex(stepIndex);
    setFocusStepIndex(stepIndex);
    setCenterTab("editor");
  };

  const handleAppIdChange = (value: string) => {
    setAppId(value);
  };

  const handleTemplateFlowCreated = (path: string) => {
    setFlowsRefreshKey((k) => k + 1);
    handleSelectFile(path);
  };

  useKeyboard([
    { key: "s", meta: true, handler: () => void editorRef.current?.save() },
    { key: "Enter", meta: true, handler: () => void editorRef.current?.run() },
    {
      key: "Escape",
      handler: () => {
        if (templatesOpen) setTemplatesOpen(false);
        else if (appMapOpen) setAppMapOpen(false);
        else if (usageOpen) setUsageOpen(false);
        else if (settingsOpen) setSettingsOpen(false);
      },
    },
  ]);

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-surface text-ink">
      <header className="flex h-12 shrink-0 items-center justify-between border-b border-surface-border px-4">
        <div className="flex items-center gap-2.5">
          <span className="text-sm font-semibold tracking-tight text-ink">Choreo</span>
          <span className="text-ink-faint">·</span>
          <span className="text-sm font-medium text-ink-secondary">Studio</span>
          <div
            className={`status-dot ${connected ? "status-dot-live" : ""}`}
            role="status"
            aria-label={connected ? "Event stream connected" : "Event stream offline"}
            title={connected ? "Event stream connected" : "Event stream offline"}
          />
        </div>
        <div className="flex items-center gap-3">
          <button
            className={`btn-ghost text-xs gap-1.5 ${centerTab === "network" ? "bg-surface-hover text-ink" : ""}`}
            onClick={() => setCenterTab("network")}
            aria-label="Network requests"
          >
            <Globe size={14} />
            Requests
            {network.entries.length > 0 && (
              <span className="rounded-full bg-accent/20 px-1.5 text-2xs text-accent-hover">
                {network.entries.length}
              </span>
            )}
          </button>
          <button
            className="btn-icon"
            data-tooltip="LLM usage debug"
            onClick={() => setUsageOpen(true)}
            aria-label="LLM usage debug"
          >
            <Coins size={15} />
          </button>
          <button
            className="btn-icon"
            data-tooltip="App discovery cache"
            onClick={() => setAppMapOpen(true)}
            aria-label="App discovery cache"
          >
            <Map size={15} />
          </button>
          <button
            className="btn-icon"
            data-tooltip="Settings"
            onClick={() => setSettingsOpen(true)}
            aria-label="Settings"
          >
            <Settings size={15} />
          </button>
          {platformInfo && (
            <div
              className="flex items-center gap-1.5 rounded-full border border-surface-border px-3 py-1"
              title={`${platformInfo.deviceName} · ${platformInfo.deviceId}${platformInfo.appId ? ` · ${platformInfo.appId}` : ""}`}
            >
              <span className="status-dot status-dot-live" />
              <span className="text-xs text-ink-secondary">{platformInfo.deviceName}</span>
              <span className="text-2xs text-ink-muted">
                {platformInfo.platform.toUpperCase()} {platformInfo.osVersion}
              </span>
              {platformInfo.appId && (
                <span
                  className="text-2xs text-ink-muted font-mono border-l border-surface-border pl-1.5 ml-0.5"
                  title={platformInfo.appId}
                >
                  {platformInfo.appId.split(".").slice(-2).join(".")}
                  {platformInfo.appVersion ? ` v${platformInfo.appVersion}` : ""}
                </span>
              )}
            </div>
          )}
          {latestReport?.reportUrl && (
            <a
              href={latestReport.reportUrl}
              target="_blank"
              rel="noreferrer"
              className="btn-ghost text-xs gap-1.5"
            >
              Latest report
              <ExternalLink size={12} />
            </a>
          )}
        </div>
      </header>

      <div className="flex flex-1 min-h-0 overflow-hidden">
        <aside className="flex w-[272px] shrink-0 flex-col gap-5 overflow-y-auto border-r border-surface-border p-4">
          <DeviceCard
            attached={attached}
            platformInfo={platformInfo}
            onAttach={handleAttach}
            onDetach={handleDetach}
          />

          <div className="divider" />

          <FlowExplorer
            attached={attached}
            running={running}
            activeFile={activeFile}
            refreshKey={flowsRefreshKey}
            onSelect={handleSelectFile}
            onDeleted={handleFlowDeleted}
            onRunStart={() => setRunning(true)}
            onRunEnd={() => setRunning(false)}
          />

          <button
            className="btn-ghost w-full flex items-center justify-center gap-1.5 text-xs text-ink-muted hover:text-ink-secondary"
            onClick={() => setTemplatesOpen(true)}
          >
            <LayoutTemplate size={12} />
            New from template
          </button>

          <div className="divider" />

          <ControlsPanel
            attached={attached}
            platformInfo={platformInfo}
            appId={appId}
            onAppIdChange={handleAppIdChange}
          />

          <div className="divider" />

          <ReportsPanel />
        </aside>

        <main className="flex flex-1 min-w-0 flex-col">
          <div
            className="flex h-10 shrink-0 items-center gap-1 border-b border-surface-border px-3"
            role="tablist"
          >
            {(["mirror", "editor", "network", "ux", "visual"] as CenterTab[]).map((tab) => {
              const label =
                tab === "network"
                  ? "Requests"
                  : tab === "ux"
                    ? "App tester"
                    : tab === "visual"
                      ? "Visual"
                      : tab === "mirror"
                        ? "Mirror"
                        : "Editor";
              const selected = centerTab === tab;
              return (
                <button
                  key={tab}
                  role="tab"
                  aria-selected={selected}
                  onClick={() => setCenterTab(tab)}
                  className={`relative rounded-md px-3 py-1 text-xs font-medium transition-colors duration-100 ${
                    selected
                      ? "text-ink"
                      : "text-ink-muted hover:text-ink-secondary hover:bg-surface-hover/60"
                  }`}
                >
                  {label}
                  {tab === "ux" && uxExplore.streaming && (
                    <span className="ml-1.5 rounded-full bg-accent/20 px-1.5 text-2xs text-accent-hover animate-pulse">
                      Live
                    </span>
                  )}
                  {tab === "network" && network.entries.length > 0 && (
                    <span className="ml-1.5 rounded-full bg-accent/20 px-1.5 text-2xs text-accent-hover">
                      {network.entries.length}
                    </span>
                  )}
                  {selected && (
                    <span className="pointer-events-none absolute inset-x-2 -bottom-[5px] h-0.5 rounded-full bg-accent" />
                  )}
                </button>
              );
            })}
            {uxExplore.pendingAsk && centerTab !== "ux" && (
              <button
                className="ml-2 rounded-md bg-accent-muted px-2.5 py-1 text-2xs font-medium text-accent-hover ring-1 ring-accent/30"
                onClick={() => setCenterTab("ux")}
              >
                Action required — open App tester
              </button>
            )}
            {activeFile && centerTab === "editor" && (
              <span className="ml-2 text-xs text-ink-muted truncate max-w-[260px]">
                {activeFile.split("/").pop()}
              </span>
            )}
            {running && (
              <div className="ml-auto flex items-center gap-1.5 text-2xs font-medium text-warning-text">
                <span className="h-1.5 w-1.5 rounded-full bg-warning animate-pulse" />
                Running…
              </div>
            )}
          </div>

          <div className="flex-1 min-h-0 overflow-hidden">
            {centerTab === "mirror" ? (
              <MirrorPanel
                attached={attached}
                platformInfo={platformInfo}
                appId={appId}
                discoveryRecording={discoveryRecording}
                onDiscoveryRecordingChange={setDiscoveryRecording}
              />
            ) : centerTab === "ux" ? (
              <UxAuditPanel
                attached={attached}
                settings={studioSettings}
                platformInfo={platformInfo}
                appId={appId}
                onOpenSettings={() => setSettingsOpen(true)}
                explore={uxExplore}
                launchRequest={uxLaunchRequest}
                onLaunchHandled={() => setUxLaunchRequest(null)}
              />
            ) : centerTab === "network" ? (
              <NetworkPanel
                entries={network.entries}
                connected={network.connected}
                supported={network.supported}
                proxy={network.proxy}
                platform={platformInfo?.platform}
                isSimulator={platformInfo?.isSimulator}
                findingsByRequest={security.findingsByRequest}
                totalFindings={security.totalFindings}
                onClear={() => {
                  network.clear();
                  security.clear();
                }}
                onRefreshProxy={network.refreshProxy}
              />
            ) : centerTab === "visual" ? (
              <div className="overflow-y-auto h-full">
                <VisualRegressionPanel />
              </div>
            ) : (
              <EditorPanel
                ref={editorRef}
                path={activeFile}
                attached={attached}
                running={running}
                content={editorContent}
                savedContent={savedContent}
                errors={editorErrors}
                saving={editorSaving}
                status={editorStatus}
                focusStepIndex={focusStepIndex}
                runFromStepIndex={runFromStepIndex}
                onContentChange={setEditorContent}
                onSavedContentChange={setSavedContent}
                onErrorsChange={setEditorErrors}
                onSavingChange={setEditorSaving}
                onStatusChange={setEditorStatus}
                onRunStart={() => setRunning(true)}
                onRunEnd={() => setRunning(false)}
                onRunFromStepChange={setRunFromStepIndex}
                onFocusStepHandled={() => setFocusStepIndex(null)}
              />
            )}
          </div>
        </main>

        <aside className="relative flex w-[400px] shrink-0 flex-col border-l border-surface-border">
          <SplitPane
            top={
              <EventsPanel
                events={events}
                connected={connected}
                onClear={clear}
                attached={attached}
                running={running}
                activeFile={activeFile}
                onContinueFromStep={handleContinueFromStep}
              />
            }
            bottom={
              <AgentPanel
                settings={studioSettings}
                activeFile={activeFile}
                fileContent={editorContent}
                validationErrors={editorErrors}
                events={events}
                platformInfo={platformInfo}
                attached={attached}
                running={running}
                appId={appId}
                onFileOpen={handleAgentFileOpen}
                onRunStarted={() => setRunning(true)}
                onFlowsChanged={() => setFlowsRefreshKey((k) => k + 1)}
                onOpenSettings={() => setSettingsOpen(true)}
                onLaunchUxTest={(req) => {
                  setUxLaunchRequest(req);
                  setCenterTab("ux");
                }}
              />
            }
          />
        </aside>
      </div>

      <SettingsModal open={settingsOpen} onClose={() => setSettingsOpen(false)} onSaved={setStudioSettings} />

      <AgentUsagePage open={usageOpen} onClose={() => setUsageOpen(false)} settings={studioSettings} />

      <AppMapDebugModal
        open={appMapOpen}
        onClose={() => setAppMapOpen(false)}
        preferredAppId={appId || platformInfo?.appId}
        refreshKey={appMapRefreshKey}
        discoveryRecording={discoveryRecording}
      />

      {templatesOpen && (
        <div className="fixed inset-0 z-50 flex items-stretch justify-end">
          <div className="absolute inset-0 bg-black/40" onClick={() => setTemplatesOpen(false)} />
          <div className="relative z-10 flex w-[640px] max-w-full flex-col border-l border-surface-border bg-surface shadow-2xl">
            <TemplatesGallery
              onClose={() => setTemplatesOpen(false)}
              onFlowCreated={handleTemplateFlowCreated}
            />
          </div>
        </div>
      )}
    </div>
  );
}
