import type { Server } from 'node:http';
import type { Express, RequestHandler } from 'express';
import type { LucideIcon } from 'lucide-react';
import type {
  ButtonHTMLAttributes,
  ComponentType,
  Context,
  InputHTMLAttributes,
  ReactNode,
} from 'react';
import type { ZodTypeAny } from 'zod';

interface SharedCanvasNodeItem {
  id: string;
  type: string;
  title: string;
  width: number;
  height: number;
  position: { x: number; y: number };
  metadata?: Record<string, unknown>;
}

interface SharedCanvasProject {
  id: string;
  title: string;
  createdAt?: string;
  updatedAt?: string;
  nodes?: SharedCanvasNodeItem[];
  connections?: Array<Record<string, unknown>>;
  viewport?: { x: number; y: number; k: number };
}

interface SharedAiConfig {
  model: string;
  textModel: string;
  imageModel: string;
  videoModel: string;
  audioModel: string;
  size: string;
  quality: string;
  count: string;
  vquality: string;
  videoSize: string;
  videoSeconds: string;
  audioVoice: string;
  audioFormat: string;
  audioSpeed: string;
  audioInstructions: string;
  systemPrompt: string;
  reasoningEffort: string;
  channels: unknown[];
}

interface SharedAgentChatImage {
  storageKey: string;
  name: string;
  width: number;
  height: number;
  bytes: number;
  mimeType: string;
}

type SharedAsset =
  | {
      id: string;
      kind: 'image';
      title: string;
      source: string;
      note?: string;
      coverUrl: string;
      folderId?: string;
      createdAt: string;
      updatedAt: string;
      metadata?: Record<string, unknown>;
      data: {
        storageKey: string;
        dataUrl?: string;
        width: number;
        height: number;
        bytes: number;
        mimeType: string;
      };
    }
  | {
      id: string;
      kind: 'video' | 'audio';
      title: string;
      source: string;
      note?: string;
      coverUrl: string;
      folderId?: string;
      createdAt: string;
      updatedAt: string;
      metadata?: Record<string, unknown>;
      data: {
        storageKey: string;
        url?: string;
        width: number;
        height: number;
        bytes: number;
        mimeType: string;
      };
    }
  | {
      id: string;
      kind: 'text';
      title: string;
      source: string;
      note?: string;
      coverUrl: string;
      folderId?: string;
      createdAt: string;
      updatedAt: string;
      metadata?: Record<string, unknown>;
      data: {
        content: string;
      };
    };

declare module '@infinite-canvas/server' {
  export type WebHost = {
    middleware: RequestHandler;
    close: () => Promise<void>;
  };

  export type LocalWeb =
    | { directory: string }
    | { create: (http: Server) => Promise<WebHost> };

  export interface ServerModelChannel {
    id: string;
    name: string;
    baseUrl: string;
    groups: Array<{
      id: string;
      name: string;
      apiKey: string;
      hasApiKey?: boolean;
      models: Array<{
        name: string;
        capability: 'image' | 'video' | 'text' | 'audio';
        scriptId?: string;
      }>;
    }>;
  }

  export function registerChannelProviderHooks(hooks: {
    isAuthenticated?: () => boolean;
    resolveVirtualChannels?: () => Promise<ServerModelChannel[]>;
    canUseUserChannels?: (virtualChannels: ServerModelChannel[]) => Promise<boolean>;
    resolveAllowedUserCapabilities?: (
      virtualChannels: ServerModelChannel[],
    ) => Promise<ReadonlySet<string> | 'all'>;
    validateSaveChannels?: (
      userChannels: ServerModelChannel[],
      virtualChannels: ServerModelChannel[],
    ) => Promise<void>;
  }): void;

  export function registerPluginRegistryHook(fn: () => string | null): void;

  export function registerPublicMediaUploadHook(
    fn: ((blob: Blob, signal?: AbortSignal) => Promise<string>) | null,
  ): void;

