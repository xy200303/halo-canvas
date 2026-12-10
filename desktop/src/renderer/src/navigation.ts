import { FileText, Images, LayoutGrid, Sparkles } from 'lucide-react';

export const navigationTools = [
  { slug: 'canvas', label: '我的画布', icon: LayoutGrid },
  { slug: 'create', label: '单品快出', icon: Sparkles },
  { slug: 'assets', label: '资产与音色', icon: Images },
  { slug: 'prompts', label: '提示词库', icon: FileText },
] as const;
