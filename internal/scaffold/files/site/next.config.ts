import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Compile the Laudro packages with the site, so source-linked installs work too.
  transpilePackages: ["@laudrohq/sdk", "@laudrohq/site-kit"],
  poweredByHeader: false,
  // The site's own word files (`src/messages/<code>.json`) are read at run time on the server.
  outputFileTracingIncludes: { "/**": ["./src/messages/**/*"] },
  // Do not write an AGENTS.md into the template on `next dev`.
  agentRules: false,
  // The guest manage link holds a credential (the token): no Referer may leave that page.
  async headers() {
    const noReferrer = [{ key: "Referrer-Policy", value: "no-referrer" }];
    return [
      { source: "/booking/:token", headers: noReferrer },
      { source: "/:lang/booking/:token", headers: noReferrer },
    ];
  },
  // Browsers ask for /favicon.ico; the site has src/app/icon.svg.
  async redirects() {
    return [{ source: "/favicon.ico", destination: "/icon.svg", permanent: true }];
  },
};

export default nextConfig;