  export function startLocalServer(options: {
    dataDirectory: string;
    web: LocalWeb;
    port: number;
    skipThirdPartyPlugins?: boolean;
    mcp?: Record<string, unknown>;
    extendApp?: (app: Express, getUrl: () => string) => void;
  }): Promise<{
    url: string;
    close: () => Promise<void>;
  }>;
}

declare module '@infinite-canvas/server/config' {
  export const DEFAULT_PORT: number;
  export function saveConfig(config: { url: string; mcp?: Record<string, unknown> }): void;
}

declare module '@infinite-canvas/plugin-sdk' {
  export interface CommandContract<TInput = unknown, TOutput = unknown> {
    readonly id: string;
    readonly scope: 'application' | 'workspace' | 'project' | 'view';
    readonly input: ZodTypeAny;
    readonly output: ZodTypeAny;
    readonly __in?: TInput;
    readonly __out?: TOutput;
  }

  export function defineCommand<TInputSchema extends ZodTypeAny, TOutputSchema extends ZodTypeAny>(spec: {
    id: string;
    scope: 'application' | 'workspace' | 'project' | 'view';
    input: TInputSchema;
    output: TOutputSchema;
  }): CommandContract;

  export interface CapabilityToken<T> {
    readonly id: string;
    readonly __cap?: T;
  }

  export interface PluginCommandExecutionContext {
    readonly signal: AbortSignal;
    readonly scope: { readonly projectId?: string; readonly workspaceId?: string };
    readonly capabilities: {
      use<T>(cap: CapabilityToken<T>): T;
    };
  }
}

declare module '@infinite-canvas/plugin-sdk/builtin' {
  import type { CapabilityToken, CommandContract, PluginCommandExecutionContext } from '@infinite-canvas/plugin-sdk';

  export interface ApplicationActionItem {
    id: string;
    type: 'action' | 'content' | 'route' | 'external';
    title: string;
    content?: ReactNode;
    icon?: ReactNode;
    to?: string;
    href?: string;
    run?: () => unknown | Promise<unknown>;
  }

  export interface ApplicationActionsContribution {
    transform: (args: {
      target: {
        region: string;
        variant?: 'default' | 'canvas';
        showConfig?: boolean;
        canvasScope?: { signal: AbortSignal };
      };
      items: readonly ApplicationActionItem[];
    }) => ApplicationActionItem[];
  }

  export interface ExtensionPoint<T> {
    readonly __brand?: T;
  }

  export interface CanvasNodeRecord {
    id: string;
    type: string;
    title: string;
    width: number;
    height: number;
    position: { x: number; y: number };
    metadata?: Record<string, unknown>;
  }

  export interface CanvasConnectionRecord {
    id: string;
    fromNodeId: string;
    toNodeId: string;
    kind?: string;
  }

  export interface CanvasSnapshotData {
    projectId: string;
    revision: number;
    nodes: CanvasNodeRecord[];
    connections: CanvasConnectionRecord[];
    selection: { nodeIds: string[]; connectionId: string | null };
    viewport: { x: number; y: number; k: number };
    canUndo: boolean;
    canRedo: boolean;
  }

  export interface CanvasSessionApi {
    snapshot(): CanvasSnapshotData;
    transact(tx: {
      ops: Array<Record<string, unknown>>;
      selection?: { nodeIds: string[]; connectionId: string | null };
      viewport?: { x: number; y: number; k: number };
    }): CanvasSnapshotData;
  }

  export interface PluginCommandContribution {
    command: CommandContract;
    title: string;
    locations?: Array<'canvas.extensions' | 'canvas.toolbar' | 'canvas.contextMenu'>;
    run: (input: Record<string, unknown>, context: PluginCommandExecutionContext) => unknown | Promise<unknown>;
  }

  export interface PluginAgentToolContribution {
    description: string;
    readOnly?: boolean;
    command: CommandContract;
  }

