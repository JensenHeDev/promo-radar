import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function absolute(relativePath) {
  return path.join(root, relativePath);
}

function read(relativePath) {
  return fs.readFileSync(absolute(relativePath), "utf8");
}

function markdownFiles() {
  const rootFiles = ["README.md", "README.zh-CN.md", "CONTRIBUTING.md", "CONTRIBUTING.zh-CN.md", "CHANGELOG.md", "CHANGELOG.zh-CN.md"]
    .filter(relativePath => fs.existsSync(absolute(relativePath)));
  const docsFiles = fs.readdirSync(absolute("docs"), { withFileTypes: true })
    .filter(entry => entry.isFile() && entry.name.endsWith(".md"))
    .map(entry => path.posix.join("docs", entry.name));
  return [...rootFiles, ...docsFiles];
}

function expectedChinesePair(relativePath) {
  return relativePath.replace(/\.md$/, ".zh-CN.md");
}

function documentedRoutes(relativePath) {
  return new Set(
    [...read(relativePath).matchAll(/`(?:GET|POST|PUT|DELETE|PATCH) ([^`\r\n]+)`/g)]
      .map(match => match[1])
      .filter(route => route.startsWith("/api/"))
  );
}

function registeredAPIRoutes() {
  return new Set(
    [...read("internal/server/server.go").matchAll(
      /mux\.HandleFunc\("(?:GET|POST|PUT|DELETE|PATCH) ([^"]+)"/g
    )]
      .map(match => match[1])
      .filter(route => route.startsWith("/api/"))
  );
}

test("the bilingual Markdown set has a complete pair for every entry", () => {
  for (const relativePath of markdownFiles()) {
    if (relativePath.endsWith(".zh-CN.md")) continue;
    const pair = expectedChinesePair(relativePath);
    assert.ok(fs.existsSync(absolute(pair)), `${relativePath} is missing ${pair}`);
  }
});

test("relative Markdown links point to files or directories in the repository", () => {
  const missing = [];
  for (const relativePath of markdownFiles()) {
    const source = read(relativePath);
    const sourceDirectory = path.dirname(relativePath);
    for (const match of source.matchAll(/\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g)) {
      const rawTarget = match[1];
      if (!rawTarget || rawTarget.startsWith("#") || rawTarget.includes("://") || rawTarget.startsWith("mailto:")) {
        continue;
      }
      const target = rawTarget.split(/[?#]/, 1)[0];
      if (!target) continue;
      const resolved = path.normalize(path.join(root, sourceDirectory, target));
      if (!fs.existsSync(resolved)) missing.push(`${relativePath} -> ${rawTarget}`);
    }
  }
  assert.deepEqual(missing, []);
});

test("both API references match the registered API routes", () => {
  const registered = [...registeredAPIRoutes()].sort();
  for (const relativePath of ["docs/api.md", "docs/api.zh-CN.md"]) {
    assert.deepEqual([...documentedRoutes(relativePath)].sort(), registered, relativePath);
  }
});

test("the README pair references the matching bilingual visual assets", () => {
  const expected = {
    "README.md": [
      "docs/assets/pr-hero-banner-en.jpg",
      "docs/assets/pr-social-preview-en.png",
    ],
    "README.zh-CN.md": [
      "docs/assets/pr-hero-banner-zh.jpg",
      "docs/assets/pr-social-preview-zh.png",
    ],
  };
  for (const [relativePath, assets] of Object.entries(expected)) {
    const source = read(relativePath);
    for (const asset of assets) {
      assert.ok(fs.existsSync(absolute(asset)), `${asset} is missing`);
      assert.ok(source.includes(asset), `${relativePath} does not reference ${asset}`);
    }
  }
});
