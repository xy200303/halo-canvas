import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { workbenchMessageOptions } from "@workbench/components/ui/sonner";
import { APP_VERSION } from "@workbench/constant/env";
import type { ReleaseInfo, ReleaseItem } from "@workbench/lib/release";

export interface CloudAnnouncementItem {
    id: string;
    title: string;
    content: string;
    created_at?: string;
}

interface CloudReleaseDTO {
    id: string;
    platform: string;
    version: string;
    min_version?: string;
    download_url?: string;
    release_notes?: string;
    is_mandatory?: boolean;
    published_at?: string;
}

export interface ExtendedReleaseInfo extends ReleaseInfo {
    downloadUrl?: string;
    isMandatory?: boolean;
    platform?: string;
}

function readLocalReleases(): ExtendedReleaseInfo[] {
    return (__APP_RELEASES__ || []) as ExtendedReleaseInfo[];
}

function toVersionParts(version: string) {
    const match = version.trim().match(/^v?(\d+)\.(\d+)\.(\d+)/);
    return match ? match.slice(1).map(Number) : null;
}

function compareVersionsDesc(a: string, b: string): number {
    const pa = toVersionParts(a);
    const pb = toVersionParts(b);
    if (!pa || !pb) return b.localeCompare(a);
    for (let i = 0; i < 3; i++) {
        if (pa[i] !== pb[i]) return pb[i] - pa[i];
    }
    return 0;
}

function isNewerVersion(latestVersion: string, currentVersion: string) {
    const latest = toVersionParts(latestVersion);
    const current = toVersionParts(currentVersion);
    if (!latest || !current) return false;
    return latest.some(
        (value, index) => value > current[index] && latest.slice(0, index).every((part, prevIndex) => part === current[prevIndex]),
    );
}

function parseReleaseNotesToItems(rawNotes?: string): ReleaseItem[] {
    const lines = (rawNotes || "")
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean);
    if (lines.length === 0) {
        return [{ type: "更新", content: "常规体验优化与稳定性提升" }];
    }
    return lines.map((line) => {
        const cleaned = line.replace(/^[-*•]\s*/, "");
        const bracketMatch = cleaned.match(/^[\[【]([^\]】]{1,8})[\]】]\s*(.+)$/);
        if (bracketMatch) {
            return { type: bracketMatch[1], content: bracketMatch[2] };
        }
        return { type: "更新", content: cleaned };
    });
}

function formatIsoDate(iso?: string): string {
    if (!iso) return "";
    const parsed = new Date(iso);
    if (Number.isNaN(parsed.getTime())) return iso.slice(0, 10);
    return parsed.toISOString().slice(0, 10);
}

let mandatoryPromptShownThisSession = false;

export function useVersionCheck() {
    const currentVersion = APP_VERSION;
    const localReleases = useMemo(readLocalReleases, []);
    const [latestVersion, setLatestVersion] = useState(currentVersion);
    const [downloadUrl, setDownloadUrl] = useState("");
    const [isMandatory, setIsMandatory] = useState(false);
    const [releases, setReleases] = useState<ExtendedReleaseInfo[]>(localReleases);
    const [announcements, setAnnouncements] = useState<CloudAnnouncementItem[]>([]);
    const [checking, setChecking] = useState(false);
    const [open, setOpen] = useState(false);
    const mountedRef = useRef(true);

    const hasNewVersion = isNewerVersion(latestVersion, currentVersion);

    const fetchFromBackend = useCallback(
        async (showMessage = false, signal?: AbortSignal) => {
            if (showMessage) setChecking(true);
            try {
                const resp = await fetch("/api/halo/check-update", { signal });
                const json = (await resp.json().catch(() => ({}))) as {
                    ok?: boolean;
                    message?: string;
                    data?: {
                        announcements?: CloudAnnouncementItem[];
                        releases?: CloudReleaseDTO[];
                    };
                };
                if (!resp.ok || !json.ok || !json.data) {
                    throw new Error(json.message || "获取版本与公告信息失败");
                }
                if (signal?.aborted || !mountedRef.current) return false;

                const nextAnnouncements = Array.isArray(json.data.announcements) ? json.data.announcements : [];
                const rawReleases = Array.isArray(json.data.releases) ? [...json.data.releases] : [];
                rawReleases.sort((a, b) => compareVersionsDesc(a.version || "", b.version || ""));

                const mappedReleases: ExtendedReleaseInfo[] = rawReleases.map((rel) => ({
                    version: (rel.version || currentVersion).trim(),
                    date: formatIsoDate(rel.published_at),
                    items: parseReleaseNotesToItems(rel.release_notes),
                    downloadUrl: (rel.download_url || "").trim(),
                    isMandatory: Boolean(rel.is_mandatory),
                    platform: rel.platform,
                }));

                const top = mappedReleases[0];
                const resolvedLatest = top?.version || currentVersion;
                const mandatoryByMin = rawReleases.some(
                    (r) => Boolean(r.min_version) && isNewerVersion(r.min_version!, currentVersion),
                );
                const resolvedMandatory =
                    isNewerVersion(resolvedLatest, currentVersion) && (Boolean(top?.isMandatory) || mandatoryByMin);

                setAnnouncements(nextAnnouncements);
                setLatestVersion(resolvedLatest);
                setDownloadUrl(top?.downloadUrl || "");
                setIsMandatory(resolvedMandatory);
                setReleases(mappedReleases.length > 0 ? mappedReleases : localReleases);

                if (resolvedMandatory && !mandatoryPromptShownThisSession) {
                    mandatoryPromptShownThisSession = true;
                    setOpen(true);
                }

                if (showMessage) {
                    toast.success("已同步最新版本与系统公告", workbenchMessageOptions.success);
                }
                return true;
            } catch (err) {
                if (signal?.aborted || !mountedRef.current) return false;
                if (showMessage) {
                    toast.error(
                        err instanceof Error && err.message ? err.message : "获取最新版本信息失败",
                        workbenchMessageOptions.error,
                    );
                }
                return false;
            } finally {
                if (mountedRef.current && showMessage) {
                    setChecking(false);
                }
            }
        },
        [currentVersion, localReleases],
    );

    useEffect(() => {
        mountedRef.current = true;
        const controller = new AbortController();
        void fetchFromBackend(false, controller.signal);
        return () => {
            mountedRef.current = false;
            controller.abort();
        };
    }, [fetchFromBackend]);

    const checkLatestRelease = useCallback(
        async (showMessage = false) => fetchFromBackend(showMessage),
        [fetchFromBackend],
    );

    const openReleaseModal = useCallback(() => {
        setOpen(true);
        void fetchFromBackend(false);
    }, [fetchFromBackend]);

    return {
        open,
        setOpen,
        openReleaseModal,
        latestVersion,
        downloadUrl,
        isMandatory,
        releases,
        announcements,
        checking,
        hasNewVersion,
        checkLatestRelease,
    };
}
