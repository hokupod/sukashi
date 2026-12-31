#!/usr/bin/env node
'use strict';

function main() {
  if (process.platform !== 'linux' || !['x64', 'arm64'].includes(process.arch)) return 2;
  const fs = require('node:fs');
  const path = require('node:path');
  const { createHash } = require('node:crypto');
  const { spawnSync } = require('node:child_process');
  const pins = "__SUKASHI_PINS__";
  const script = fs.realpathSync(__filename);
  const scope = path.dirname(path.dirname(script));
  const platform = 'sukashi-linux-' + process.arch;
  if (path.basename(scope) !== '@hokupod' || path.basename(path.dirname(scope)) !== 'node_modules' ||
      script !== path.join(scope, 'sukashi', 'launcher.cjs')) return 2;

  for (const dir of [scope, path.join(scope, 'sukashi'), path.join(scope, platform)]) {
    const stat = fs.lstatSync(dir);
    if (!stat.isDirectory() || (stat.mode & 0o7022)) return 2;
  }

  function checkedFile(file, executable) {
    const stat = fs.lstatSync(file);
    const mode = executable ? 0o500 : 0o400;
    if (!stat.isFile() || (stat.mode & 0o7022) || (stat.mode & mode) !== mode ||
        (!executable && (stat.mode & 0o111))) throw new Error();
    return stat;
  }

  function verify(relative, executable) {
    const file = path.join(scope, relative);
    const expected = pins[relative];
    if (checkedFile(file, executable).size !== expected.bytes ||
        createHash('sha256').update(fs.readFileSync(file)).digest('hex') !== expected.sha256) {
      throw new Error();
    }
    return file;
  }

  checkedFile(script, true);
  verify('sukashi/package.json', false);
  verify(platform + '/package.json', false);
  const binary = verify(platform + '/sukashi', true);
  const result = spawnSync(binary, process.argv.slice(2), { env: {}, shell: false, stdio: 'inherit' });
  return result.error || result.signal || !Number.isInteger(result.status) ? 2 : result.status;
}

try {
  process.exitCode = main();
} catch {
  process.exitCode = 2;
}
