import { describe, expect, it } from 'vitest'
import { buildHierarchy, type HierarchyNode } from './model'

describe('buildHierarchy', () => {
  it('keeps first IDs, real parents and input order while promoting missing parents to roots', () => {
    const first = { id: 'a', name: 'First' }
    const forest = buildHierarchy([
      { id: 'child', parent: 'a', name: 'Child' },
      first,
      { id: 'a', parent: 'child', name: 'Duplicate' },
      { id: 'orphan', parent: 'missing', name: 'Orphan' },
    ])
    expect(forest.nodes).toHaveLength(3)
    expect(forest.roots).toEqual([first, { id: 'orphan', parent: 'missing', name: 'Orphan' }])
    expect(forest.children.get('a')?.map(node => node.id)).toEqual(['child'])
    expect(forest.depths.get('child')).toBe(1)
  })

  it('cuts self and multi-node cycles deterministically and makes every unique node reachable', () => {
    const nodes = [
      { id: 'leaf', parent: 'b', name: 'Leaf' },
      { id: 'a', parent: 'b', name: 'A' },
      { id: 'b', parent: 'c', name: 'B' },
      { id: 'c', parent: 'a', name: 'C' },
      { id: 'self', parent: 'self', name: 'Self' },
    ]
    const forest = buildHierarchy(nodes)
    expect(forest.roots.map(node => node.id)).toEqual(['b', 'self'])
    expect(buildHierarchy(nodes)).toEqual(forest)
    const queue = [...forest.roots]
    const visited: string[] = []
    for (let index = 0; index < queue.length; index++) {
      const node = queue[index]!
      visited.push(node.id)
      queue.push(...(forest.children.get(node.id) ?? []))
    }
    expect(new Set(visited).size).toBe(nodes.length)
    expect(visited).toHaveLength(nodes.length)
  })

  it('handles an empty forest, empty-string IDs and a deep reverse-ordered chain without recursion', () => {
    expect(buildHierarchy([]).roots).toEqual([])
    const emptyID = buildHierarchy([{ id: '', name: 'Root' }, { id: 'child', parent: '', name: 'Child' }])
    expect(emptyID.children.get('')?.[0]?.id).toBe('child')
    const nodes: HierarchyNode[] = Array.from({ length: 10000 }, (_, index) => ({
      id: String(index), name: String(index), parent: index ? String(index - 1) : undefined,
    })).reverse()
    const forest = buildHierarchy(nodes)
    expect(forest.roots.map(node => node.id)).toEqual(['0'])
    expect(forest.depths.get('9999')).toBe(9999)
  })
})
