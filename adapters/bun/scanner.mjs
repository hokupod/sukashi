import { createHash } from 'node:crypto'

const evidenceFields = ['name', 'version', 'tarball', 'integrity']
const packageFields = ['name', 'version', 'tarball', 'requestedRange']
const packageName = /^(?:@[a-z0-9][a-z0-9._-]*\/)?[a-z0-9][a-z0-9._-]*$/
const stableVersion = /^(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}$/
const sha512 = /^sha512-[A-Za-z0-9+/]{85}[AQgw]==$/
const typedArrayPrototype = Object.getPrototypeOf(Uint8Array.prototype)

function denied(partialPair = false) {
  return [{
    level: 'fatal',
    package: 'sukashi-policy',
    description: partialPair
      ? 'Incomplete local pair. Recheck both archives and use a full offline install with a new project and empty cache.'
      : 'Package verification incomplete.',
  }]
}

export const scanner = Object.freeze({ version: '1', async scan() { return denied() } })

function dataField(value, key) {
  const field = Object.getOwnPropertyDescriptor(value, key)
  return field?.enumerable && Object.hasOwn(field, 'value')
}

function plainRecord(value, fields) {
  if (!value || typeof value !== 'object') return false
  const prototype = Object.getPrototypeOf(value)
  return (prototype === Object.prototype || prototype === null) &&
    Reflect.ownKeys(value).length === fields.length && fields.every(key => dataField(value, key))
}

function plainArray(records, min, max = min) {
  if (!Array.isArray(records) || records.length < min || records.length > max ||
      Object.getPrototypeOf(records) !== Array.prototype ||
      Reflect.ownKeys(records).length !== records.length + 1) return false
  for (let i = 0; i < records.length; i++) {
    if (!dataField(records, i)) return false
  }
  return true
}

function index(records, fields) {
  if (!plainArray(records, 1, 8)) return null
  const evidence = fields === evidenceFields
  if (evidence && !Object.isFrozen(records)) return null
  const byName = new Map()
  for (let i = 0; i < records.length; i++) {
    const record = records[i]
    if (!plainRecord(record, fields)) return null
    const { name, version, tarball } = record
    if (typeof name !== 'string' || name.length > 214 || !packageName.test(name) ||
        typeof version !== 'string' || version.length > 29 || !stableVersion.test(version) ||
        byName.has(name)) return null
    const base = name.slice(name.lastIndexOf('/') + 1)
    if (tarball !== `https://registry.npmjs.org/${name}/-/${base}-${version}.tgz`) return null
    if (evidence) {
      const { integrity } = record
      if (!Object.isFrozen(record) || typeof integrity !== 'string' ||
          integrity.length !== 95 || !sha512.test(integrity)) return null
    } else if (record.requestedRange !== version) return null
    byName.set(name, record)
  }
  return byName
}

export function createScanner(approved, selected) {
  const versions = new Map()
  try {
    if (approved === selected) return scanner
    const verified = index(approved, evidenceFields)
    const pinned = index(selected, evidenceFields)
    if (!verified || !pinned || verified.size !== pinned.size) return scanner
    for (const [name, record] of verified) {
      const choice = pinned.get(name)
      if (!choice || record === choice || record.version !== choice.version ||
          record.integrity !== choice.integrity) return scanner
      versions.set(name, record.version)
    }
  } catch {
    return scanner
  }

  return Object.freeze({
    version: '1',
    async scan(input) {
      try {
        if (!plainRecord(input, ['packages'])) return denied()
        const requested = index(input.packages, packageFields)
        if (!requested || requested.size !== versions.size) return denied()
        for (const [name, record] of requested) {
          if (versions.get(name) !== record.version) return denied()
        }
        return []
      } catch {
        return denied()
      }
    },
  })
}

export function createLocalScanner(approved, stagedBytes) {
  return bindLocal(approved, [stagedBytes], 1)
}

export function createLocalPairScanner(approved, stagedBytes) {
  return bindLocal(approved, stagedBytes, 2)
}

function bindLocal(approved, views, count) {
  try {
    const verified = index(approved, evidenceFields)
    if (verified?.size !== count || !plainArray(views, count)) return scanner
    if (count === 2 && approved[0].integrity === approved[1].integrity) return scanner
    const files = new Map()
    let remaining = 16 * 1024 * 1024
    for (const { name, version, integrity } of verified.values()) {
      const bytes = views[files.size]
      if (Reflect.get(typedArrayPrototype, Symbol.toStringTag, bytes) !== 'Uint8Array' ||
          !(Reflect.get(typedArrayPrototype, 'buffer', bytes) instanceof ArrayBuffer)) return scanner
      const size = Reflect.get(typedArrayPrototype, 'byteLength', bytes)
      if (size < 1 || size > remaining) return scanner
      remaining -= size
      const digest = createHash('sha512').update(bytes).digest('base64')
      if (integrity !== 'sha512-' + digest) return scanner
      files.set(name, count === 1 ? './artifact.tgz' : `./artifact-${files.size + 1}-${version}.tgz`)
    }
    return localScanner(files)
  } catch {
    return scanner
  }
}

function localScanner(files) {
  return Object.freeze({
    version: '1',
    async scan(input) {
      try {
        if (!plainRecord(input, ['packages'])) return denied()
        const records = input.packages
        if (!plainArray(records, 1, files.size)) return denied()
        const remaining = new Map(files)
        for (let i = 0; i < records.length; i++) {
          const record = records[i]
          if (!plainRecord(record, packageFields)) return denied()
          const file = remaining.get(record.name)
          if (!file || record.version !== file || record.tarball !== file ||
              record.requestedRange !== 'file:' + file) return denied()
          remaining.delete(record.name)
        }
        return remaining.size === 0 ? [] : denied(true)
      } catch {
        return denied()
      }
    },
  })
}
