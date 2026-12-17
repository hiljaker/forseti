#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const router = readFileSync(join(root, "internal/transport/http/router.go"), "utf8");
const spec = readFileSync(join(root, "api/openapi.yaml"), "utf8");

const toOpenAPIPath = (path) => path.replace(/:([A-Za-z_]+)/g, "{$1}");
const routes = new Set();

for (const match of router.matchAll(/protect\(protected, http\.Method(\w+), "([^"]+)"/g)) {
  routes.add(`${match[1].toUpperCase()} /v1${toOpenAPIPath(match[2])}`);
}
for (const match of router.matchAll(/v1\.(POST|GET|PATCH|DELETE)\("([^"]+)"/g)) {
  routes.add(`${match[1].toUpperCase()} /v1${toOpenAPIPath(match[2])}`);
}
for (const match of router.matchAll(/authRoutes\.(POST|GET)\("([^"]+)"/g)) {
  routes.add(`${match[1].toUpperCase()} /v1/auth${toOpenAPIPath(match[2])}`);
}

const operations = new Set();
let currentPath = null;
for (const line of spec.split("\n")) {
  const pathMatch = line.match(/^  (\/[^:]+):\s*$/);
  if (pathMatch) {
    currentPath = pathMatch[1];
    continue;
  }
  const methodMatch = line.match(/^    (get|post|patch|put|delete):\s*$/);
  if (methodMatch && currentPath) {
    operations.add(`${methodMatch[1].toUpperCase()} ${currentPath}`);
  }
}

const missing = [...routes].filter((route) => !operations.has(route)).sort();
const stale = [...operations].filter((operation) => !routes.has(operation)).sort();

if (missing.length > 0 || stale.length > 0) {
  if (missing.length > 0) {
    console.error("Routes in router.go missing from api/openapi.yaml:");
    for (const route of missing) console.error(`  - ${route}`);
  }
  if (stale.length > 0) {
    console.error("Operations in api/openapi.yaml not present in router.go:");
    for (const operation of stale) console.error(`  - ${operation}`);
  }
  process.exit(1);
}

console.log(`OpenAPI coverage ok: ${routes.size} v1 operations match router.go`);
