import { useMemo } from 'react';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import type { CommunityPreviewEdge, CommunityPreviewNode } from './communityApi';

const NODE_TYPE_BADGE: Record<string, string> = {
  text: '文本',
  image: '画面',
  video: '视频',
  audio: '声音',
  group: '分组',
};

export function CommunityTopologyPreview({
  nodes,
  edges,
  className,
}: {
  nodes: CommunityPreviewNode[];
  edges: CommunityPreviewEdge[];
  className?: string;
}) {
  const layout = useMemo(() => {
    if (!nodes.length) return null;
    let minX = Infinity;
    let minY = Infinity;
    let maxX = -Infinity;
    let maxY = -Infinity;

    for (const n of nodes) {
      const w = n.width > 0 ? n.width : 280;
      const h = n.height > 0 ? n.height : 200;
      minX = Math.min(minX, n.x);
      minY = Math.min(minY, n.y);
      maxX = Math.max(maxX, n.x + w);
      maxY = Math.max(maxY, n.y + h);
    }

    const padX = 110;
    const padY = 90;
    const viewW = Math.max(640, maxX - minX + padX * 2);
    const viewH = Math.max(400, maxY - minY + padY * 2);
    const offsetX = -minX + padX;
    const offsetY = -minY + padY;

    const mappedNodes = nodes.map((n) => {
      const w = Math.max(180, Math.min(340, n.width || 280));
      const h = Math.max(120, Math.min(280, n.height || 200));
      return {
        ...n,
        rx: n.x + offsetX,
        ry: n.y + offsetY,
        rw: w,
        rh: h,
      };
    });

    const byId = new Map(mappedNodes.map((n) => [n.id, n]));
    const mappedEdges = edges
      .map((e, i) => {
        const from = byId.get(e.from_node_id);
        const to = byId.get(e.to_node_id);
        if (!from || !to) return null;
        const x1 = from.rx + from.rw;
        const y1 = from.ry + from.rh * 0.5;
        const x2 = to.rx;
        const y2 = to.ry + to.rh * 0.5;
        const dx = Math.max(54, Math.abs(x2 - x1) * 0.45);
        return {
          key: `${e.from_node_id}-${e.to_node_id}-${i}`,
          d: `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`,
        };
      })
      .filter((item): item is { key: string; d: string } => item !== null);

    return { viewBox: `0 0 ${viewW} ${viewH}`, mappedNodes, mappedEdges };
  }, [edges, nodes]);

  return (
    <div
      className={cn(
        'relative overflow-hidden bg-[#efeae1] bg-[radial-gradient(rgba(120,113,108,0.22)_1px,transparent_1px)] [background-size:14px_14px] dark:bg-stone-900/90 dark:bg-[radial-gradient(rgba(245,245,244,0.12)_1px,transparent_1px)]',
        className,
      )}
    >
      {layout ? (
        <svg
          viewBox={layout.viewBox}
          preserveAspectRatio="xMidYMid meet"
          className="size-full select-none"
          aria-hidden="true"
        >
          {layout.mappedEdges.map((edge) => (
            <path
              key={edge.key}
              d={edge.d}
              fill="none"
              stroke="currentColor"
              strokeWidth={3}
              className="text-stone-400/75 dark:text-stone-500/70"
            />
          ))}

          {layout.mappedNodes.map((node) => {
            const kindLabel = NODE_TYPE_BADGE[node.type] ?? '节点';
            const shortTitle = Array.from(node.title || kindLabel)
              .slice(0, 11)
              .join('');
            return (
              <g key={node.id} transform={`translate(${node.rx}, ${node.ry})`}>
                <rect
                  width={node.rw}
                  height={node.rh}
                  rx={18}
                  className="fill-white/95 stroke-stone-300/90 dark:fill-stone-800/95 dark:stroke-stone-700"
                  strokeWidth={2.5}
                />
                <rect
                  x={16}
                  y={16}
                  width={Math.max(58, kindLabel.length * 22 + 18)}
                  height={28}
                  rx={8}
                  className="fill-stone-100 dark:fill-stone-700/80"
                />
                <text
                  x={26}
                  y={35}
                  fontSize={16}
                  fontWeight={600}
                  className="fill-stone-600 dark:fill-stone-300"
                >
                  {kindLabel}
                </text>
                <text
                  x={16}
                  y={68}
                  fontSize={20}
                  fontWeight={600}
                  className="fill-stone-900 dark:fill-stone-100"
                >
                  {shortTitle}
                </text>
                <rect
                  x={16}
                  y={86}
                  width={Math.max(48, node.rw - 32)}
                  height={Math.max(24, node.rh - 102)}
                  rx={10}
                  className="fill-stone-100/85 dark:fill-stone-900/65"
                />
              </g>
            );
          })}
        </svg>
      ) : null}
    </div>
  );
}
