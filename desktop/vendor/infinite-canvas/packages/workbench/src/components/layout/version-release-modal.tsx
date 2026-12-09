import { useCallback, useRef, type CSSProperties } from "react";
import { Dialog } from "radix-ui";
import { ArrowUpRight, Megaphone, X } from "lucide-react";

import { useVersionCheck } from "@workbench/hooks/use-version-check";
import { APP_VERSION } from "@workbench/constant/env";
import "./version-release-modal.css";

function getTagColor(type: string) {
    if (type === "新增" || type === "Added" || type === "更新") return "green";
    if (type === "修复" || type === "Fixed") return "red";
    if (type === "调整" || type === "Changed" || type === "优化") return "blue";
    if (type === "文档" || type === "Docs") return "purple";
    return "default";
}

type VersionReleaseModalProps = {
    className?: string;
    style?: CSSProperties;
};

export function VersionReleaseModal({ className, style }: VersionReleaseModalProps) {
    const {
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
    } = useVersionCheck();
    const trigger = useRef<HTMLButtonElement>(null);
    const scrollTop = useRef(0);
    const restoreScroll = useCallback((element: HTMLDivElement | null) => {
        if (element) element.scrollTop = scrollTop.current;
    }, []);

    return (
        <Dialog.Root
            open={open}
            onOpenChange={(next) => {
                if (!next && isMandatory) return;
                if (next) openReleaseModal();
                else setOpen(false);
            }}
        >
            <Dialog.Trigger asChild>
                <button
                    ref={trigger}
                    type="button"
                    title="版本更新与系统公告"
                    style={style}
                    className={
                        className ||
                        "shrink-0 cursor-pointer text-xs font-medium text-stone-500 transition hover:text-stone-950 dark:text-stone-400 dark:hover:text-white"
                    }
                >
                    <span className="relative inline-flex">
                        {APP_VERSION}
                        {hasNewVersion ? (
                            <span className="absolute -right-1.5 -top-1 size-1.5 rounded-full bg-green-500" />
                        ) : announcements.length > 0 ? (
                            <span className="absolute -right-1.5 -top-1 size-1.5 rounded-full bg-amber-500" />
                        ) : null}
                    </span>
                </button>
            </Dialog.Trigger>
            <Dialog.Portal>
                <Dialog.Overlay className="fixed inset-0 z-[1000] bg-black/45" />
                <Dialog.Content
                    aria-describedby={undefined}
                    onOpenAutoFocus={(event) => {
                        if (trigger.current?.matches(":focus-visible") && event.currentTarget instanceof HTMLElement) {
                            event.preventDefault();
                            event.currentTarget.focus({ preventScroll: true });
                        }
                    }}
                    className="workbench-dialog fixed left-1/2 top-1/2 z-[1000] flex max-h-[calc(100dvh_-_16px)] w-[calc(100%_-_16px)] max-w-[680px] -translate-x-1/2 -translate-y-1/2 flex-col rounded-[12px] bg-(--workbench-elevated-panel) px-6 py-5 text-(--workbench-elevated-text) outline-none focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-primary"
                >
                    {!isMandatory ? (
                        <Dialog.Close
                            aria-label="关闭"
                            className="absolute right-3 top-3 grid size-8 cursor-pointer place-items-center rounded text-current/50 transition hover:bg-muted hover:text-current"
                        >
                            <X aria-hidden className="size-5" />
                        </Dialog.Close>
                    ) : null}
                    <Dialog.Title className="mb-3 shrink-0 text-base font-semibold leading-6">
                        {isMandatory ? "发现必升新版本" : "版本更新与系统公告"}
                    </Dialog.Title>

                    <div className="mb-4 grid grid-cols-2 gap-3">
                        <div className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                            <div className="text-xs text-stone-500 dark:text-stone-400">当前客户端版本</div>
                            <div className="mt-1 text-base font-semibold text-stone-950 dark:text-stone-100">
                                {APP_VERSION}
                            </div>
                        </div>
                        <div className="rounded-lg border border-stone-200 p-3 dark:border-stone-800">
                            <div className="flex items-center justify-between gap-3">
                                <div className="text-xs text-stone-500 dark:text-stone-400">云端最新版本</div>
                                <button
                                    type="button"
                                    onClick={() => void checkLatestRelease(true)}
                                    className="cursor-pointer bg-transparent p-0 text-[11px] font-normal text-stone-400 underline-offset-2 transition hover:text-stone-700 hover:underline dark:text-stone-500 dark:hover:text-stone-300"
                                >
                                    {checking ? "检查中..." : "检查更新"}
                                </button>
                            </div>
                            <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
                                <span className="text-base font-semibold text-stone-950 dark:text-stone-100">
                                    {latestVersion}
                                </span>
                                {hasNewVersion && downloadUrl ? (
                                    <a
                                        href={downloadUrl}
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        className="inline-flex items-center gap-1 rounded-md bg-stone-950 px-2.5 py-1 text-xs font-medium text-white transition hover:opacity-90 dark:bg-stone-100 dark:text-stone-950"
                                    >
                                        <span>下载安装包</span>
                                        <ArrowUpRight className="size-3.5" />
                                    </a>
                                ) : null}
                            </div>
                        </div>
                    </div>

                    <div
                        ref={restoreScroll}
                        role="region"
                        aria-label="公告与版本记录"
                        tabIndex={0}
                        onScroll={(event) => {
                            scrollTop.current = event.currentTarget.scrollTop;
                        }}
                        className="min-h-0 max-h-[56vh] space-y-5 overflow-y-auto pr-2"
                    >
                        {announcements.length > 0 ? (
                            <section className="space-y-2.5">
                                <div className="flex items-center gap-1.5 text-xs font-medium text-stone-500 dark:text-stone-400">
                                    <Megaphone className="size-3.5" />
                                    <span>系统公告</span>
                                </div>
                                <div className="space-y-2">
                                    {announcements.map((ann) => (
                                        <div
                                            key={ann.id}
                                            className="rounded-lg border border-stone-200 bg-stone-50/70 px-3.5 py-3 dark:border-stone-800 dark:bg-stone-900/50"
                                        >
                                            <div className="flex items-center justify-between gap-2">
                                                <span className="text-sm font-semibold text-stone-950 dark:text-stone-100">
                                                    {ann.title}
                                                </span>
                                                {ann.created_at ? (
                                                    <span className="shrink-0 text-[11px] text-stone-400">
                                                        {ann.created_at.slice(0, 10)}
                                                    </span>
                                                ) : null}
                                            </div>
                                            <p className="m-0 mt-1 text-xs leading-5 text-stone-600 dark:text-stone-300">
                                                {ann.content}
                                            </p>
                                        </div>
                                    ))}
                                </div>
                            </section>
                        ) : null}

                        <section>
                            <div className="mb-2.5 text-xs font-medium text-stone-500 dark:text-stone-400">
                                版本发布记录
                            </div>
                            <ol className="release-timeline">
                                {releases.map((release, index) => (
                                    <li key={`${release.version}-${index}`}>
                                        <div className="flex flex-wrap items-center gap-2">
                                            <span className="text-sm font-semibold text-stone-950 dark:text-stone-100">
                                                {release.version === "Unreleased" ? "未发布" : release.version}
                                            </span>
                                            {release.date ? (
                                                <span className="text-xs text-stone-500 dark:text-stone-400">
                                                    {release.date}
                                                </span>
                                            ) : null}
                                            <div className="flex min-w-0 items-center gap-1.5">
                                                {release.version === latestVersion ? (
                                                    <span className="release-tag" data-tone="green">
                                                        最新
                                                    </span>
                                                ) : null}
                                                {release.version === APP_VERSION ? (
                                                    <span className="release-tag">当前</span>
                                                ) : null}
                                                {release.isMandatory ? (
                                                    <span className="release-tag" data-tone="red">
                                                        必升
                                                    </span>
                                                ) : null}
                                            </div>
                                        </div>
                                        <div className="mt-2 space-y-1.5">
                                            {release.items.map((item, itemIdx) => (
                                                <div
                                                    key={`${release.version}-${itemIdx}`}
                                                    className="flex items-start gap-2 text-sm leading-6 text-stone-700 dark:text-stone-300"
                                                >
                                                    <span className="release-tag" data-tone={getTagColor(item.type)}>
                                                        {item.type}
                                                    </span>
                                                    <span className="min-w-0 flex-1">{item.content}</span>
                                                </div>
                                            ))}
                                        </div>
                                    </li>
                                ))}
                            </ol>
                        </section>
                    </div>
                </Dialog.Content>
            </Dialog.Portal>
        </Dialog.Root>
    );
}
