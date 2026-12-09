import { network } from "@workbench/services/network/runtime";
import { isPublicMediaUrl } from "@infinite-canvas/model-runtime/object-storage";

export async function toPublicMediaUrl(source: string | Blob, signal?: AbortSignal): Promise<string> {
    signal?.throwIfAborted();
    if (typeof source === "string" && isPublicMediaUrl(source)) {
        return source;
    }

    let blob: Blob;
    if (source instanceof Blob) {
        blob = source;
    } else {
        const response = await fetch(network.url(source), { signal });
        if (!response.ok) throw new Error("SCRIPT_REFERENCE_READ_FAILED");
        blob = await response.blob();
    }

    const uploadResp = await fetch("/api/halo/media/upload-public", {
        method: "POST",
        headers: {
            "Content-Type": "application/octet-stream",
            "X-Media-Content-Type": blob.type || "image/png",
        },
        body: blob,
        signal,
    });

    const json = (await uploadResp.json().catch(() => null)) as {
        ok?: boolean;
        message?: string;
        data?: { url?: string };
    } | null;

    if (!uploadResp.ok || !json?.ok || !json.data?.url) {
        throw new Error(json?.message || "SCRIPT_STORAGE_UPLOAD_FAILED");
    }
    return json.data.url;
}
