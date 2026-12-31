// Test host only. Both filenames are fixed by the isolated staging protocol.
import { Buffer } from 'node:buffer'
import { closeSync, constants, fstatSync, openSync, readSync } from 'node:fs'
import { createLocalScanner, scanner as stop } from './scanner.mjs'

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

function select() {
  try {
    const record = JSON.parse(read('./approved.json', 1024).toString('utf8'))
    const approved = Object.freeze([Object.freeze(record)])
    return createLocalScanner(approved, read('./artifact.tgz', 16 * 1024 * 1024))
  } catch {
    return stop
  }
}

export const scanner = Object.freeze({
  version: '1',
  async scan(input) {
    const advice = await select().scan(input)
    console.error(advice.length === 0 ? 'fixture-accepted' : 'fixture-stopped')
    return advice
  },
})
