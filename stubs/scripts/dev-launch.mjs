// npm run dev entry (LEFT-03). `go run ./dev` exits 1 whenever the go
// command itself receives Ctrl+C, even when the program it ran stopped
// cleanly and exited 0 (cmd/go marks an interrupted run as failed), so npm
// reported every normal stop as a failed script. This launcher builds the
// small ./dev program once (seconds; Go's build cache keeps it quick) and
// runs it directly, with the same flags. It ignores Ctrl+C itself: the
// terminal delivers it to the whole process group, ./dev (artisan dev)
// stops its children and exits 0, and this script exits with that status.
// A child killed by the interrupt itself also counts as a clean stop.
import { spawnSync, spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// launcherPath is where the ./dev program is built, under the gitignored
// storage/framework/dev beside the application binary.
export function launcherPath(root, platform = process.platform) {
  return path.join(root, 'storage', 'framework', 'dev', platform === 'win32' ? 'launcher.exe' : 'launcher')
}

// buildArgs is the go command line that builds ./dev to output.
export function buildArgs(output) {
  return ['build', '-o', output, './dev']
}

// exitStatus maps how the launched program ended to this script's status:
// its own code, 0 when the interrupt or a terminate request stopped it, and
// 1 for any other signal.
export function exitStatus(code, signal) {
  if (typeof code === 'number') return code
  if (signal === 'SIGINT' || signal === 'SIGTERM') return 0
  return 1
}

function main() {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
  const output = launcherPath(root)
  mkdirSync(path.dirname(output), { recursive: true })
  const build = spawnSync('go', buildArgs(output), { cwd: root, stdio: 'inherit' })
  if (build.error) {
    console.error('dev: the go command could not run:', build.error.message)
    process.exit(1)
  }
  if (build.status !== 0) process.exit(exitStatus(build.status, build.signal))
  // The child receives the terminal's signals itself; this process waits.
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, () => {})
  const child = spawn(output, process.argv.slice(2), { cwd: root, stdio: 'inherit' })
  child.on('error', (error) => {
    console.error('dev: could not start the launcher:', error.message)
    process.exit(1)
  })
  child.on('exit', (code, signal) => process.exit(exitStatus(code, signal)))
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main()
