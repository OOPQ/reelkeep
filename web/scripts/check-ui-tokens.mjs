import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve('src')
const violations = []

const checks = [
  { name: 'tiny arbitrary text size', re: /text-\[(?:8\.5|9|9\.5|10|10\.5|11|11\.5)px\]/g },
  { name: 'raw color-mix in TSX', re: /color-mix\(/g },
  { name: 'old radius variable', re: /rounded-\[var\(--radius-card\)\]/g },
  { name: 'old color variable class', re: /text-\[color:var\(--/g },
]

function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) walk(full)
    else if (entry.isFile() && entry.name.endsWith('.tsx')) {
      const text = fs.readFileSync(full, 'utf8')
      for (const check of checks) {
        check.re.lastIndex = 0
        let match
        while ((match = check.re.exec(text))) {
          const before = text.slice(0, match.index)
          const line = before.split('\n').length
          violations.push(`${path.relative(root, full)}:${line} ${check.name}: ${match[0]}`)
        }
      }
    }
  }
}

walk(root)
if (violations.length) {
  console.error(`UI token violations (${violations.length}):`)
  for (const violation of violations) console.error(`  ${violation}`)
  process.exit(1)
}
console.log('UI token check passed')
