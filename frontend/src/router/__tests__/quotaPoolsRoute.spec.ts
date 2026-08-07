import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const routerSource = readFileSync(
  resolve(dirname(fileURLToPath(import.meta.url)), '../index.ts'),
  'utf8'
)

describe('shared quota pool route', () => {
  it('registers an authenticated admin route', () => {
    expect(routerSource).toContain("path: '/admin/quota-pools'")
    expect(routerSource).toContain("name: 'AdminQuotaPools'")
    expect(routerSource).toContain("titleKey: 'admin.quotaPools.title'")
  })
})