  export interface CallScriptContribution {
    name: string;
    description: string;
    capability: 'text' | 'image' | 'video' | 'audio';
    source: string;
    logo?: string;
    invertInDark?: boolean;
  }

  export interface PluginPageContribution {
    id: string;
    title: string;
    icon?: ReactNode;
    navigation?: boolean;
    Content: ComponentType;
  }

  export const applicationActions: ExtensionPoint<ApplicationActionsContribution>;
  export const commands: ExtensionPoint<PluginCommandContribution>;
  export const agentTools: ExtensionPoint<PluginAgentToolContribution>;
  export const callScripts: ExtensionPoint<CallScriptContribution>;
  export const pages: ExtensionPoint<PluginPageContribution>;
  export const canvasSession: CapabilityToken<CanvasSessionApi>;
}

declare module '@infinite-canvas/plugin-sdk/ui/button' {
  export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
    variant?: 'default' | 'destructive' | 'outline' | 'secondary' | 'ghost' | 'link';
    size?: 'default' | 'sm' | 'lg' | 'icon' | 'xs';
    asChild?: boolean;
  }
  export const Button: ComponentType<ButtonProps>;
}

declare module '@infinite-canvas/plugin-sdk/ui/input' {
  export type InputProps = InputHTMLAttributes<HTMLInputElement>;
  export const Input: ComponentType<InputProps>;
}

declare module '@infinite-canvas/plugin-sdk/ui/utils' {
  export function cn(...inputs: Array<string | false | null | undefined>): string;
}

declare module '@infinite-canvas/plugin-sdk/runtime' {
  export interface ScopeBinding {
    readonly signal: AbortSignal;
    readonly projectId?: string;
  }
}

declare module '@infinite-canvas/plugin-sdk/ui/popover' {
  export function Popover(props: { open?: boolean; onOpenChange?: (open: boolean) => void; children: ReactNode }): ReactNode;
  export function PopoverTrigger(props: { asChild?: boolean; children: ReactNode }): ReactNode;
  export function PopoverContent(props: {
    align?: 'start' | 'center' | 'end';
    side?: 'top' | 'right' | 'bottom' | 'left';
    collisionPadding?: number;
    className?: string;
    onOpenAutoFocus?: (event: Event) => void;
    children: ReactNode;
  }): ReactNode;
}

declare module '@infinite-canvas/shared/canvas/tools/types' {
  export type CanvasAgentOp =
    | {
        type: 'add_node';
        id?: string;
        nodeType?: 'text' | 'image' | 'video' | 'audio' | 'group';
        title?: string;
        position?: { x: number; y: number };
        width?: number;
        height?: number;
        metadata?: Record<string, unknown>;
      }
    | {
        type: 'connect_nodes';
        id?: string;
        fromNodeId: string;
        toNodeId: string;
      }
    | {
        type: 'select_nodes';
        ids: string[];
      }
    | {
        type: 'set_viewport';
        viewport: { x: number; y: number; k: number };
      };
}

declare module '@workbench/components/layout/app-top-bar' {
  export function AppTopBar(props: { notice?: ReactNode; actions: ReactNode }): ReactNode;
}

declare module '@workbench/components/layout/user-status-actions' {
  export function UserStatusActions(props?: {
    showConfig?: boolean;
    variant?: 'default' | 'canvas';
    region?: 'status' | 'canvas-leading';
    canvasScope?: { signal: AbortSignal };
  }): ReactNode;
}

declare module '@workbench/components/canvas/canvas-project-card' {
  export function CanvasProjectCard(props: { project: SharedCanvasProject }): ReactNode;
}

declare module '@workbench/components/canvas/canvas-delete-projects-dialog' {
  export function CanvasDeleteProjectsDialog(): ReactNode;
}

declare module '@workbench/lib/greeting' {
  export function greeting(now?: Date): string;
}

