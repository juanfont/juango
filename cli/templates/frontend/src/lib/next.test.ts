import { describe, it, expect } from 'vitest'
import { safeNext } from './next'

// A ?next= only ever leads to a page of this site, never another site or the API.
describe('safeNext', () => {
  it.each([
    ['/items/7?x=1', '/items/7?x=1'],
    ['/?filter=open&sort=name', '/?filter=open&sort=name'],
    [null, null],
    ['', null],
    ['//evil.example/x', null],
    ['/\\evil.example', null],
    ['https://evil.example', null],
    ['items/7', null],
    ['/api/admin/users', null],
    ['/\t/evil.example', null],
    ['/.//evil.example', null],
    ['/x/..//evil.example', null],
  ])('%s is %s', (next, want) => {
    expect(safeNext(next)).toBe(want)
  })
})
