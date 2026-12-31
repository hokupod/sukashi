import assert from 'node:assert/strict'
import { Buffer } from 'node:buffer'
import { createHash } from 'node:crypto'
import test from 'node:test'
import { createLocalPairScanner, createLocalScanner, createScanner, scanner } from './scanner.mjs'

const denied = [{
  level: 'fatal',
  package: 'sukashi-policy',
  description: 'Package verification incomplete.',
}]

function artifact(name, version = '1.2.3', bytes = name) {
  const base = name.split('/').at(-1)
  return {
    name, version,
    tarball: `https://registry.npmjs.org/${name}/-/${base}-${version}.tgz`,
    integrity: 'sha512-' + createHash('sha512').update(bytes).digest('base64'),
  }
}

function evidence(...records) {
  return Object.freeze(records.map(record => Object.freeze({ ...record })))
}

function request(...records) {
  return {
    packages: records.map(({ name, version, tarball }) => ({
      name, version, requestedRange: version, tarball,
    })),
  }
}

const a = artifact('paper')
const b = artifact('@sample/pencil')
const first = evidence(a)
const second = evidence(a)
const check = createScanner(first, second)

test('the standalone scanner always returns a fixed fatal advisory', async () => {
  assert.equal(scanner.version, '1')
  assert.deepEqual(await scanner.scan(request(a)), denied)
  assert.deepEqual(await scanner.scan({}), denied)
  assert.deepEqual(await scanner.scan(), denied)
})

test('requires matching sets of pinned artifacts, independent of order', async () => {
  const pair = createScanner(evidence(a, b), evidence(b, a))
  assert.equal(pair.version, '1')
  assert.deepEqual(await pair.scan(request(a, b)), [])
  assert.deepEqual(await pair.scan(request(b, a)), [])
  assert.deepEqual(await pair.scan(request(a)), denied)
  assert.deepEqual(await pair.scan(request(a, a)), denied)
  assert.deepEqual(await pair.scan(request(a, artifact('ink'))), denied)
  assert.deepEqual(await check.scan(request(a, b)), denied)
  assert.deepEqual(await check.scan(request(artifact(a.name, '1.2.4'))), denied)
  for (const other of [a, artifact(a.name, '1.2.4')]) {
    const repeated = createScanner(evidence(a, other), evidence(a, other))
    assert.deepEqual(await repeated.scan(request(a, other)), denied)
  }
})

test('the host must supply distinct, frozen, complete evidence on both sides', async () => {
  for (const invalid of [
    undefined, false, a.tarball, evidence(), [first[0]], Object.freeze([a]),
    first, Object.freeze([first[0]]), evidence(a, a), evidence(a, b), evidence(b),
    evidence({ ...a, integrity: b.integrity }), evidence({ ...a, verified: true }),
    evidence(artifact(a.name, '2.0.0')),
    evidence({ ...a, tarball: a.tarball + '?test=sample' }),
  ]) {
    for (const adapter of [createScanner(first, invalid), createScanner(invalid, first)]) {
      assert.deepEqual(await adapter.scan(request(a)), denied)
    }
  }
})

test('matching strings still require canonical SHA-512 and registry coordinates', async () => {
  const maximum = artifact('p'.repeat(214), '999999999.999999999.999999999')
  const allowed = createScanner(evidence(maximum), evidence(maximum))
  assert.deepEqual(await allowed.scan(request(maximum)), [])
  for (const record of [
    ...['', true, 'sha512-sample', a.integrity.slice(0, -2),
      a.integrity.slice(0, -3) + 'B==', a.integrity.replace('sha512', 'sha256'),
    ].map(integrity => ({ ...a, integrity })),
    artifact('Paper'), artifact('one/two'), artifact('p'.repeat(215)),
    artifact('paper', '01.2.3'), artifact('paper', '1.2.3-rc.1'),
    artifact('paper', '1000000000.2.3'),
    { ...a, tarball: 'https://example.invalid/paper/-/paper-1.2.3.tgz' },
    { ...a, tarball: a.tarball + '?test=sample' },
    { ...a, tarball: b.tarball },
  ]) {
    const adapter = createScanner(evidence(record), evidence(record))
    assert.deepEqual(await adapter.scan(request(record)), denied)
  }
})

