// Development only. Accept only the fresh, synthetic fixture from dev/packagecheck.
// This is not a general-purpose verifier or a source of installer authority.
import { createHash } from 'node:crypto'
import { openSync, readSync, closeSync } from 'node:fs'
import { join, isAbsolute } from 'node:path'
import { createScanner } from './scanner.mjs'

const expected = '{"schema":"sukashi.package.v1","scope":"listed_artifacts","mode":"npm","status":"clean","error":"none","items":[{"id":1,"format":"tgz","status":"clean","problem":"none","bound":true,"reused":false,"startup":0,"uninspected":0,"unicode":{"schema":"sukashi.v1","status":"clean","entries":2,"files":2,"context":0,"review":0,"suspicious":0,"issues":0,"omitted":0,"records":[]}}]}\n'

function read(fd, max) {
  const buffer = Buffer.alloc(max + 1)
  let length = 0
  while (length <= max) {
    const n = readSync(fd, buffer, length, buffer.length - length)
    if (n === 0) return buffer.subarray(0, length)
    length += n
  }
  throw new Error()
}

async function check(dir) {
  if (!isAbsolute(dir) || !read(0, 1024).equals(Buffer.from(expected))) return false
  function file(name) {
    const fd = openSync(join(dir, name), 'r')
    try { return read(fd, 4096) } finally { closeSync(fd) }
  }
  const name = 'sukashi-sample'
  const locked = JSON.parse(file('package-lock.json')).packages['node_modules/' + name]
  const { version, resolved: tarball, integrity } = locked
  const sri = bytes => 'sha512-' + createHash('sha512').update(bytes).digest('base64')
  const evidence = value => Object.freeze([Object.freeze({ name, version, tarball, integrity: value })])
  const approved = evidence(integrity)
  const request = { packages: [{ name, version, requestedRange: version, tarball }] }
  const match = createScanner(approved, evidence(sri(file('notes.tgz'))))
  const other = createScanner(approved, evidence(sri(file('different.tgz'))))
  const denied = await other.scan(request)
  return (await match.scan(request)).length === 0 && denied.length === 1 && denied[0].level === 'fatal'
}

try {
  if (await check(process.argv[2])) console.log('PASS Bun adapter fixture: approved bytes match, different bytes stop')
  else process.exitCode = 2
} catch {
  process.exitCode = 2
}
