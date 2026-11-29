/**
 * The shared feedback props that `corehttp.Page` sends on every answer:
 * the flashed notice, validation errors, general message and old input.
 * The Go adapter drops every prop a partial reload does not name, and
 * Inertia keeps the old value of a prop the answer leaves out, so a
 * partial reload that should clear earlier feedback must name them.
 */
export const FEEDBACK_PROPS = ['errors', 'message', 'old', 'notice'] as const

/**
 * The `only` list for a partial reload after which earlier feedback no
 * longer applies (a search, or closing a form drawer): the page's own
 * props followed by the shared feedback props, without duplicates.
 */
export function withFeedback(only: readonly string[]): string[] {
  return [...new Set([...only, ...FEEDBACK_PROPS])]
}
