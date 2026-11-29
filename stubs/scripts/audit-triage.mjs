// Full npm audit gate with a documented triage record (MAINT-018).
//
// Usage: node scripts/audit-triage.mjs <npm-audit.json> <triage.json>
//
// Policy (docs/security/maintenance.md, "Dependency triage policy"):
// - a high or critical advisory fails unless the triage record lists its
//   advisory ID with a reason and a review date that has not passed;
// - an expired triage entry fails, so every acceptance is reviewed again;
// - moderate and low advisories are printed, not gating;
// - a triage entry the report no longer contains is printed as stale.
// The production-only `npm audit --omit=dev --audit-level=high` gate runs
// separately and has no exceptions.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const gating = new Set(['high', 'critical'])

// advisories flattens an `npm audit --json` (npm 7+) report into one entry
// per advisory ID.
export function advisories(report) {
  if (!report || typeof report !== 'object' || !report.metadata || !report.vulnerabilities) {
    throw new Error('not an npm audit --json report (did npm audit fail to reach the registry?)')
  }
  const out = new Map()
  for (const [name, vulnerability] of Object.entries(report.vulnerabilities)) {
    for (const via of vulnerability.via ?? []) {
      if (typeof via !== 'object' || via === null) continue
      const id = String(via.source)
      const entry = out.get(id) ?? { id, severity: via.severity, package: via.name, title: via.title, url: via.url, paths: new Set() }
      entry.paths.add(name)
      out.set(id, entry)
    }
  }
  return [...out.values()].sort((a, b) => a.id.localeCompare(b.id))
}

// evaluate applies the policy and returns the failures and notes to print.
export function evaluate(report, triage, today) {
  const found = advisories(report)
  const accepted = new Map((triage.advisories ?? []).map((entry) => [String(entry.id), entry]))
  const failures = []
  const notes = []
  for (const advisory of found) {
    const entry = accepted.get(advisory.id)
    const label = `${advisory.id} ${advisory.severity} ${advisory.package}: ${advisory.title} (${advisory.url})`
    if (!gating.has(advisory.severity)) {
      notes.push(`not gating: ${label}`)
      continue
    }
    if (!entry) {
      failures.push(`untriaged: ${label}`)
      continue
    }
    if (!entry.reason || !/^\d{4}-\d{2}-\d{2}$/.test(entry.reviewBy ?? '')) {
      failures.push(`incomplete triage (reason and reviewBy YYYY-MM-DD required): ${label}`)
      continue
    }
    if (entry.reviewBy < today) {
      failures.push(`triage expired on ${entry.reviewBy}: ${label}`)
      continue
    }
    notes.push(`triaged until ${entry.reviewBy}: ${label}`)
  }
  const present = new Set(found.map((advisory) => advisory.id))
  for (const id of accepted.keys()) {
    if (!present.has(id)) notes.push(`stale triage entry ${id}: no longer reported, remove it`)
  }
  return { failures, notes }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [reportPath, triagePath] = process.argv.slice(2)
  if (!reportPath || !triagePath) {
    console.error('usage: node scripts/audit-triage.mjs <npm-audit.json> <triage.json>')
    process.exit(2)
  }
  const report = JSON.parse(readFileSync(reportPath, 'utf8'))
  const triage = JSON.parse(readFileSync(triagePath, 'utf8'))
  const { failures, notes } = evaluate(report, triage, new Date().toISOString().slice(0, 10))
  for (const note of notes) console.log(note)
  for (const failure of failures) console.error(failure)
  if (failures.length > 0) {
    console.error(`${failures.length} npm advisory finding(s) need triage: see docs/security/maintenance.md`)
    process.exit(1)
  }
  console.log('npm audit: every high or critical advisory is triaged.')
}
