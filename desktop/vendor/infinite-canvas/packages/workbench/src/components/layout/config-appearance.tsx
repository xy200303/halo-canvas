import { useEffect, useState } from "react";
import { Check } from "lucide-react";
import { layouts, themes } from "@infinite-canvas/plugin-sdk/builtin";
import { Button } from "@infinite-canvas/plugin-sdk/ui/button";
import { cn } from "@infinite-canvas/plugin-sdk/ui/utils";
import { applicationBinding, pluginRegistry } from "@workbench/lib/plugins/registry";
import { usePluginStore } from "@workbench/stores/use-plugin-store";
import { useThemeStore, type ThemeName } from "@workbench/stores/use-theme-store";

const cardClass = "flex min-w-0 cursor-pointer flex-col gap-2 rounded-xl border p-3 text-left transition-colors hover:bg-muted focus-visible:outline-2";

const BASE_COLOR_MODES: Array<{
    id: ThemeName;
    name: string;
    description: string;
    background: string;
    panel: string;
    border: string;
    text: string;
    muted: string;
    accent: string;
}> = [
    {
        id: "dark",
        name: "深色模式",
        description: "低眩光暗房工作台，适合长时间分镜与视觉创作。",
        background: "#141414",
        panel: "#1f1d1a",
        border: "#303030",
        text: "#fafaf9",
        muted: "#78716c",
        accent: "#e7e5e4",
    },
    {
        id: "light",
        name: "浅色模式",
        description: "明亮纸面工作台，适合日间审片与文档编排。",
        background: "#ffffff",
        panel: "#f5f5f4",
        border: "#e5e5e5",
        text: "#1c1917",
        muted: "#a8a29e",
        accent: "#1c1917",
    },
];

const UI_LANGUAGES: Array<{
    id: "zh-CN" | "en-US";
    name: string;
    description: string;
}> = [
    {
        id: "zh-CN",
        name: "简体中文",
        description: "主导航、会员中心与工作台状态提示使用简体中文展示。",
    },
    {
        id: "en-US",
        name: "English",
        description: "Display main navigation, membership center, and status prompts in English.",
    },
];

