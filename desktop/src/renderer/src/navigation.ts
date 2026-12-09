import { FileText, Images, Maximize2, MessageSquare } from 'lucide-react';

export const navigationTools = [
  { slug: 'canvas', label: '无限画布', icon: Maximize2 },
  { slug: 'create', label: '对话创作', icon: MessageSquare },
  { slug: 'assets', label: '我的资产', icon: Images },
  { slug: 'prompts', label: '提示词库', icon: FileText },
] as const;
