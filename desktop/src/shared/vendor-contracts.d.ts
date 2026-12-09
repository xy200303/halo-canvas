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
      target: { region: string };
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
  export function CanvasProjectCard(props: {
    project: {
      id: string;
      title: string;
      createdAt?: string;
      updatedAt?: string;
      nodes?: Array<Record<string, unknown>>;
      connections?: Array<Record<string, unknown>>;
    };
  }): ReactNode;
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
  export interface CanvasProject {
    id: string;
    title: string;
    createdAt?: string;
    updatedAt?: string;
    nodes?: Array<Record<string, unknown>>;
    connections?: Array<Record<string, unknown>>;
  }
  export interface CanvasStoreApi {
    hydrated: boolean;
    projects: CanvasProject[];
    load: () => Promise<void>;
    createProject: (title?: string) => string;
    deleteProjects: (ids: string[]) => Promise<void>;
  }
  export const useCanvasStore: {
    <T>(selector: (state: CanvasStoreApi) => T): T;
    getState: () => CanvasStoreApi;
  };
}

declare module '@workbench/stores/use-config-store' {
  export interface ConfigStoreApi {
    isConfigOpen: boolean;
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

declare module '@workbench/stores/use-agent-store' {
  export interface AgentStoreApi {
    panelOpen: boolean;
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
