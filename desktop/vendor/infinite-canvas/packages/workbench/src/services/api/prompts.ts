import { appDatabase } from "@workbench/utils/indexed-db";
import localforage from "localforage";

import type { RawPrompt } from "./prompt-source-runtime";

export type Prompt = RawPrompt & {
    sourceId: string;
    category: string;
    githubUrl: string;
    mediaType?: string;
};

export const ALL_PROMPTS_OPTION = "all";

export type PromptListResponse = {
    items: Prompt[];
    tags: string[];
    categories: string[];
    total: number;
};

export type PromptSourceStatus = {
    sourceId: string;
    count: number;
    lastSuccessAt: string;
    lastError: string;
};

export type PromptSourceRefreshResult = PromptSourceStatus & {
    sourceName: string;
    success: boolean;
};

export type PromptSourceRefreshSummary = {
    results: PromptSourceRefreshResult[];
    total: number;
    successCount: number;
    failureCount: number;
};

type CloudPromptFeedCache = {
    items: Prompt[];
    categories: string[];
    fetchedAt: number;
    lastSuccessAt: string;
};

const CLOUD_CACHE_KEY = "halocanvas:cloud-prompt-feed:v1";
const CACHE_TTL_MS = 1000 * 60 * 5;
const promptCacheStore = localforage.createInstance({ name: appDatabase, storeName: "prompt_cache" });
let memoryPromptFeedCache: CloudPromptFeedCache | null = null;
let browserPromptCacheBroken = false;
let inflightFeed: Promise<CloudPromptFeedCache> | null = null;

async function readPromptFeedCache(): Promise<CloudPromptFeedCache | null> {
    if (!browserPromptCacheBroken) {
        try {
            const stored = await promptCacheStore.getItem<CloudPromptFeedCache>(CLOUD_CACHE_KEY);
            if (stored) {
                memoryPromptFeedCache = stored;
                return stored;
            }
        } catch {
            browserPromptCacheBroken = true;
        }
    }
    return memoryPromptFeedCache;
}

async function writePromptFeedCache(record: CloudPromptFeedCache): Promise<void> {
    memoryPromptFeedCache = record;
    if (browserPromptCacheBroken) return;
    try {
        await promptCacheStore.setItem(CLOUD_CACHE_KEY, record);
    } catch {
        browserPromptCacheBroken = true;
    }
}

async function pullCloudPromptFeed(): Promise<CloudPromptFeedCache> {
    const resp = await fetch("/api/cloud/v1/prompts/feed");
    const json = (await resp.json()) as {
        ok?: boolean;
        message?: string;
        data?: {
            items?: Array<Partial<Prompt>>;
            categories?: string[];
        };
    };
    if (!resp.ok || !json.ok || !json.data) {
        throw new Error(json.message || "获取云端提示词库失败");
    }
    const items: Prompt[] = (json.data.items ?? []).map((item, idx) => ({
        id: item.id || `cloud-prompt-${idx}`,
        title: item.title || "精选提示词",
        prompt: item.prompt || "",
        description: item.description || "",
        tags: Array.isArray(item.tags) ? item.tags : [],
        referenceImageUrls: Array.isArray(item.referenceImageUrls) ? item.referenceImageUrls : [],
        sourceId: item.sourceId || "halo-cloud",
        category: item.category || "官方精选",
        githubUrl: item.githubUrl || "",
        mediaType: item.mediaType,
        createdAt: item.createdAt,
    }));
    const categories =
        Array.isArray(json.data.categories) && json.data.categories.length > 0
            ? json.data.categories
            : Array.from(new Set(items.map((it) => it.category).filter(Boolean)));
    const fetchedAt = Date.now();
    const record: CloudPromptFeedCache = {
        items,
        categories,
        fetchedAt,
        lastSuccessAt: new Date(fetchedAt).toISOString(),
    };
    await writePromptFeedCache(record);
    return record;
}

