/**
 * 按最后一个中文或英文逗号拆分标题：前半段用纯色，逗号及后半段用品牌渐变强调。
 */
export function splitTitle(raw: string): { lead: string; accent: string } {
  const text = raw.trim();
  const idx = Math.max(text.lastIndexOf('，'), text.lastIndexOf(','));
  if (idx <= 0 || idx >= text.length - 1) {
    return { lead: text, accent: '' };
  }
  return {
    lead: text.slice(0, idx + 1),
    accent: text.slice(idx + 1).trim(),
  };
}
