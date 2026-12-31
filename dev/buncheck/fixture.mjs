// Test host only. All paths refer to the local fixtures.
import { Buffer } from 'node:buffer'
import { closeSync, constants, fstatSync, openSync, readSync } from 'node:fs'
import { createLocalPairScanner, createLocalScanner, scanner as stop } from './scanner.mjs'

function read(name, limit) {
  const { O_RDONLY, O_NOFOLLOW, O_NONBLOCK } = constants
  const fd = openSync(new URL(name, import.meta.url), O_RDONLY | O_NOFOLLOW | O_NONBLOCK)
  try {
    const stat = fstatSync(fd)
    if (!stat.isFile() || stat.nlink !== 1 || (stat.mode & 0o222) ||
        stat.size < 1 || stat.size > limit) throw new Error()
    const bytes = Buffer.alloc(stat.size + 1)
    let n = 0
    while (n < bytes.length) {
      const got = readSync(fd, bytes, n, bytes.length - n)
      if (!got) break
      n += got
    }
    if (n !== stat.size) throw new Error()
    return bytes.subarray(0, n)
  } finally {
    closeSync(fd)
  }
}

function select(record) {
  const limit = 16 * 1024 * 1024
  if (!Array.isArray(record)) {
    const approved = Object.freeze([Object.freeze(record)])
    return createLocalScanner(approved, read('./artifact.tgz', limit))
  }
  if (record.length !== 2 || record[0].version !== '1.0.0') return stop
  const first = read('./artifact-1-1.0.0.tgz', limit)
  const remaining = limit - first.length
  let second
  switch (record[1].version) {
    case '1.0.0':
      second = read('./artifact-2-1.0.0.tgz', remaining)
      break
    case '1.1.0':
      second = read('./artifact-2-1.1.0.tgz', remaining)
      break
    default:
      return stop
  }
  return createLocalPairScanner(Object.freeze(record.map(Object.freeze)), [first, second])
}

export const scanner = Object.freeze({
  version: '1',
  async scan(input) {
    try {
      const record = JSON.parse(read('./approved.json', 1024).toString('utf8'))
      const policy = select(record)
      const advice = await policy.scan(input)
      const partial = policy !== stop && Array.isArray(record) && input.packages.length === 1
      if (advice.length === 0) console.error('fixture-accepted')
      else console.error(partial ? 'fixture-partial' : 'fixture-stopped')
      return advice
    } catch {
      console.error('fixture-stopped')
      return stop.scan(input)
    }
  },
})
