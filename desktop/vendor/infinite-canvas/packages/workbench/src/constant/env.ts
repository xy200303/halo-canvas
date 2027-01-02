export const APP_VERSION =
    (typeof __APP_VERSION__ !== "undefined" && __APP_VERSION__) || "v0.1.0";
export const PLUGIN_HOST_VERSION = "1.0.0";

let runtimeDocsUrl = (import.meta.env?.VITE_DOC_URL || "").trim();

export function getDocsUrl(): string {
    return runtimeDocsUrl;
}

export function setDocsUrl(next: string): boolean {
    const normalized = next.trim();
    if (normalized === runtimeDocsUrl) return false;
    runtimeDocsUrl = normalized;
    return true;
}
