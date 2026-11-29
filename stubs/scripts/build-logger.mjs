// Build logger for the root Vite config (BUILD-01).
//
// CSS references `/brand/...` URLs (role icons and identity artwork from
// core/resources/brand). Those files are not part of the Vite bundle: the Go
// server serves them at runtime under /brand/. Vite therefore cannot resolve
// them at build time, leaves the URL unchanged (the intended result) and
// prints "<url> referenced in <file> didn't resolve at build time, it will
// remain unchanged to be resolved at runtime" for each one. brandAwareLogger
// drops exactly that warning for /brand/ URLs; every other warning, including
// the same warning for any non-/brand/ URL, is still printed.
import { createLogger } from 'vite'

const runtimeBrandUrlWarning =
  /^\s*\/brand\/\S+ referenced in \S+ didn't resolve at build time, it will remain unchanged to be resolved at runtime\s*$/

export function isRuntimeBrandUrlWarning(msg) {
  return typeof msg === 'string' && runtimeBrandUrlWarning.test(msg)
}

export function brandAwareLogger(logger = createLogger()) {
  const warn = logger.warn.bind(logger)
  const warnOnce = logger.warnOnce.bind(logger)
  logger.warn = (msg, options) => {
    if (!isRuntimeBrandUrlWarning(msg)) warn(msg, options)
  }
  logger.warnOnce = (msg, options) => {
    if (!isRuntimeBrandUrlWarning(msg)) warnOnce(msg, options)
  }
  return logger
}