test('unsupported request shapes and nonexact versions return no input text', async () => {
  const [entry] = request(a).packages
  for (const input of [
    undefined, null, {}, request(), { packages: {} }, { packages: [null] },
    { ...request(a), detail: 'fixture' }, { packages: new Array(1) },
    ...[
      { name: null }, { requestedRange: '^1.2.3' }, { requestedRange: '1.0.0' },
      { tarball: a.tarball + '?edition=summer' }, { tarball: 'file:paper.tgz' },
      { requestedRange: undefined }, { integrity: a.integrity },
    ].map(fields => ({ packages: [{ ...entry, ...fields }] })),
  ]) {
    assert.deepEqual(await check.scan(input), denied)
  }
  assert.deepEqual(await check.scan(request(a)), [])
})

test('admission stops beyond the eight-artifact batch limit', async () => {
  for (const count of [8, 9]) {
    const batch = Array.from({ length: count }, (_, index) => artifact('item-' + index))
    const adapter = createScanner(evidence(...batch), evidence(...batch))
    assert.deepEqual(await adapter.scan(request(...batch)), count === 8 ? [] : denied)
  }
})

function localEntry(name, file) {
  return { name, version: file, requestedRange: 'file:' + file, tarball: file }
}
const local = localEntry(a.name, './artifact.tgz')
const localRequest = { packages: [local] }
const staged = new TextEncoder().encode(a.name)

test('local admission binds one frozen approval to the staged byte view', async () => {
  for (const bytes of [staged, Buffer.from(' paper ').subarray(1, 6)]) {
    const adapter = createLocalScanner(first, bytes)
    assert.equal(adapter.version, '1')
    assert.deepEqual(await adapter.scan(localRequest), [])
    assert.deepEqual(await adapter.scan(request(a)), denied)
  }
  const scoped = createLocalScanner(evidence(b), Buffer.from(b.name))
  assert.deepEqual(await scoped.scan({ packages: [{ ...local, name: b.name }] }), [])
  assert.deepEqual(await scoped.scan(localRequest), denied)
  assert.deepEqual(await scanner.scan(localRequest), denied)
  assert.deepEqual(await check.scan(localRequest), denied)
})

test('invalid approvals and mismatched bytes yield the deny-only scanner', () => {
  for (const invalid of [
    undefined, evidence(), [first[0]], Object.freeze([a]), evidence(a, a), evidence(a, b),
    evidence({ ...a, integrity: b.integrity }), evidence({ ...a, tarball: local.tarball }),
    evidence({ ...a, extra: 'fixture' }), evidence({ ...a, version: undefined }),
  ]) {
    assert.equal(createLocalScanner(invalid, staged), scanner)
  }
  for (const bytes of [undefined, a.name, Array.from(staged), staged.buffer, Buffer.from('linen')]) {
    assert.equal(createLocalScanner(first, bytes), scanner)
  }
})

test('local bytes must be Uint8Array data between 1 byte and 16 MiB inclusive', async () => {
  const limit = 16 * 1024 * 1024
  for (const size of [0, 1, limit, limit + 1]) {
    const bytes = new Uint8Array(size)
    const approved = evidence(artifact(a.name, a.version, bytes))
    const expected = size === 1 || size === limit ? [] : denied
    assert.deepEqual(await createLocalScanner(approved, bytes).scan(localRequest), expected)
  }
  const words = new Uint16Array([1])
  assert.equal(createLocalScanner(evidence(artifact(a.name, a.version, words)), words), scanner)
  const shared = new Uint8Array(new SharedArrayBuffer(staged.length))
  shared.set(staged)
  assert.equal(createLocalScanner(first, shared), scanner)
})

test('only the exact single local tarball request passes, without echoing input', async () => {
  const adapter = createLocalScanner(first, staged)
  for (const input of [
    undefined, null, {}, { ...localRequest, detail: 'fixture' },
    { packages: [] }, { packages: [local, local] }, { packages: new Array(1) },
    { packages: Object.assign([local], { extra: 'fixture' }) },
    { packages: [null] }, { packages: [Object.create(local)] },
    { packages: [Object.defineProperty({ ...local }, 'name', { enumerable: false })] },
    ...[
      { name: b.name }, { version: a.version }, { requestedRange: 'file:artifact.tgz' },
      { tarball: './another.tgz' }, { integrity: a.integrity },
    ].map(fields => ({ packages: [{ ...local, ...fields }] })),
  ]) {
    assert.deepEqual(await adapter.scan(input), denied)
  }
  for (const key of Object.keys(local)) {
    const partial = { ...local }
    delete partial[key]
    assert.deepEqual(await adapter.scan({ packages: [partial] }), denied)
  }
  assert.deepEqual(await adapter.scan(localRequest), [])
})

