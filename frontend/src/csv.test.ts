import { describe, expect, it } from 'vitest'
import { countDataRows } from './csv'

describe('countDataRows', () => {
  it.each([
    ['simple rows', 'h\n1\n2\n', 2],
    ['no trailing newline', 'h\n1\n2', 2],
    ['blank lines skipped', 'h\n1\n\n2\n', 2],
    ['CRLF and blank lines', 'h\r\n1\r\n\r\n2\r\n', 2],
    ['quoted newline stays in one record', 'h\n"a\nb",1\n2\n', 2],
    ['escaped quote', 'h\n"a""b",1\n2\n', 2],
    ['header only', 'h\n', 0],
    ['empty file', '', 0],
  ])('%s', async (_name, text, expected) => {
    await expect(countDataRows(new Blob([text]))).resolves.toBe(expected)
  })
})