declare module '@workbench/constant/env' {
  export const APP_VERSION: string;
  export function getDocsUrl(): string;
  export function setDocsUrl(next: string): boolean;
}

declare module '@workbench/stores/use-create-session-store' {
  export interface CreateSessionItem {
    id: string;
    title: string;
    count: number;
    updatedAt?: number;
  }
  export interface CreateSessionStoreApi {
    sessions: CreateSessionItem[];
    hydrated: boolean;
    load: () => Promise<void>;
  }
  export const useCreateSessionStore: {
    <T>(selector: (state: CreateSessionStoreApi) => T): T;
    getState: () => CreateSessionStoreApi;
  };
}

declare module '@workbench/lib/plugins/registry' {
  import type { ExtensionPoint } from '@infinite-canvas/plugin-sdk/builtin';

  export const builtinPlugin: {
    extensions: {
      contribute<T>(
        point: ExtensionPoint<T>,
        entry: { id: string; value: T },
      ): void;
    };
  };
}

declare module '@infinite-canvas/workbench/startup/local' {
  export function startLocal(): Promise<void>;
}

declare module '@infinite-canvas/workbench/styles/app.css' {}

declare module '@infinite-canvas/workbench/components/layout/app-providers' {
  export function AppProviders(props: { children: ReactNode }): ReactNode;
}

declare module '@infinite-canvas/workbench/constant/navigation-tools' {
  export interface NavigationTool {
    readonly slug: string;
    readonly label: string;
    readonly icon: LucideIcon;
  }
  export interface PluginNavigationEntry {
    id: string;
    title: string;
    to: string;
    active: boolean;
    hidden?: boolean;
    label: ReactNode;
  }
  export const NavigationContext: Context<readonly NavigationTool[]>;
  export const NavigationCatalogContext: Context<readonly PluginNavigationEntry[]>;
}

declare module '@workbench/components/agent/canvas-mcp-bridge' {
  export function CanvasMcpBridge(): ReactNode;
}

declare module '@workbench/components/agent/agent-panel' {
  export function AgentPanel(): ReactNode;
}

declare module '@workbench/components/layout/app-config-modal' {
  export function AppConfigModal(props: { noticeOpen?: boolean }): ReactNode;
}

declare module '@workbench/components/layout/storage-notice' {
  export function StorageNotice(props: { children: (open: boolean) => ReactNode }): ReactNode;
}

declare module '@workbench/stores/canvas/use-canvas-store' {
  export type CanvasNodeItem = SharedCanvasNodeItem;
  export type CanvasProject = SharedCanvasProject;
  export interface CanvasStoreApi {
    hydrated: boolean;
    projects: CanvasProject[];
    load: () => Promise<void>;
    createProject: (title?: string) => string;
    importProject: (project: Partial<CanvasProject>) => string;
    deleteProjects: (ids: string[]) => Promise<void>;
  }
  export const useCanvasStore: {
    <T>(selector: (state: CanvasStoreApi) => T): T;
    getState: () => CanvasStoreApi;
  };
}

declare module '@workbench/stores/canvas/use-canvas-ui-store' {
  export interface CanvasUiStoreApi {
    selectedProjectIds: string[];
    setDeleteProjectIds: (ids: string[]) => void;
  }
  export const useCanvasUiStore: {
    <T>(selector: (state: CanvasUiStoreApi) => T): T;
    getState: () => CanvasUiStoreApi;
  };
}

declare module '@workbench/stores/use-config-store' {
  export type AiConfig = SharedAiConfig;
  export interface ConfigStoreApi {
    config: AiConfig;
    isConfigOpen: boolean;
    updateConfig: <K extends Exclude<keyof AiConfig, 'channels'>>(key: K, value: AiConfig[K]) => void;
    openConfigDialog: (shouldPromptContinue?: boolean, tab?: string, model?: string) => void;
    setConfigDialogOpen: (isOpen: boolean) => void;
  }
  export const useConfigStore: {
    <T>(selector: (state: ConfigStoreApi) => T): T;
    getState: () => ConfigStoreApi;
  };
}

