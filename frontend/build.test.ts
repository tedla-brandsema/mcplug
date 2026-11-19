import { expect, test } from "bun:test"
import { existsSync } from "node:fs"
import { mkdir, mkdtemp, readdir, rm } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { buildFrontend } from "./build"

test("rebuilding keeps the embedded HTML and assets available", async () => {
  const web = await mkdtemp(join(tmpdir(), "mcplug-frontend-test-"))
  const files = ["index.html", "assets/index.js", "assets/index.css"]
  try {
    await mkdir(join(web, "assets"))
    await Promise.all(files.map((file) => Bun.write(join(web, file), "previous build")))

    const missing = new Set<string>()
    const observer = setInterval(() => {
      for (const file of files) {
        if (!existsSync(join(web, file))) missing.add(file)
      }
    }, 1)
    try {
      await buildFrontend(web)
    } finally {
      clearInterval(observer)
    }

    expect([...missing]).toEqual([])
    const html = await Bun.file(join(web, "index.html")).text()
    expect(html).toContain("/assets/index.js")
    expect(html).toContain("/assets/index.css")
    expect(await Bun.file(join(web, "assets/index.js")).text()).not.toBe("previous build")
    expect(await Bun.file(join(web, "assets/index.css")).text()).not.toBe("previous build")
    expect((await readdir(web)).sort()).toEqual(["assets", "index.html"])
  } finally {
    await rm(web, { recursive: true, force: true })
  }
}, 10000)