async function getCloudFeed(forceRefresh = false): Promise<CloudPromptFeedCache> {
    if (!forceRefresh) {
        const cached = await readPromptFeedCache();
        if (cached && Date.now() - cached.fetchedAt < CACHE_TTL_MS) {
            return cached;
        }
        if (cached) {
            if (!inflightFeed) {
                inflightFeed = pullCloudPromptFeed().finally(() => {
                    inflightFeed = null;
                });
            }
            void inflightFeed.catch(() => undefined);
            return cached;
        }
    }

    if (!inflightFeed) {
        inflightFeed = pullCloudPromptFeed().finally(() => {
            inflightFeed = null;
        });
    }
    try {
        return await inflightFeed;
    } catch (error) {
        const fallback = await readPromptFeedCache();
        if (fallback) return fallback;
        throw error;
    }
}

export async function fetchPrompts({
    keyword = "",
    tag = [],
    category = ALL_PROMPTS_OPTION,
    page = 1,
    pageSize = 20,
}: {
    keyword?: string;
    tag?: string[];
    category?: string;
    page?: number;
    pageSize?: number;
} = {}): Promise<PromptListResponse> {
    const feed = await getCloudFeed(false);
    const normalizedKeyword = keyword.trim().toLowerCase();
    const normalizedPage = Math.max(1, page);
    const normalizedPageSize = Math.max(1, Math.min(100, pageSize));
    const withoutTagFilter = filterPrompts(feed.items, { keyword: normalizedKeyword, category, tags: [] });
    const filtered = filterPrompts(feed.items, { keyword: normalizedKeyword, category, tags: tag });

    return {
        items: filtered.slice((normalizedPage - 1) * normalizedPageSize, normalizedPage * normalizedPageSize),
        tags: collectTags(withoutTagFilter),
        categories: feed.categories,
        total: filtered.length,
    };
}

export async function fetchSourcePrompts(sourceId: string): Promise<Prompt[]> {
    const feed = await getCloudFeed(false);
    return feed.items.filter((it) => it.sourceId === sourceId);
}

export async function refreshSource(sourceId: string): Promise<PromptSourceRefreshResult> {
    const feed = await getCloudFeed(true);
    const count = feed.items.filter((it) => it.sourceId === sourceId).length;
    return {
        sourceId,
        sourceName: "云端提示词库",
        count,
        lastSuccessAt: feed.lastSuccessAt,
        lastError: "",
        success: true,
    };
}

export async function refreshAllSources(): Promise<PromptSourceRefreshSummary> {
    const feed = await getCloudFeed(true);
    const result: PromptSourceRefreshResult = {
        sourceId: "halo-cloud",
        sourceName: "哈喽云端统一词库",
        count: feed.items.length,
        lastSuccessAt: feed.lastSuccessAt,
        lastError: "",
        success: true,
    };
    return {
        results: [result],
        total: feed.items.length,
        successCount: 1,
        failureCount: 0,
    };
}

export async function refreshDueSources(_maxAgeMs: number): Promise<PromptSourceRefreshSummary> {
    return refreshAllSources();
}

export async function fetchPromptSourceStatuses(): Promise<Record<string, PromptSourceStatus>> {
    const cached = await readPromptFeedCache();
    return {
        "halo-cloud": {
            sourceId: "halo-cloud",
            count: cached?.items.length ?? 0,
            lastSuccessAt: cached?.lastSuccessAt ?? "",
            lastError: "",
        },
    };
}

function filterPrompts(items: Prompt[], options: { keyword: string; category: string; tags: string[] }) {
    return items.filter((item) => {
        if (isActiveOption(options.category) && item.category !== options.category) return false;
        if (options.tags.length && !options.tags.some((tag) => item.tags.includes(tag))) return false;
        if (!options.keyword) return true;
        return [item.title, item.prompt, item.description, item.category, ...item.tags]
            .join(" ")
            .toLowerCase()
            .includes(options.keyword);
    });
}

function collectTags(items: Prompt[]) {
    return Array.from(new Set(items.flatMap((item) => item.tags).filter(Boolean)));
}

function isActiveOption(value: string) {
    return value && value !== ALL_PROMPTS_OPTION && value !== "all";
}

export function formatPromptDate(value: string) {
    const date = new Date(value);
    return Number.isNaN(date.getTime())
        ? ""
        : new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit" }).format(date);
}
