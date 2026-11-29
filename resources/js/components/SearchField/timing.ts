/**
 * The only search timing in the product (PERF-F10b). Typing waits this long
 * after the last keystroke before a search is sent; Enter and the clear
 * button bypass the wait. These are behaviour constants, not design tokens.
 */
export const SEARCH_DEBOUNCE_MS = 400

/**
 * The shortest text (in code points) that a remote search sends while the
 * person types. Enter ignores it; list toolbars use 1, local filters 0.
 */
export const SEARCH_MIN_LENGTH = 2
