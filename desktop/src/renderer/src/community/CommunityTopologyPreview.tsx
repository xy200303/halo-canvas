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
        'relative overflow-hidden bg-tile [background-image:radial-gradient(color-mix(in_srgb,var(--foreground)_12%,transparent)_1px,transparent_1px)] [background-size:16px_16px]',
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
              stroke="color-mix(in srgb, var(--foreground) 20%, transparent)"
              strokeWidth={2.25}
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
                  rx={16}
                  fill="var(--card)"
                  stroke="var(--site-line)"
                  strokeWidth={1}
                />
                <rect
                  x={16}
                  y={16}
                  width={Math.max(60, kindLabel.length * 22 + 20)}
                  height={28}
                  rx={14}
                  fill="var(--tile)"
                />
                <text
                  x={27}
                  y={35}
                  fontSize={14}
                  fontWeight={600}
                  fill="var(--foreground)"
                >
                  {kindLabel}
                </text>
                <text
                  x={16}
                  y={68}
                  fontSize={18}
                  fontWeight={600}
                  fill="var(--foreground)"
                >
                  {shortTitle}
                </text>
                <rect
                  x={16}
                  y={86}
                  width={Math.max(48, node.rw - 32)}
                  height={Math.max(24, node.rh - 102)}
                  rx={10}
                  fill="var(--paper)"
                />
              </g>
            );
          })}
        </svg>
      ) : null}
    </div>
  );
}
