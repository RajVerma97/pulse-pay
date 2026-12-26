import { sleep } from './format'

// Counts data records the same way Go's CSV reader treats them: quoted
// newlines stay within a record and blank lines are skipped. The header record
// is excluded.
export async function countDataRows(file: Blob): Promise<number> {
  const chunkSize = 2 * 1024 * 1024
  let records = 0
  let lineHasContent = false
  let inQuotes = false
  for (let offset = 0; offset < file.size; offset += chunkSize) {
    const buffer = new Uint8Array(
      await file.slice(offset, offset + chunkSize).arrayBuffer(),
    )
    for (let i = 0; i < buffer.length; i++) {
      const byte = buffer[i]
      if (byte === 34) {
        // Escaped quotes ("") toggle twice and keep the quoted state.
        inQuotes = !inQuotes
        lineHasContent = true
      } else if (byte === 10 && !inQuotes) {
        if (lineHasContent) records++
        lineHasContent = false
      } else if (byte !== 13) {
        lineHasContent = true
      }
    }
    // Yield occasionally so large files don't freeze the UI thread.
    if (offset % (chunkSize * 4) === 0) await sleep(0)
  }
  if (lineHasContent) records++
  return Math.max(0, records - 1)
}
