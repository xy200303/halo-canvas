import type { ModelChannel } from "@infinite-canvas/shared/channels";
import { StorageError } from "@infinite-canvas/shared/storage-data";
import type { FsStorage } from "../storage/fs-storage.js";

export type AllowedUserCapabilities = ReadonlySet<string> | "all";

export type ChannelProviderHooks = {
    isAuthenticated?: () => boolean;
    resolveVirtualChannels?: () => Promise<ModelChannel[]>;
    canUseUserChannels?: (virtualChannels: ModelChannel[]) => Promise<boolean>;
    resolveAllowedUserCapabilities?: (virtualChannels: ModelChannel[]) => Promise<AllowedUserCapabilities>;
    validateSaveChannels?: (userChannels: ModelChannel[], virtualChannels: ModelChannel[]) => Promise<void>;
};

let providerHooks: ChannelProviderHooks = {};

export function registerChannelProviderHooks(hooks: ChannelProviderHooks) {
    providerHooks = hooks;
}

export function publicChannels(channels: ModelChannel[]): ModelChannel[] {
    return channels.map((channel) => ({
        ...channel,
        groups: channel.groups.map((group) => ({
            ...group,
            apiKey: "",
            hasApiKey: Boolean(group.apiKey || group.hasApiKey),
        })),
    }));
}

function isEmptyPlaceholderChannel(ch: ModelChannel): boolean {
    return (
        ch.id === "default" &&
        !ch.baseUrl.trim() &&
        ch.groups.every((g) => !g.apiKey && !g.hasApiKey && g.models.length === 0)
    );
}

async function resolveEffectiveAllowedCaps(virtual: ModelChannel[]): Promise<AllowedUserCapabilities> {
    if (providerHooks.resolveAllowedUserCapabilities) {
        return providerHooks.resolveAllowedUserCapabilities(virtual);
    }
    const allow = (await providerHooks.canUseUserChannels?.(virtual)) ?? true;
    return allow ? "all" : new Set<string>();
}

function filterUserChannelsByCapabilities(
    channels: ModelChannel[],
    allowed: AllowedUserCapabilities,
): ModelChannel[] {
    if (allowed === "all") return channels;
    if (allowed.size === 0) return [];
    return channels.map((ch) => ({
        ...ch,
        groups: ch.groups.map((g) => ({
            ...g,
            models: g.models.filter((m) => allowed.has(m.capability)),
        })),
    }));
}

export async function readChannels(storage: FsStorage): Promise<ModelChannel[]> {
    if (providerHooks.isAuthenticated && !providerHooks.isAuthenticated()) {
        return [];
    }
    const virtual = (await providerHooks.resolveVirtualChannels?.()) ?? [];
    const virtualIds = new Set(virtual.map((ch) => ch.id));
    const allowedCaps = await resolveEffectiveAllowedCaps(virtual);
    const saved = await storage.read<ModelChannel[]>("privateChannels", "channels");
    let userChannels = (saved?.value ?? []).filter((ch) => !virtualIds.has(ch.id));
    if (virtual.length > 0) {
        userChannels = userChannels.filter((ch) => !isEmptyPlaceholderChannel(ch));
    }
    return filterUserChannelsByCapabilities(userChannels, allowedCaps);
}

export async function listMergedPublicChannels(
    storage: FsStorage,
): Promise<{ channels: ModelChannel[] } | null> {
    if (providerHooks.isAuthenticated && !providerHooks.isAuthenticated()) {
        return { channels: [] };
    }
    const virtual = (await providerHooks.resolveVirtualChannels?.()) ?? [];
    const virtualIds = new Set(virtual.map((ch) => ch.id));
    const allowedCaps = await resolveEffectiveAllowedCaps(virtual);

    const saved = await storage.read<ModelChannel[]>("privateChannels", "channels");
    let userChannels = (saved?.value ?? []).filter((ch) => !virtualIds.has(ch.id));
    if (virtual.length > 0) {
        userChannels = userChannels.filter((ch) => !isEmptyPlaceholderChannel(ch));
    }
    const effectiveUserChannels = filterUserChannelsByCapabilities(userChannels, allowedCaps);

    const merged = [...publicChannels(virtual), ...publicChannels(effectiveUserChannels)];
    if (merged.length === 0 && !saved?.value) {
        return null;
    }
    return { channels: merged };
}

export async function saveChannels(storage: FsStorage, channels: ModelChannel[], clientId: string) {
    if (providerHooks.isAuthenticated && !providerHooks.isAuthenticated()) {
        throw new StorageError("STORAGE_UNAVAILABLE");
    }
    const virtual = (await providerHooks.resolveVirtualChannels?.()) ?? [];
    const virtualIds = new Set(virtual.map((ch) => ch.id));
    const userOnly = channels.filter((ch) => !virtualIds.has(ch.id));

    await providerHooks.validateSaveChannels?.(userOnly, virtual);

    const previous = await storage.read<ModelChannel[]>("privateChannels", "channels");
    const value = userOnly.map((channel) => ({
        ...channel,
        groups: channel.groups.map((group) => {
            const saved = previous?.value
                ?.find((item) => item.id === channel.id)
                ?.groups.find((item) => item.id === group.id);
            if (!group.apiKey && group.hasApiKey && !saved?.apiKey) {
                throw new StorageError("STORAGE_INVALID");
            }
            return {
                ...group,
                apiKey: group.apiKey || (group.hasApiKey ? saved!.apiKey : ""),
                hasApiKey: undefined,
            };
        }),
    }));
    await storage.save("privateChannels", "channels", value, clientId);
    const merged = await listMergedPublicChannels(storage);
    return { channels: merged?.channels ?? publicChannels(value) };
}

export async function findChannelGroup(storage: FsStorage, groupId: string) {
    if (providerHooks.isAuthenticated && !providerHooks.isAuthenticated()) {
        throw new Error("MODEL_CONFIG_MISSING");
    }
    const virtual = (await providerHooks.resolveVirtualChannels?.()) ?? [];
    for (const channel of virtual) {
        const group = channel.groups.find((item) => item.id === groupId);
        if (group) return { channel, group };
    }
    const allowedCaps = await resolveEffectiveAllowedCaps(virtual);
    if (allowedCaps !== "all" && allowedCaps.size === 0) {
        throw new Error("MODEL_CONFIG_MISSING");
    }
    const record = await storage.read<ModelChannel[]>("privateChannels", "channels");
    for (const channel of record?.value ?? []) {
        const group = channel.groups.find((item) => item.id === groupId);
        if (group) {
            if (allowedCaps === "all") return { channel, group };
            return {
                channel,
                group: {
                    ...group,
                    models: group.models.filter((m) => allowedCaps.has(m.capability)),
                },
            };
        }
    }
    throw new Error("MODEL_CONFIG_MISSING");
}
