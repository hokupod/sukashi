import { createHash } from 'node:crypto'

const evidenceFields = ['name', 'version', 'tarball', 'integrity']
const packageFields = ['name', 'version', 'tarball', 'requestedRange']
const packageName = /^(?:@[a-z0-9][a-z0-9._-]*\/)?[a-z0-9][a-z0-9._-]*$/
const stableVersion = /^(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}$/
const sha512 = /^sha512-[A-Za-z0-9+/]{85}[AQgw]==$/
const typedArrayPrototype = Object.getPrototypeOf(Uint8Array.prototype)

function denied() {
  return [{
    level: 'fatal',
    package: 'sukashi-policy',
    description: 'Package verification incomplete.',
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

function plainArray(records, limit) {
  return Array.isArray(records) && records.length >= 1 && records.length <= limit &&
    Object.getPrototypeOf(records) === Array.prototype &&
    Reflect.ownKeys(records).length === records.length + 1
}

function index(records, fields) {
  if (!plainArray(records, 8)) return null
  const evidence = fields === evidenceFields
  if (evidence && !Object.isFrozen(records)) return null
  const byName = new Map()
  for (let i = 0; i < records.length; i++) {
    if (!dataField(records, i)) return null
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
  try {
    const verified = index(approved, evidenceFields)
    if (verified?.size !== 1) return scanner
    if (Reflect.get(typedArrayPrototype, Symbol.toStringTag, stagedBytes) !== 'Uint8Array' ||
        !(Reflect.get(typedArrayPrototype, 'buffer', stagedBytes) instanceof ArrayBuffer)) return scanner
    const size = Reflect.get(typedArrayPrototype, 'byteLength', stagedBytes)
    if (size < 1 || size > 16 * 1024 * 1024) return scanner
    const [record] = verified.values()
    const digest = createHash('sha512').update(stagedBytes).digest('base64')
    if (record.integrity !== 'sha512-' + digest) return scanner
    return localScanner(record.name)
  } catch {
    return scanner
  }
}

function localScanner(name) {
  return Object.freeze({
    version: '1',
    async scan(input) {
      try {
        if (!plainRecord(input, ['packages'])) return denied()
        const records = input.packages
        if (!plainArray(records, 1) || !dataField(records, 0)) return denied()
        const record = records[0]
        if (!plainRecord(record, packageFields) || record.name !== name ||
            record.version !== './artifact.tgz' || record.tarball !== './artifact.tgz' ||
            record.requestedRange !== 'file:./artifact.tgz') return denied()
        return []
      } catch {
        return denied()
      }
    },
  })
}