const approvals = evidence(a, b)
const views = [staged, Buffer.from(' @sample/pencil ').subarray(1, -1)]
const slot1 = localEntry(a.name, './artifact-1-1.2.3.tgz')
const slot2 = localEntry(b.name, './artifact-2-1.2.3.tgz')
const pairRequest = { packages: [slot1, slot2] }

test('local pairs bind approval order to slots and accept either notification order', async () => {
  const pair = createLocalPairScanner(approvals, views)
  assert.equal(pair.version, '1')
  assert.deepEqual(await pair.scan(pairRequest), [])
  assert.deepEqual(await pair.scan({ packages: [slot2, slot1] }), [])
  assert.deepEqual(await pair.scan(localRequest), denied)
  assert.deepEqual(await createLocalScanner(first, staged).scan(pairRequest), denied)
  assert.equal(createLocalScanner(approvals, views), scanner)

  const updated = artifact(b.name, '1.2.4', 'pencil 2')
  const next = createLocalPairScanner(evidence(a, updated), [staged, Buffer.from('pencil 2')])
  const nextRequest = { packages: [slot1, localEntry(b.name, './artifact-2-1.2.4.tgz')] }
  assert.deepEqual(await next.scan(nextRequest), [])
  assert.deepEqual(await next.scan(pairRequest), denied)
  assert.deepEqual(await pair.scan(nextRequest), denied)
})

test('local pairs require both frozen approvals and an exact dense array of matching views', () => {
  for (const invalid of [
    first, evidence(a, a), evidence(a, b, artifact('ink')), [...approvals],
    Object.freeze([first[0], b]), evidence(b, a), evidence(artifact(a.name, '1.2'), b),
    evidence(a, { ...b, tarball: slot2.tarball }), evidence(a, { ...b, extra: true }),
  ]) {
    assert.equal(createLocalPairScanner(invalid, views), scanner)
  }
  const shared = new Uint8Array(new SharedArrayBuffer(views[1].length))
  shared.set(views[1])
  for (const invalid of [
    undefined, staged, [staged], new Array(2), [...views, staged], { ...views, length: 2 },
    Object.defineProperty([...views], 1, { enumerable: false }),
    Object.assign([...views], { extra: true }), [staged, shared], [staged, b.name],
    [views[1], staged], [staged, staged], [views[1], views[1]],
  ]) {
    assert.equal(createLocalPairScanner(approvals, invalid), scanner)
  }
  const repeated = evidence(a, artifact(b.name, b.version, staged))
  assert.equal(createLocalPairScanner(repeated, [staged, staged.slice()]), scanner)
})

test('local pairs require one byte per slot and allow 16 MiB in total', async () => {
  const limit = 16 * 1024 * 1024
  for (const [left, right, expected] of [
    [0, 1, denied], [1, 0, denied], [1, limit - 1, []], [limit, 1, denied],
  ]) {
    const bytes = [new Uint8Array(left), new Uint8Array(right)]
    const approved = evidence(artifact(a.name, a.version, bytes[0]), artifact(b.name, b.version, bytes[1]))
    assert.deepEqual(await createLocalPairScanner(approved, bytes).scan(pairRequest), expected)
  }
})

test('a single known member of a pair returns the fixed full-install diagnostic', async () => {
  const pair = createLocalPairScanner(approvals, views)
  for (const slot of [slot1, slot2]) {
    assert.deepEqual(await pair.scan({ packages: [slot] }), [{
      level: 'fatal',
      package: 'sukashi-policy',
      description: 'Incomplete local pair. Recheck both archives and use a full offline install with a new project and empty cache.',
    }])
  }
})

test('invalid or unmatched local notifications return the fixed default advisory', async () => {
  const pair = createLocalPairScanner(approvals, views)
  for (const packages of [
    [], [local], [slot1, slot1], [slot2, slot2], [slot1, slot2, slot1],
    [slot1, null], new Array(2), [slot1, { ...slot2, name: 'ink' }],
    [slot1, localEntry(b.name, slot1.tarball)], [local, slot2],
    ...[
      { version: b.version }, { requestedRange: slot2.tarball },
      { tarball: b.tarball }, { integrity: b.integrity },
    ].map(fields => [slot1, { ...slot2, ...fields }]),
  ]) {
    assert.deepEqual(await pair.scan({ packages }), denied)
  }
  assert.deepEqual(await pair.scan(pairRequest), [])
})
