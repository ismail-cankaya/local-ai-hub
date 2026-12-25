/** Önerilen modeller. Boyutlar 2026-12-25'te Ollama kitaplığının künye dosyalarından okundu. */
export const catalog = [
  { name: 'qwen3.5:9b', sizeBytes: 6_550_825_373, use: 'catalog.daily' },
  { name: 'gemma4:e4b', sizeBytes: 6_583_656_264, use: 'catalog.daily' },
  { name: 'qwen3.5:4b', sizeBytes: 3_324_173_757, use: 'catalog.light' },
  { name: 'lfm2.5:8b', sizeBytes: 5_156_075_045, use: 'catalog.tools' },
  { name: 'bge-m3:latest', sizeBytes: 1_157_672_605, use: 'catalog.search' },
  { name: 'gemma4:12b', sizeBytes: 8_021_618_699, use: 'catalog.large' },
  { name: 'gpt-oss:20b', sizeBytes: 13_793_441_427, use: 'catalog.large' },
] as const