declare module '@workbench/stores/use-theme-store' {
  export type ThemeName = 'light' | 'dark';
  export interface ThemeStoreApi {
    theme: ThemeName;
    setTheme: (theme: ThemeName) => void;
  }
  export const useThemeStore: {
    <T>(selector: (state: ThemeStoreApi) => T): T;
    getState: () => ThemeStoreApi;
  };
}

declare module '@workbench/stores/use-agent-chat-store' {
  export type AgentChatImage = SharedAgentChatImage;
}

declare module '@workbench/stores/use-agent-store' {
  export interface PendingCanvasAgentTask {
    projectId: string;
    prompt: string;
    images?: SharedAgentChatImage[];
  }
  export interface AgentStoreApi {
    panelOpen: boolean;
    pendingTask: PendingCanvasAgentTask | null;
    setPendingTask: (task: PendingCanvasAgentTask | null) => void;
    openPanel: () => void;
    closePanel: () => void;
    togglePanel: () => void;
  }
  export const useAgentStore: {
    <T>(selector: (state: AgentStoreApi) => T): T;
    getState: () => AgentStoreApi;
  };
}

declare module '@workbench/stores/use-plugin-store' {
  export interface PluginStoreState {
    revision: number;
  }
  export const usePluginStore: {
    <T>(selector: (state: PluginStoreState) => T): T;
    getState: () => PluginStoreState;
    setState: (
      updater: Partial<PluginStoreState> | ((prev: PluginStoreState) => Partial<PluginStoreState>),
    ) => void;
  };
}

declare module '@workbench/hooks/use-plugin-view-scope' {
  export function usePluginViewScope(viewId: string): { signal: AbortSignal } | null;
}

declare module '@workbench/lib/plugins/runtime' {
  import type { ExtensionPoint, PluginPageContribution } from '@infinite-canvas/plugin-sdk/builtin';
  export function getPluginContributions<T = PluginPageContribution>(
    point: ExtensionPoint<T>,
    binding?: { signal: AbortSignal } | null,
  ): Array<{
    entry: { id: string; pluginId: string };
    item: T;
  }>;
}

declare module '@infinite-canvas/workbench/components/plugins/plugin-contributions' {
  export function PluginPageView(): ReactNode;
}

declare module '@infinite-canvas/workbench/layouts/user-layout' {
  const UserLayout: ComponentType<{ children?: ReactNode }>;
  export default UserLayout;
}

declare module '@infinite-canvas/workbench/pages/assets' {
  const AssetsPage: ComponentType;
  export default AssetsPage;
}

declare module '@infinite-canvas/workbench/pages/canvas' {
  const CanvasPage: ComponentType;
  export default CanvasPage;
}

declare module '@infinite-canvas/workbench/pages/canvas/project' {
  const CanvasProjectPage: ComponentType;
  export default CanvasProjectPage;
}

declare module '@infinite-canvas/workbench/pages/create' {
  const CreatePage: ComponentType;
  export default CreatePage;
}

declare module '@infinite-canvas/workbench/pages/create/history' {
  const CreateHistoryPage: ComponentType;
  export default CreateHistoryPage;
}

declare module '@infinite-canvas/workbench/pages/home' {
  const HomePage: ComponentType;
  export default HomePage;
}

declare module '@infinite-canvas/workbench/pages/not-found' {
  const NotFound: ComponentType;
  export default NotFound;
}

declare module '@infinite-canvas/workbench/pages/prompts' {
  const PromptsPage: ComponentType;
  export default PromptsPage;
}

declare module '@workbench/pages/canvas/canvas-library.css' {}

declare module '@workbench/components/ui/sonner' {
  export const workbenchMessageOptions: {
    success: Record<string, unknown>;
    error: Record<string, unknown>;
    warning: Record<string, unknown>;
  };
}

