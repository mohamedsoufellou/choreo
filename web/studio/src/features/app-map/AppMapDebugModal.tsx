import { Map, RefreshCw, Save, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  deleteAppMapCache,
  fetchAppMap,
  fetchAppMaps,
  fetchAppProfile,
  saveAppProfile,
} from "@/features/app-map/api";
import type { AppMapDetailResponse, AppMapSummary, AppProfile, AppProfileResponse } from "@/shared/types";

type DetailTab = "profile" | "screens" | "nav" | "paths" | "manual" | "raw";

interface Props {
  open: boolean;
  onClose: () => void;
  preferredAppId?: string;
  refreshKey?: number;
  discoveryRecording?: boolean;
}

interface ProfileDraft {
  name: string;
  description: string;
  capabilitiesText: string;
  constraintsText: string;
  knownFlowsText: string;
  notes: string;
}

const emptyDraft = (): ProfileDraft => ({
  name: "",
  description: "",
  capabilitiesText: "",
  constraintsText: "",
  knownFlowsText: "",
  notes: "",
});

function formatTime(iso?: string) {
  if (!iso) return "—";
  try {
    return new Date(iso).toLocaleString();
  } catch {
    return iso;
  }
}

function linesToList(text: string): string[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);
}

function listToLines(items?: string[]): string {
  return (items ?? []).join("\n");
}

function parseKnownFlows(text: string): AppProfile["knownFlows"] {
  return linesToList(text).map((line) => {
    const idx = line.indexOf("|");
    if (idx === -1) return { name: line };
    return { name: line.slice(0, idx).trim(), ref: line.slice(idx + 1).trim() };
  });
}

function knownFlowsToText(flows?: AppProfile["knownFlows"]): string {
  return (flows ?? []).map((f) => (f.ref ? `${f.name}|${f.ref}` : f.name)).join("\n");
}

function draftFromProfile(profile?: AppProfile): ProfileDraft {
  if (!profile) return emptyDraft();
  return {
    name: profile.name ?? "",
    description: profile.description ?? "",
    capabilitiesText: listToLines(profile.capabilities),
    constraintsText: listToLines(profile.constraints),
    knownFlowsText: knownFlowsToText(profile.knownFlows),
    notes: profile.notes ?? "",
  };
}

function draftToProfile(appId: string, draft: ProfileDraft): AppProfile {
  return {
    appId,
    name: draft.name.trim(),
    description: draft.description.trim(),
    capabilities: linesToList(draft.capabilitiesText),
    constraints: linesToList(draft.constraintsText),
    knownFlows: parseKnownFlows(draft.knownFlowsText),
    notes: draft.notes.trim(),
  };
}