function Section({ title, empty, restoreDisabled, onRestore, children }: { title: string; empty?: string; restoreDisabled?: boolean; onRestore?: () => void; children: React.ReactNode[] }) {
    return <section className="mb-8" aria-label={title}>
        <div className="mb-3 flex items-center justify-between gap-3">
            <h3 className="m-0 text-sm font-semibold">{title}</h3>
            {onRestore ? <Button variant="ghost" size="sm" disabled={restoreDisabled} onClick={onRestore}>恢复默认</Button> : null}
        </div>
        {children.length ? <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">{children}</div> : empty ? <p className="m-0 text-sm text-(--channel-tertiary)">{empty}</p> : null}
    </section>;
}

export function ConfigAppearance() {
    usePluginStore((state) => state.revision);
    const currentTheme = useThemeStore((state) => state.theme);
    const themeSelection = useThemeStore((state) => state.selection);
    const setTheme = useThemeStore((state) => state.setTheme);
    const layoutSelection = usePluginStore((state) => state.layoutSelection);
    const pluginThemes = pluginRegistry.query(themes, applicationBinding);
    const pluginLayouts = pluginRegistry.query(layouts, applicationBinding);

    const [locale, setLocale] = useState<"zh-CN" | "en-US">("zh-CN");

    useEffect(() => {
        let active = true;
        const syncLocale = () => {
            void fetch("/api/halo/state")
                .then((res) => res.json() as Promise<{ data?: { locale?: string } }>)
                .then((payload) => {
                    if (!active) return;
                    setLocale(payload?.data?.locale === "en-US" ? "en-US" : "zh-CN");
                })
                .catch(() => {});
        };
        syncLocale();
        window.addEventListener("halocanvas:preferences-updated", syncLocale);
        return () => {
            active = false;
            window.removeEventListener("halocanvas:preferences-updated", syncLocale);
        };
    }, []);

    const handleSelectLocale = async (next: "zh-CN" | "en-US") => {
        setLocale(next);
        try {
            await fetch("/api/halo/preferences", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ locale: next }),
            });
            window.dispatchEvent(new CustomEvent("halocanvas:preferences-updated"));
        } catch {
            // Keep responsive local state
        }
    };

    return <>
        <Section title="颜色模式">
            {BASE_COLOR_MODES.map((mode) => {
                const active = themeSelection === null && currentTheme === mode.id;
                return <button
                    key={mode.id}
                    type="button"
                    aria-pressed={active}
                    className={cn(cardClass, active && "border-foreground")}
                    onClick={() => setTheme(mode.id)}
                >
                    <span aria-hidden className="flex h-14 overflow-hidden rounded-lg border" style={{ background: mode.background, borderColor: mode.border }}>
                        <span className="w-1/4" style={{ background: mode.panel }} />
                        <span className="flex flex-1 flex-col justify-center gap-1.5 px-2">
                            <span className="h-1.5 w-2/3 rounded-full" style={{ background: mode.text }} />
                            <span className="h-1.5 w-1/3 rounded-full" style={{ background: mode.muted }} />
                        </span>
                        <span className="m-2 w-4 rounded" style={{ background: mode.accent }} />
                    </span>
                    <span className="flex items-center gap-1.5 text-sm font-medium">
                        {mode.name}
                        {active ? <Check aria-hidden className="size-3.5" /> : null}
                    </span>
                    <span className="text-xs leading-5 text-(--channel-tertiary)">{mode.description}</span>
                </button>;
            })}
        </Section>

        <Section title="界面语言">
            {UI_LANGUAGES.map((lang) => {
                const active = locale === lang.id;
                return <button
                    key={lang.id}
                    type="button"
                    aria-pressed={active}
                    className={cn(cardClass, active && "border-foreground")}
                    onClick={() => void handleSelectLocale(lang.id)}
                >
                    <span className="flex items-center gap-1.5 text-sm font-medium">
                        {lang.name}
                        {active ? <Check aria-hidden className="size-3.5" /> : null}
                    </span>
                    <span className="text-xs leading-5 text-(--channel-tertiary)">{lang.description}</span>
                </button>;
            })}
        </Section>

        <Section title="主题配色" empty="安装主题插件后，可在这里选择更多配色。" restoreDisabled={themeSelection === null} onRestore={() => useThemeStore.setState({ selection: null })}>
            {pluginThemes.map(({ id, value }) => <button key={id} type="button" aria-pressed={themeSelection === id} className={cn(cardClass, themeSelection === id && "border-foreground")} onClick={() => useThemeStore.setState({ selection: id })}>
                <span aria-hidden className="flex h-14 overflow-hidden rounded-lg border" style={{ background: value.background, borderColor: value.border }}>
                    <span className="w-1/4" style={{ background: value.panel }} />
                    <span className="flex flex-1 flex-col justify-center gap-1.5 px-2">
                        <span className="h-1.5 w-2/3 rounded-full" style={{ background: value.text }} />
                        <span className="h-1.5 w-1/3 rounded-full" style={{ background: value.muted }} />
                    </span>
                    <span className="m-2 w-4 rounded" style={{ background: value.accent }} />
                </span>
                <span className="flex items-center gap-1.5 text-sm font-medium">{value.name}{themeSelection === id ? <Check aria-hidden className="size-3.5" /> : null}</span>
                <span className="text-xs leading-5 text-(--channel-tertiary)">{value.description}</span>
            </button>)}
        </Section>

        <Section title="页面布局" empty="安装布局插件后，可在这里切换导航样式。" restoreDisabled={layoutSelection === null} onRestore={() => usePluginStore.setState({ layoutSelection: null })}>
            {pluginLayouts.map(({ id, value }) => <button key={id} type="button" aria-pressed={layoutSelection === id} className={cn(cardClass, layoutSelection === id && "border-foreground")} onClick={() => usePluginStore.setState({ layoutSelection: id })}>
                <span className="flex items-center gap-1.5 text-sm font-medium">{value.name}{layoutSelection === id ? <Check aria-hidden className="size-3.5" /> : null}</span>
                <span className="text-xs leading-5 text-(--channel-tertiary)">{value.description}</span>
            </button>)}
        </Section>
    </>;
}
