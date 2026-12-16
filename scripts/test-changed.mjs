#!/usr/bin/env node
// Runs the checks of the projects that have changes, from the repository root:
//   pnpm test:changed            projects changed against origin/main, plus uncommitted work
//   pnpm test:changed --all      every project
//   pnpm test:changed --base dev changed against another ref
import { spawnSync } from "node:child_process";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

// The pnpm that is running this script, so it also works where pnpm is not on the PATH.
const pnpm = process.env.npm_execpath
  ? [process.execPath, process.env.npm_execpath]
  : ["pnpm"];

/** Each project: the paths that belong to it and the commands that check it. */
const projects = [
  {
    name: "api",
    paths: ["services/api/", "pnpm-lock.yaml", "pnpm-workspace.yaml"],
    cwd: ".",
    commands: [
      [...pnpm, "--filter", "@gasless/api", "typecheck"],
      [...pnpm, "--filter", "@gasless/api", "test"],
    ],
  },
  {
    name: "indexer",
    paths: ["services/indexer/", "pnpm-lock.yaml", "pnpm-workspace.yaml"],
    cwd: ".",
    commands: [
      [...pnpm, "--filter", "@gasless/indexer", "typecheck"],
      [...pnpm, "--filter", "@gasless/indexer", "test"],
    ],
  },
  {
    name: "relayer",
    // The relayer tests apply db/migrations to a throwaway Postgres, so they depend on it.
    paths: ["services/relayer/", "db/"],
    cwd: "services/relayer",
    commands: [
      ["go", "vet", "./..."],
      ["go", "test", "-race", "./..."],
    ],
  },
  {
    name: "contracts",
    paths: ["contracts/"],
    cwd: "contracts",
    commands: [["forge", "test"]],
  },
];

function git(...args) {
  const result = spawnSync("git", args, { cwd: root, encoding: "utf8" });
  if (result.status !== 0) {
    throw new Error(`git ${args.join(" ")} failed: ${result.stderr.trim()}`);
  }
  return result.stdout.split("\n").filter(Boolean);
}

/** Files changed against `base`, plus staged, unstaged and untracked ones. */
function changedFiles(base) {
  return new Set([
    ...git("diff", "--name-only", `${base}...HEAD`),
    ...git("diff", "--name-only", "HEAD"),
    ...git("ls-files", "--others", "--exclude-standard"),
  ]);
}

function run(command, cwd) {
  const [program, ...args] = command;
  console.log(`\n$ ${command.join(" ")}   (in ${cwd})`);
  const result = spawnSync(program, args, {
    cwd: join(root, cwd),
    stdio: "inherit",
  });
  if (result.error) {
    console.error(`could not run ${program}: ${result.error.message}`);
    return false;
  }
  return result.status === 0;
}

const args = process.argv.slice(2);
const all = args.includes("--all");
const baseIndex = args.indexOf("--base");
const base = baseIndex >= 0 ? args[baseIndex + 1] : "origin/main";

let selected = projects;
if (!all) {
  const files = [...changedFiles(base)];
  selected = projects.filter((p) =>
    files.some((file) => p.paths.some((path) => file === path || file.startsWith(path))),
  );
}

if (selected.length === 0) {
  console.log(`No project changed against ${base}. Use --all to run everything.`);
  process.exit(0);
}
console.log(`Projects to check: ${selected.map((p) => p.name).join(", ")}`);

const failed = [];
for (const project of selected) {
  const ok = project.commands.every((command) => run(command, project.cwd));
  if (!ok) failed.push(project.name);
}

console.log(
  failed.length === 0
    ? `\nAll good: ${selected.map((p) => p.name).join(", ")}`
    : `\nFailed: ${failed.join(", ")}`,
);
process.exit(failed.length === 0 ? 0 : 1);