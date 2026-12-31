const evidenceFields = ['name', 'version', 'tarball', 'integrity']
const packageFields = ['name', 'version', 'tarball', 'requestedRange']
const packageName = /^(?:@[a-z0-9][a-z0-9._-]*\/)?[a-z0-9][a-z0-9._-]*$/
const stableVersion = /^(?:0|[1-9][0-9]{0,8})(?:\.(?:0|[1-9][0-9]{0,8})){2}$/
const sha512 = /^sha512-[A-Za-z0-9+/]{85}[AQgw]==$/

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

function index(records, fields) {
  if (!Array.isArray(records) || records.length < 1 || records.length > 8 ||
      Object.getPrototypeOf(records) !== Array.prototype ||
      Reflect.ownKeys(records).length !== records.length + 1) return null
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
