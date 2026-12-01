import { createHash } from 'node:crypto';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import path from 'node:path';

const [root] = process.argv.slice(2);
if (!root) throw new Error('Expected the published application directory.');

const modules = path.join(root, 'node_modules');
const temporaryRoot = /\.gorazana-(?:ui-stage|new-ui)-/;
const metadata = readFileSync(path.join(modules, '.modules.yaml'), 'utf8');
if (temporaryRoot.test(metadata)) {
  throw new Error('Published pnpm metadata still refers to a temporary application.');
}

const directories = [modules];
while (directories.length) {
  const directory = directories.pop();
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    if (entry.isSymbolicLink()) continue;
    const file = path.join(directory, entry.name);
    if (entry.isDirectory()) {
      directories.push(file);
      continue;
    }
    if (!entry.isFile() || path.basename(directory) !== '.bin') continue;
    for (const line of readFileSync(file, 'utf8').split(/\r?\n/)) {
      if (/\b(?:NODE_PATH|new_node_path)\b/i.test(line) && temporaryRoot.test(line)) {
        throw new Error(`Published pnpm command ${path.relative(modules, file)} still uses a temporary NODE_PATH.`);
      }
    }
  }
}

const manifest = path.join(modules, '@gorazana', 'ui-react', 'dist', 'install.json');
const info = statSync(manifest, { bigint: true });
const digest = createHash('sha256').update(readFileSync(manifest)).digest('hex');
process.stdout.write(`${info.dev}:${info.ino}:${digest}\n`);
