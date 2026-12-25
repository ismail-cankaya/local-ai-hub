export const MAX_FILE_BYTES = 25 * 2 ** 20

export async function toBase64(file: Blob): Promise<string> {
  const url = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
  return url.slice(url.indexOf(',') + 1)
}

const MAX_PIXELS = 1_600_000
const MAX_SIDE = 4000

/** Görseli küçültüp JPEG yapar ve base64 döner; gömülü konum gibi bilgiler de böylece silinir. */
export async function shrink(file: Blob): Promise<string> {
  const bitmap = await createImageBitmap(file)
  const scale = Math.min(1, Math.sqrt(MAX_PIXELS / (bitmap.width * bitmap.height)), MAX_SIDE / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(bitmap.width * scale))
  canvas.height = Math.max(1, Math.round(bitmap.height * scale))
  const draw = canvas.getContext('2d')!
  draw.fillStyle = '#fff' // JPEG saydamlık taşımaz
  draw.fillRect(0, 0, canvas.width, canvas.height)
  draw.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  return canvas.toDataURL('image/jpeg', 0.9).split(',')[1]!
}
