import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Go Route Handlers (src/app/**/route.go) power the Sentry ingest endpoints
  // and the dashboard API. See node_modules/next/dist/docs/app/api-reference/file-conventions/route-go.md
  experimental: { goRoutes: true },
  // Sentry SDKs POST to `/api/<id>/envelope/` (trailing slash) and won't
  // follow a 308 redirect for a POST, so serve both spellings directly.
  skipTrailingSlashRedirect: true,
  // The self-contained server bundle (which includes the compiled Go executable)
  // is only for the Docker image: `next start` does not support it.
  output: process.env.NEXT_OUTPUT === "standalone" ? "standalone" : undefined,
  poweredByHeader: false,
  // DSNs often use 127.0.0.1; let the dashboard hydrate there in `next dev` too.
  allowedDevOrigins: ["127.0.0.1"],
  devIndicators: { position: "bottom-right" },
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
