import type { ReactNode } from 'react'

export interface HierarchyNode {
  id: string
  parent?: string
  name: string
  description?: string
  href?: string
  glyph?: string
  avatar?: string
  initials?: string
  meta?: ReactNode
  preserveState?: boolean
}

export interface HierarchyForest {
  nodes: HierarchyNode[]
  roots: HierarchyNode[]
  children: Map<string, HierarchyNode[]>
  depths: Map<string, number>
}

/** First occurrence wins. Removing a cyclic parent retains every real node. */
export function buildHierarchy(input: readonly HierarchyNode[]): HierarchyForest {
  const byID = new Map<string, HierarchyNode>()
  for (const node of input) {
    if (!byID.has(node.id)) byID.set(node.id, node)
  }
  const nodes = [...byID.values()]
  const parents = new Map<string, string>()
  for (const node of nodes) {
    if (node.parent !== undefined && byID.has(node.parent)) parents.set(node.id, node.parent)
  }

  // Each parent chain is visited once. A repeated active ID starts its cycle.
  const state = new Map<string, 'active' | 'done'>()
  for (const node of nodes) {
    if (state.has(node.id)) continue
    const path: string[] = []
    let cursor: string | undefined = node.id
    while (cursor !== undefined && !state.has(cursor)) {
      state.set(cursor, 'active')
      path.push(cursor)
      cursor = parents.get(cursor)
    }
    if (cursor !== undefined && state.get(cursor) === 'active') parents.delete(cursor)
    for (const id of path) state.set(id, 'done')
  }

  const roots: HierarchyNode[] = []
  const children = new Map<string, HierarchyNode[]>()
  for (const node of nodes) {
    const parent = parents.get(node.id)
    if (parent === undefined) roots.push(node)
    else {
      const siblings = children.get(parent) ?? []
      siblings.push(node)
      children.set(parent, siblings)
    }
  }
  const depths = new Map<string, number>()
  const queue = [...roots]
  for (const root of roots) depths.set(root.id, 0)
  for (let index = 0; index < queue.length; index++) {
    const node = queue[index]!
    for (const child of children.get(node.id) ?? []) {
      depths.set(child.id, depths.get(node.id)! + 1)
      queue.push(child)
    }
  }
  return { nodes, roots, children, depths }
}