export function AppMapDebugModal({ open, onClose, preferredAppId, refreshKey, discoveryRecording }: Props) {
  const [maps, setMaps] = useState<AppMapSummary[]>([]);
  const [selectedId, setSelectedId] = useState<string>("");
  const [detail, setDetail] = useState<AppMapDetailResponse | null>(null);
  const [profile, setProfile] = useState<AppProfileResponse | null>(null);
  const [profileDraft, setProfileDraft] = useState<ProfileDraft>(emptyDraft);
  const [tab, setTab] = useState<DetailTab>("screens");
  const [loading, setLoading] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [profileSaving, setProfileSaving] = useState(false);
  const [cacheDeleting, setCacheDeleting] = useState(false);
  const [error, setError] = useState("");
  const [profileMessage, setProfileMessage] = useState("");
  const [cacheMessage, setCacheMessage] = useState("");

  const refreshList = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const resp = await fetchAppMaps();
      setMaps(resp.maps);
      setSelectedId((prev) => {
        if (resp.maps.length === 0) return "";
        if (prev && resp.maps.some((m) => m.appId === prev)) return prev;
        if (preferredAppId && resp.maps.some((m) => m.appId === preferredAppId)) return preferredAppId;
        return resp.maps[0].appId;
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load app maps");
    } finally {
      setLoading(false);
    }
  }, [preferredAppId]);

  const loadDetail = useCallback(async (appId: string) => {
    if (!appId) {
      setDetail(null);
      setProfile(null);
      setProfileDraft(emptyDraft());
      return;
    }
    setDetailLoading(true);
    setError("");
    setProfileMessage("");
    try {
      const [mapResp, profileResp] = await Promise.all([fetchAppMap(appId), fetchAppProfile(appId)]);
      setDetail(mapResp);
      setProfile(profileResp);
      setProfileDraft(draftFromProfile(profileResp.profile));
    } catch (e) {
      setDetail(null);
      setProfile(null);
      setError(e instanceof Error ? e.message : "Failed to load app map");
    } finally {
      setDetailLoading(false);
    }
  }, []);

  const handleSaveProfile = useCallback(async () => {
    if (!selectedId) return;
    setProfileSaving(true);
    setProfileMessage("");
    setError("");
    try {
      const resp = await saveAppProfile(selectedId, draftToProfile(selectedId, profileDraft));
      setProfile(resp);
      setProfileDraft(draftFromProfile(resp.profile));
      setProfileMessage(
        resp.hasManualProfile ? "Profile saved — agent will see this brief." : "Profile cleared.",
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to save profile");
    } finally {
      setProfileSaving(false);
    }
  }, [selectedId, profileDraft]);

  const handleClearCache = useCallback(async () => {
    if (!selectedId) return;
    const label = selectedId;
    if (
      !window.confirm(
        `Clear discovery cache for ${label}?\n\nThis removes all saved screens, navigation, and paths so the agent can explore from scratch. Your app profile (description, capabilities) is kept.`,
      )
    ) {
      return;
    }
    setCacheDeleting(true);
    setCacheMessage("");
    setError("");
    try {
      const resp = await deleteAppMapCache(selectedId);
      setCacheMessage(resp.message ?? "Discovery cache cleared.");
      setDetail(null);
      await refreshList();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to clear discovery cache");
    } finally {
      setCacheDeleting(false);
    }
  }, [selectedId, refreshList]);

  useEffect(() => {
    if (!open) return;
    setTab("screens");
    void refreshList();
  }, [open, refreshList]);

  useEffect(() => {
    if (!open || !selectedId) return;
    void loadDetail(selectedId);
  }, [open, selectedId, loadDetail, refreshKey]);

  const manualEntries = useMemo(() => {
    const log = detail?.map.manualLog ?? [];
    return [...log].reverse();
  }, [detail]);

  const screenEntries = useMemo(() => {
    const screens = detail?.map.screens ?? {};
    return Object.entries(screens).sort(([a], [b]) => a.localeCompare(b));
  }, [detail]);

  const pathEntries = useMemo(() => {
    const paths = detail?.map.paths ?? {};
    return Object.entries(paths).sort(([a], [b]) => a.localeCompare(b));
  }, [detail]);

  if (!open) return null;

  const selectedSummary = maps.find((m) => m.appId === selectedId);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        className="panel flex h-[min(720px,90vh)] w-full max-w-5xl flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex shrink-0 items-center justify-between border-b border-surface-border px-4 py-3">
          <div className="flex items-center gap-2">
            <Map size={16} className="text-accent-hover" />
            <div>
              <h2 className="text-sm font-semibold text-ink">App discovery cache</h2>
              <p className="text-[11px] text-ink-muted">Agent exploration data in .choreo/apps/</p>
              {discoveryRecording && <p className="text-[10px] text-danger-text">Manual recording active</p>}
            </div>
          </div>
          <div className="flex items-center gap-1">
            <button
              className="btn-icon"
              data-tooltip="Refresh"
              onClick={() => void refreshList()}
              disabled={loading}
            >
              <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
            </button>
            <button className="btn-icon" onClick={onClose} aria-label="Close">
              <X size={14} />
            </button>
          </div>
        </div>

        {error && (
          <div className="shrink-0 border-b border-danger/20 bg-danger-muted px-4 py-2 text-[12px] text-danger-text">
            {error}
          </div>
        )}
        {cacheMessage && !error && (
          <div className="shrink-0 border-b border-success/20 bg-success-muted px-4 py-2 text-[12px] text-success-text">
            {cacheMessage}
          </div>
        )}

        <div className="flex min-h-0 flex-1">
          <aside className="flex w-56 shrink-0 flex-col border-r border-surface-border">
            <div className="border-b border-surface-border px-3 py-2 text-[10px] font-medium uppercase tracking-wide text-ink-muted">
              Apps ({maps.length})
            </div>
            <div className="flex-1 overflow-y-auto p-2 space-y-1">
              {maps.length === 0 ? (
                <p className="px-2 py-3 text-[11px] text-ink-muted leading-5">
                  No discovery files yet. Use Record on the mirror or ask the agent to explore — data saves
                  automatically.
                </p>
              ) : (
                maps.map((m) => (
                  <button
                    key={m.appId}
                    onClick={() => setSelectedId(m.appId)}
                    className={`w-full rounded-lg px-2.5 py-2 text-left transition-colors ${
                      selectedId === m.appId
                        ? "bg-accent-muted ring-1 ring-accent/25"
                        : "hover:bg-surface-hover"
                    }`}
                  >
                    <div className="truncate text-[12px] font-medium text-ink">{m.appId}</div>
                    <div className="mt-0.5 text-[10px] text-ink-muted">
                      {m.screenCount} screens · {m.navCount} nav · {m.pathCount} paths
                      {(m.manualCount ?? 0) > 0 && ` · ${m.manualCount} manual`}
                    </div>
                  </button>
                ))
              )}
            </div>
          </aside>

          <div className="flex min-w-0 flex-1 flex-col">
            {!selectedSummary ? (
              <div className="flex flex-1 items-center justify-center text-[13px] text-ink-muted">
                Select an app or run agent exploration
              </div>
            ) : (
              <>
                <div className="shrink-0 border-b border-surface-border px-4 py-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium text-ink">
                        {detail?.appId ?? selectedSummary.appId}
                      </div>
                      <div className="mt-1 font-mono text-[10px] text-ink-muted">
                        {detail?.file ?? selectedSummary.file}
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      {selectedSummary.platform && (
                        <span className="badge-neutral uppercase">{selectedSummary.platform}</span>
                      )}
                      <span className="badge-neutral">{selectedSummary.screenCount} screens</span>
                      <span className="badge-neutral">{selectedSummary.navCount} transitions</span>
                      <span className="badge-neutral">{selectedSummary.pathCount} paths</span>
                      {(detail?.map.manualLog?.length ?? 0) > 0 && (
                        <span className="badge-neutral">{detail?.map.manualLog?.length} manual</span>
                      )}
                      {profile?.hasManualProfile && <span className="badge-neutral">profile</span>}
                      <button
                        type="button"
                        className="btn-ghost ml-auto inline-flex items-center gap-1.5 py-1 px-2.5 text-[11px] text-danger-text ring-1 ring-danger/25 hover:bg-danger-muted"
                        disabled={cacheDeleting || !selectedId}
                        onClick={() => void handleClearCache()}
                        title="Remove discovery data for this app and start fresh"
                      >
                        <Trash2 size={12} />
                        {cacheDeleting ? "Clearing…" : "Clear cache"}
                      </button>
                    </div>
                  </div>
                  <div className="mt-2 text-[11px] text-ink-muted">
                    Updated {formatTime(detail?.map.updatedAt ?? selectedSummary.updatedAt)}
                  </div>
                </div>

                <div className="flex shrink-0 gap-1 border-b border-surface-border px-3 py-2">
                  {(["profile", "screens", "nav", "paths", "manual", "raw"] as DetailTab[]).map((t) => (
                    <button
                      key={t}
                      onClick={() => setTab(t)}
                      className={`rounded-md px-2.5 py-1 text-[11px] font-medium capitalize ${
                        tab === t ? "bg-surface-hover text-ink" : "text-ink-muted hover:text-ink-secondary"
                      }`}
                    >
                      {t === "manual" ? `manual (${detail?.map.manualLog?.length ?? 0})` : t}
                    </button>
                  ))}
                </div>

                <div className="flex-1 overflow-y-auto p-4">
                  {detailLoading ? (
                    <p className="text-[12px] text-ink-muted">Loading…</p>
                  ) : !detail ? (
                    <p className="text-[12px] text-ink-muted">No detail loaded</p>
                  ) : tab === "profile" ? (
                    <div className="mx-auto max-w-2xl space-y-4">
                      <div className="rounded-lg border border-surface-border bg-surface-raised/40 p-3">
                        <p className="text-[11px] font-medium text-ink">Discovery snapshot (auto)</p>
                        <p className="mt-1 text-[11px] leading-5 text-ink-secondary">
                          {profile?.discoverySnapshot ?? "No discovery data yet."}
                        </p>
                        {profile?.file && (
                          <p className="mt-2 font-mono text-[10px] text-ink-muted">{profile.file}</p>
                        )}
                      </div>

                      <p className="text-[11px] text-ink-muted leading-5">
                        Describe what this app is for. The agent reads this via{" "}
                        <code className="text-ink-secondary">get_app_profile</code> and the system prompt.
                      </p>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">Display name</span>
                        <input
                          className="input w-full text-[12px]"
                          value={profileDraft.name}
                          onChange={(e) => setProfileDraft((d) => ({ ...d, name: e.target.value }))}
                          placeholder="Optional friendly name"
                        />
                      </label>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">Description</span>
                        <textarea
                          className="input min-h-[72px] w-full resize-y text-[12px]"
                          value={profileDraft.description}
                          onChange={(e) => setProfileDraft((d) => ({ ...d, description: e.target.value }))}
                          placeholder="What is this app? Who uses it?"
                        />
                      </label>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">
                          Capabilities (one per line)
                        </span>
                        <textarea
                          className="input min-h-[72px] w-full resize-y font-mono text-[12px]"
                          value={profileDraft.capabilitiesText}
                          onChange={(e) =>
                            setProfileDraft((d) => ({ ...d, capabilitiesText: e.target.value }))
                          }
                          placeholder={"Browse catalog\nAdd to cart\nCheckout"}
                        />
                      </label>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">
                          Constraints (one per line)
                        </span>
                        <textarea
                          className="input min-h-[56px] w-full resize-y font-mono text-[12px]"
                          value={profileDraft.constraintsText}
                          onChange={(e) =>
                            setProfileDraft((d) => ({ ...d, constraintsText: e.target.value }))
                          }
                          placeholder={"Requires login\nMinimum order amount"}
                        />
                      </label>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">
                          Known flows (name|ref per line)
                        </span>
                        <textarea
                          className="input min-h-[56px] w-full resize-y font-mono text-[12px]"
                          value={profileDraft.knownFlowsText}
                          onChange={(e) => setProfileDraft((d) => ({ ...d, knownFlowsText: e.target.value }))}
                          placeholder={"smoke-test|flows/smoke-test.yaml\ncheckout|grocery-checkout"}
                        />
                      </label>

                      <label className="block space-y-1">
                        <span className="text-[11px] font-medium text-ink-secondary">Notes</span>
                        <textarea
                          className="input min-h-[56px] w-full resize-y text-[12px]"
                          value={profileDraft.notes}
                          onChange={(e) => setProfileDraft((d) => ({ ...d, notes: e.target.value }))}
                          placeholder="Freeform hints for the agent"
                        />
                      </label>

                      <div className="flex items-center gap-2 pt-1">
                        <button
                          type="button"
                          className="btn-primary inline-flex items-center gap-1.5 text-[12px]"
                          disabled={profileSaving || !selectedId}
                          onClick={() => void handleSaveProfile()}
                        >
                          <Save size={14} />
                          {profileSaving ? "Saving…" : "Save profile"}
                        </button>
                        {profileMessage && (
                          <span className="text-[11px] text-ink-muted">{profileMessage}</span>
                        )}
                      </div>
                    </div>
                  ) : tab === "screens" ? (
                    <div className="space-y-3">
                      {screenEntries.length === 0 ? (
                        <p className="text-[12px] text-ink-muted">No screens recorded</p>
                      ) : (
                        screenEntries.map(([key, screen]) => (
                          <div
                            key={key}
                            className="rounded-lg border border-surface-border bg-surface-raised/50 p-3"
                          >
                            <div className="mb-2 flex flex-wrap items-center gap-2">
                              <span className="text-[13px] font-medium text-ink">{key}</span>
                              {screen.fingerprint && (
                                <span className="font-mono text-[10px] text-ink-muted">
                                  fp:{screen.fingerprint}
                                </span>
                              )}
                              {screen.activity && (
                                <span className="text-[10px] text-ink-muted">
                                  activity: {screen.activity}
                                </span>
                              )}
                            </div>
                            {(screen.elements ?? []).length === 0 ? (
                              <p className="text-[11px] text-ink-muted">No elements</p>
                            ) : (
                              <div className="overflow-x-auto">
                                <table className="w-full text-left text-[11px]">
                                  <thead>
                                    <tr className="text-ink-muted">
                                      <th className="pb-1 pr-3 font-medium">Text</th>
                                      <th className="pb-1 pr-3 font-medium">ID</th>
                                      <th className="pb-1 font-medium">Role</th>
                                    </tr>
                                  </thead>
                                  <tbody>
                                    {(screen.elements ?? []).map((el, i) => (
                                      <tr
                                        key={i}
                                        className="border-t border-surface-border/60 text-ink-secondary"
                                      >
                                        <td className="py-1 pr-3 max-w-[180px] truncate">{el.text || "—"}</td>
                                        <td className="py-1 pr-3 font-mono max-w-[160px] truncate">
                                          {el.id || "—"}
                                        </td>
                                        <td className="py-1 truncate">{el.role || "—"}</td>
                                      </tr>
                                    ))}
                                  </tbody>
                                </table>
                              </div>
                            )}
                          </div>
                        ))
                      )}
                    </div>
                  ) : tab === "nav" ? (
                    <div className="space-y-2">
                      {(detail.map.nav ?? []).length === 0 ? (
                        <p className="text-[12px] text-ink-muted">No navigation edges recorded</p>
                      ) : (
                        (detail.map.nav ?? []).map((edge, i) => (
                          <div
                            key={i}
                            className="rounded-lg border border-surface-border bg-surface-raised/50 px-3 py-2 font-mono text-[11px] text-ink-secondary"
                          >
                            <span className="text-accent-hover">{edge.from}</span>
                            <span className="text-ink-muted"> → </span>
                            <span className="text-ink">{edge.step}</span>
                            <span className="text-ink-muted"> → </span>
                            <span className="text-accent-hover">{edge.to}</span>
                            {edge.source && (
                              <span className="ml-2 text-[10px] uppercase text-ink-muted">
                                ({edge.source})
                              </span>
                            )}
                          </div>
                        ))
                      )}
                    </div>
                  ) : tab === "paths" ? (
                    <div className="space-y-3">
                      {pathEntries.length === 0 ? (
                        <p className="text-[12px] text-ink-muted">
                          No proven paths yet (saved when agent creates flows)
                        </p>
                      ) : (
                        pathEntries.map(([name, path]) => (
                          <div
                            key={name}
                            className="rounded-lg border border-surface-border bg-surface-raised/50 p-3"
                          >
                            <div className="mb-2 flex items-center justify-between gap-2">
                              <span className="text-[13px] font-medium text-ink">{name}</span>
                              <span className="text-[10px] text-ink-muted">{formatTime(path.updatedAt)}</span>
                            </div>
                            <ol className="list-decimal space-y-1 pl-4 font-mono text-[11px] text-ink-secondary">
                              {(path.steps ?? []).map((step, i) => (
                                <li key={i}>{step}</li>
                              ))}
                            </ol>
                          </div>
                        ))
                      )}
                    </div>
                  ) : tab === "manual" ? (
                    <div className="space-y-2">
                      {manualEntries.length === 0 ? (
                        <p className="text-[12px] text-ink-muted">
                          No manual captures yet. Tap Record on the mirror, then interact with the app.
                        </p>
                      ) : (
                        manualEntries.map((entry, i) => (
                          <div
                            key={`${entry.at}-${i}`}
                            className="rounded-lg border border-surface-border bg-surface-raised/50 px-3 py-2"
                          >
                            <div className="flex flex-wrap items-center gap-2 text-[11px]">
                              <span className="font-medium text-ink">{entry.screen}</span>
                              {entry.source && (
                                <span className="badge-neutral uppercase">{entry.source}</span>
                              )}
                              {entry.elements != null && (
                                <span className="text-ink-muted">{entry.elements} elements</span>
                              )}
                              <span className="ml-auto text-[10px] text-ink-muted">
                                {formatTime(entry.at)}
                              </span>
                            </div>
                            {entry.action && (
                              <div className="mt-1 font-mono text-[11px] text-ink-secondary">
                                {entry.action}
                              </div>
                            )}
                          </div>
                        ))
                      )}
                    </div>
                  ) : (
                    <pre className="overflow-x-auto rounded-lg border border-surface-border bg-surface-raised/50 p-3 font-mono text-[11px] leading-5 text-ink-secondary whitespace-pre-wrap">
                      {JSON.stringify(detail.map, null, 2)}
                    </pre>
                  )}
                </div>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
