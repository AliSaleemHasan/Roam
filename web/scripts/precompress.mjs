import { readdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";

const root = process.argv[2];
if (!root) {
  console.error("usage: precompress.mjs <assets-dir>");
  process.exit(1);
}

let count = 0;

async function walk(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      await walk(full);
      continue;
    }
    if (!entry.isFile()) {
      continue;
    }
    if (entry.name.endsWith(".br") || entry.name.endsWith(".gz")) {
      continue;
    }
    const data = await readFile(full);
    await writeFile(
      full + ".br",
      brotliCompressSync(data, {
        params: { [constants.BROTLI_PARAM_QUALITY]: 11 },
      }),
    );
    await writeFile(
      full + ".gz",
      gzipSync(data, { level: constants.Z_BEST_COMPRESSION }),
    );
    count += 1;
  }
}

await walk(root);
if (count === 0) {
  console.error(`no assets to compress in ${root}`);
  process.exit(1);
}
