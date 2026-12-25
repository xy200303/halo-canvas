export interface TreeItemBase<T = unknown> {
  id: string;
  label: string;
  code?: string;
  searchText?: string;
  disabled?: boolean;
  children?: TreeItemBase<T>[];
  data?: T;
}

export interface FlatTreeEntry<T = unknown> {
  node: TreeItemBase<T>;
  depth: number;
  parentId: string | null;
  hasChildren: boolean;
}

export function buildHierarchy<T>(
  items: readonly T[],
  options: {
    getId: (item: T) => string;
    getParentId: (item: T) => string | null | undefined;
    mapItem: (item: T) => Omit<TreeItemBase<T>, 'children'>;
  },
): TreeItemBase<T>[] {
  const byId = new Map<string, TreeItemBase<T>>();
  const parentOf = new Map<string, string | null>();

  for (const item of items) {
    const id = options.getId(item);
    const rawParent = options.getParentId(item) || null;
    byId.set(id, { ...options.mapItem(item), id, children: [] });
    parentOf.set(id, rawParent === id ? null : rawParent);
  }

  function createsCycle(nodeId: string, candidateParentId: string): boolean {
    let cursor: string | null | undefined = candidateParentId;
    const seen = new Set<string>([nodeId]);
    while (cursor) {
      if (seen.has(cursor)) return true;
      seen.add(cursor);
      cursor = parentOf.get(cursor);
    }
    return false;
  }

  const roots: TreeItemBase<T>[] = [];
  for (const [id, node] of byId.entries()) {
    const pid = parentOf.get(id);
    const parent = pid ? byId.get(pid) : undefined;
    if (parent && pid && !createsCycle(id, pid)) {
      parent.children!.push(node);
    } else {
      roots.push(node);
    }
  }
  return roots;
}

export function filterTree<T>(nodes: readonly TreeItemBase<T>[], rawQuery: string): TreeItemBase<T>[] {
  const keyword = rawQuery.trim().toLowerCase();
  if (!keyword) return [...nodes];

  function matches(node: TreeItemBase<T>): boolean {
    return (
      node.label.toLowerCase().includes(keyword) ||
      (node.code?.toLowerCase().includes(keyword) ?? false) ||
      (node.searchText?.toLowerCase().includes(keyword) ?? false)
    );
  }

  function walk(list: readonly TreeItemBase<T>[]): TreeItemBase<T>[] {
    const out: TreeItemBase<T>[] = [];
    for (const node of list) {
      const nextChildren = node.children?.length ? walk(node.children) : [];
      if (matches(node) || nextChildren.length > 0) {
        out.push({ ...node, children: nextChildren });
      }
    }
    return out;
  }

  return walk(nodes);
}

export function collectBranchIds<T>(nodes: readonly TreeItemBase<T>[]): string[] {
  const ids: string[] = [];
  function walk(list: readonly TreeItemBase<T>[]) {
    for (const node of list) {
      if (node.children && node.children.length > 0) {
        ids.push(node.id);
        walk(node.children);
      }
    }
  }
  walk(nodes);
  return ids;
}

export function countTreeNodes<T>(nodes: readonly TreeItemBase<T>[]): number {
  let count = 0;
  function walk(list: readonly TreeItemBase<T>[]) {
    for (const node of list) {
      count += 1;
      if (node.children?.length) walk(node.children);
    }
  }
  walk(nodes);
  return count;
}

export function findTreeNode<T>(nodes: readonly TreeItemBase<T>[], targetId: string): TreeItemBase<T> | undefined {
  if (!targetId) return undefined;
  for (const node of nodes) {
    if (node.id === targetId) return node;
    if (node.children?.length) {
      const hit = findTreeNode(node.children, targetId);
      if (hit) return hit;
    }
  }
  return undefined;
}

export function findAncestorIds<T>(nodes: readonly TreeItemBase<T>[], targetId: string): string[] {
  if (!targetId) return [];
  const trail: string[] = [];
  function walk(list: readonly TreeItemBase<T>[]): boolean {
    for (const node of list) {
      if (node.id === targetId) return true;
      if (node.children?.length) {
        trail.push(node.id);
        if (walk(node.children)) return true;
        trail.pop();
      }
    }
    return false;
  }
  walk(nodes);
  return trail;
}

export function findNodePathLabels<T>(nodes: readonly TreeItemBase<T>[], targetId: string): string[] {
  if (!targetId) return [];
  const labels: string[] = [];
  function walk(list: readonly TreeItemBase<T>[]): boolean {
    for (const node of list) {
      labels.push(node.label);
      if (node.id === targetId) return true;
      if (node.children?.length && walk(node.children)) return true;
      labels.pop();
    }
    return false;
  }
  walk(nodes);
  return labels;
}

export function flattenVisibleTree<T>(
  nodes: readonly TreeItemBase<T>[],
  isExpanded: (id: string) => boolean,
): FlatTreeEntry<T>[] {
  const flat: FlatTreeEntry<T>[] = [];
  function walk(list: readonly TreeItemBase<T>[], depth: number, parentId: string | null) {
    for (const node of list) {
      const hasChildren = Boolean(node.children && node.children.length > 0);
      flat.push({ node, depth, parentId, hasChildren });
      if (hasChildren && isExpanded(node.id)) {
        walk(node.children!, depth + 1, node.id);
      }
    }
  }
  walk(nodes, 0, null);
  return flat;
}