declare module '@workbench/components/model-picker' {
  export function ModelPicker(props: {
    config: SharedAiConfig;
    value: string;
    capability: 'text' | 'image' | 'video' | 'audio';
    onChange: (model: string) => void;
    className?: string;
    onMissingConfig?: () => void;
  }): ReactNode;
}

declare module '@workbench/components/image-thumbnail' {
  export function ImageThumbnail(props: {
    storageKey: string;
    alt: string;
    className?: string;
  }): ReactNode;
}

declare module '@workbench/hooks/use-canvas-project-actions' {
  import type { ScopeBinding } from '@infinite-canvas/plugin-sdk/runtime';
  export function useCanvasProjectActions(scopeKey: string): {
    scope: ScopeBinding | null;
    createProject: (title?: string) => Promise<string | undefined>;
    deleteProjects: (ids: string[]) => Promise<void>;
    creating: boolean;
  };
}

declare module '@workbench/hooks/use-project-export' {
  export function useProjectExport(): (
    projects: SharedCanvasProject[],
    archiveName?: string,
  ) => Promise<void>;
}

declare module '@workbench/lib/canvas/work-archive' {
  export class ArchivePublishError extends Error {}
  export function importProjectArchive(file: File, signal?: AbortSignal): Promise<string[]>;
}

declare module '@workbench/lib/canvas/canvas-agent-ops' {
  import type { CanvasAgentOp } from '@infinite-canvas/shared/canvas/tools/types';
  export interface CanvasAgentSnapshot {
    projectId: string;
    title: string;
    nodes: SharedCanvasNodeItem[];
    connections: Array<{ id: string; fromNodeId: string; toNodeId: string }>;
    selectedNodeIds: string[];
    viewport: { x: number; y: number; k: number };
  }
  export function prepareCanvasAgentOps(
    snapshot: CanvasAgentSnapshot,
    ops: CanvasAgentOp[],
  ): {
    snapshot: CanvasAgentSnapshot;
    documentOps: Array<Record<string, unknown>>;
    generations: Array<{ nodeId: string; mode: string; prompt: string }>;
  };
}

declare module '@workbench/lib/canvas-theme' {
  export interface CanvasThemeTokens {
    toolbar: { panel: string; activeBg: string; border: string };
    node: { panel: string; stroke: string; text: string };
  }
  export const canvasThemes: Record<'light' | 'dark', CanvasThemeTokens>;
}

declare module '@workbench/services/create/logs' {
  export type CreateMode = 'agent' | 'image' | 'video' | 'audio';
}

declare module '@workbench/services/image-storage' {
  export function getImagePreviewRevision(): number;
  export function subscribeImagePreviews(listener: () => void): () => void;
  export function loadImagePreview(storageKey?: string): Promise<void>;
  export function imageBlobDimensions(
    blob: Blob,
    signal?: AbortSignal,
  ): Promise<{ width: number; height: number }>;
  export function saveImageBlob(blob: Blob): Promise<string>;
}

declare module '@workbench/stores/use-asset-store' {
  export type Asset = SharedAsset;

  export interface AssetStoreApi {
    assets: Asset[];
    updateAsset: (id: string, patch: Partial<Asset>) => void;
  }

  export function assetCoverUrl(asset: Asset): string;
  export const useAssetStore: {
    <T>(selector: (state: AssetStoreApi) => T): T;
    getState: () => AssetStoreApi;
  };
}

declare module '@workbench/services/asset-upload' {
  export function saveMediaAsset(
    source: Blob | string | null,
    kind: 'image' | 'video' | 'audio',
    details: {
      title: string;
      source: string;
      note?: string;
      coverUrl?: string;
      folderId?: string;
      metadata?: Record<string, unknown>;
    },
    signal?: AbortSignal,
    target?: SharedAsset,
  ): Promise<string>;
}
