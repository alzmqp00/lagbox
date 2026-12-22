// A build that keeps everything in memory until the end, as many of them do.
const { createHash } = require('node:crypto')
const source = 'export const value = (a, b) => a * b + 1;\n'.repeat(40)
const bundles = []
for (let i = 0; i < 160; i++) {
  const modules = []
  for (let k = 0; k < 2000; k++) modules.push(`// module ${i}/${k}\n${source}`)
  bundles.push({ name: `chunk-${i}`, code: Buffer.from(modules.join('')), map: Buffer.alloc(5 << 20, i) })
}
// The names of the files get a hash of what is in them, so all of it is read once more,
// and again whenever a name changes inside another file.
for (;;) {
  for (const b of bundles) b.hash = createHash('sha256').update(b.code).update(b.map).digest('hex')
}
