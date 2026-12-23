import { createHash, createHmac } from "node:crypto";
import { readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createFormTokenHandler } from "@laudrohq/site-kit/server";
import { describe, expect, it } from "vitest";

// Going live gives the site a new secret. A form that a guest opened before that must still arrive.
// This needs sdk 0.12 (signs a form token that the API can check after the change) and site-kit 0.14
// (sends an expired form once more, then asks the guest to reload). Older versions lose the form.
const MIN = { "@laudrohq/sdk": "0.12.0", "@laudrohq/site-kit": "0.14.0" } as const;

const root = fileURLToPath(new URL("..", import.meta.url));
const versionIn = (folder: string): string =>
  (JSON.parse(readFileSync(join(folder, "package.json"), "utf8")) as { version: string }).version;

function atLeast(version: string, min: string): boolean {
  const a = version.split("-")[0]!.split(".").map(Number);
  const b = min.split(".").map(Number);
  for (let i = 0; i < 3; i++) if (a[i] !== b[i]) return a[i]! > b[i]!;
  return true;
}

/** The folder of the sdk that site-kit itself loads: it can differ from the sdk of the site. */
function sdkOfSiteKit(): string {
  const kit = realpathSync(join(root, "node_modules/@laudrohq/site-kit"));
  const paths = createRequire(join(kit, "package.json")).resolve.paths("@laudrohq/sdk") ?? [];
  for (const p of paths) {
    try {
      return dirname(realpathSync(join(p, "@laudrohq/sdk/package.json")));
    } catch {
      // Not in this node_modules folder: try the next one up.
    }
  }
  throw new Error("site-kit has no @laudrohq/sdk");
}

describe("the Laudro packages keep a form alive when the site secret changes", () => {
  it.each(Object.entries(MIN))("%s is installed at %s or newer", (name, min) => {
    const version = versionIn(join(root, "node_modules", name));
    expect(atLeast(version, min), `${name} ${version}`).toBe(true);
  });

  it("site-kit loads an sdk that is new enough", () => {
    const version = versionIn(sdkOfSiteKit());
    expect(atLeast(version, MIN["@laudrohq/sdk"]), version).toBe(true);
  });

  it("the form token is signed with the hash of the secret", async () => {
    const secret = "test-only-secret";
    const res = await createFormTokenHandler({ secret })();
    const { t } = (await res.json()) as { t: string };
    const [unix, signature] = t.split(".");
    const key = createHash("sha256").update(secret).digest("hex");
    expect(signature).toBe(createHmac("sha256", key).update(`laudro-form2:${unix}`).digest("hex"));
  });
});
