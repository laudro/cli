import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";

// Outside the site folder, so `next dev` does not see vitest write files. One folder per site.
const cacheRoot = join(
  tmpdir(),
  `vitest-${createHash("sha1").update(process.cwd()).digest("hex").slice(0, 8)}`,
);

export default defineConfig({
  cacheDir: cacheRoot,
  resolve: {
    // Keeps one copy of React and Next when a package is linked from a local folder.
    dedupe: ["react", "react-dom", "next"],
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      // `server-only` throws outside a React Server environment. Tests run in plain Node.
      "server-only": fileURLToPath(new URL("./test/server-only-stub.ts", import.meta.url)),
    },
  },
  test: {
    // Vitest 5 writes its module cache to node_modules/.vitest-cache by default. Keep it out too.
    fsModuleCachePath: join(cacheRoot, "modules"),
    include: ["test/**/*.test.{ts,tsx}"],
    // An installed site-kit and sdk would be loaded by Node as they are, where `server-only` throws
    // and `next/...` has no extension. Inline them so Vite resolves their imports.
    server: { deps: { inline: ["@laudrohq/site-kit", "@laudrohq/sdk"] } },
  },
});
