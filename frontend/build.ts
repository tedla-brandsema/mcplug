import { mkdir, mkdtemp, readdir, rename, rm } from "node:fs/promises"
import { join } from "node:path"
import { build } from "vite"

export async function buildFrontend(web: string) {
  await mkdir(web, { recursive: true })
  const staged = await mkdtemp(join(web, ".build-"))
  try {
    await build({ root: import.meta.dir, build: { outDir: staged, emptyOutDir: true } })

    const assets = join(web, "assets")
    await mkdir(assets, { recursive: true })
    for (const file of await readdir(join(staged, "assets"))) {
      await rename(join(staged, "assets", file), join(assets, file))
    }
    await rename(join(staged, "index.html"), join(web, "index.html"))
  } finally {
    await rm(staged, { recursive: true, force: true })
  }
}

if (import.meta.main) {
  await buildFrontend(join(import.meta.dir, "../app/plug/web"))
}
