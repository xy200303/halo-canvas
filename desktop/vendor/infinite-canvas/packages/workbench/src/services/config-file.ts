import { defaultWorkspaceConfig } from "@infinite-canvas/shared/workspace-config";
import saveAs from "file-saver";

import { callScriptsSaved, updateCallScripts, useCallScriptStore } from "@workbench/stores/use-call-script-store";
import type { CallScript } from "@infinite-canvas/shared/models";
import { updateChannels, channelWrites, useConfigStore, type AiConfig } from "@workbench/stores/use-config-store";
import { workspaceConfigWrites, saveWorkspaceConfig } from "@workbench/stores/use-workspace-config-store";

type HaloAppConfigFile = {
    app: "halocanvas";
    version: 1;
    exportedAt: string;
    config: AiConfig;
    callScripts: { scripts: CallScript[]; removedBuiltinIds: string[] };
};

type LegacyUpstreamConfigFile = {
    app: "infinite-canvas";
    version: 7;
    config: AiConfig;
    callScripts: { scripts: CallScript[]; removedBuiltinIds: string[] };
};

export async function exportAppConfig() {
    await Promise.all([callScriptsSaved, channelWrites.flush(), workspaceConfigWrites.flush()]);
    const { config } = useConfigStore.getState();
    const userConfig: AiConfig = {
        ...config,
        channels: config.channels.filter((ch) => ch.id !== "halo-official"),
    };
    const { scripts, removedBuiltinIds } = useCallScriptStore.getState();
    const data: HaloAppConfigFile = {
        app: "halocanvas",
        version: 1,
        exportedAt: new Date().toISOString(),
        config: userConfig,
        callScripts: { scripts, removedBuiltinIds },
    };
    saveAs(new Blob([JSON.stringify(data, null, 2)], { type: "application/json;charset=utf-8" }), "halocanvas-config.json");
}

export async function importAppConfig(file: File) {
    let data: HaloAppConfigFile | LegacyUpstreamConfigFile;
    try {
        data = JSON.parse(await file.text());
    } catch {
        throw new Error("配置文件格式不正确");
    }
    const isHaloV1 = data?.app === "halocanvas" && data?.version === 1;
    const isLegacyV7 = data?.app === "infinite-canvas" && data?.version === 7;
    if (
        (!isHaloV1 && !isLegacyV7) ||
        !data.config ||
        !Array.isArray(data.config.channels) ||
        !Array.isArray(data.callScripts?.scripts) ||
        !Array.isArray(data.callScripts.removedBuiltinIds)
    ) {
        throw new Error("配置文件格式不正确");
    }
    const config = data.config;
    await Promise.all([channelWrites.flush(), workspaceConfigWrites.flush()]);
    const { scripts, removedBuiltinIds } = data.callScripts;
    await updateCallScripts(() => ({ scripts, removedBuiltinIds }));
    const currentGroups = useConfigStore.getState().config.channels.flatMap((channel) => channel.groups);
    const importedUserChannels = config.channels.filter((ch) => ch.id !== "halo-official");
    void updateChannels(
        importedUserChannels.map((channel) => ({
            ...channel,
            groups: channel.groups.map((group) => {
                const current = currentGroups.find((item) => item.id === group.id);
                return {
                    ...group,
                    hasApiKey: Boolean(group.apiKey || (group.hasApiKey && (current?.apiKey || current?.hasApiKey))),
                };
            }),
        })),
    );
    await channelWrites.flush();
    await saveWorkspaceConfig(defaultWorkspaceConfig);
    useConfigStore.setState({ config: { ...config, channels: useConfigStore.getState().config.channels } });
}
