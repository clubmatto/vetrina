// Regenerates src/_data/generators.json from the fakedata CLI.
//
// Run `npm run catalog:generators`. The script builds fakedata first when
// fakedata/bin/fakedata is missing, then samples new or changed generators.
import { execSync } from "child_process";
import fs from "fs";
import path from "path";

const repoRoot = path.resolve(process.cwd(), "..");
const fakedataDir = path.join(repoRoot, "fakedata");
const binPath = path.join(fakedataDir, "bin", "fakedata");

if (!fs.existsSync(binPath)) {
  execSync("make build", { cwd: fakedataDir, stdio: "inherit" });
}

const listOutput = execSync(`${binPath} -G`).toString();

const outputPath = path.join(process.cwd(), "src", "_data", "generators.json");
const existing: Record<string, { desc: string; samples: string[] }> =
  fs.existsSync(outputPath)
    ? JSON.parse(fs.readFileSync(outputPath, "utf-8"))
    : {};

const generators: Record<string, { desc: string; samples: string[] }> = {};

for (const line of listOutput.trim().split("\n")) {
  const [namePart, ...descParts] = line.trim().split(/\s+/);
  const name = namePart.replace(/\*$/, "");
  const desc = descParts.join(" ");

  // Keep the samples when only the listing changed around them. Generators
  // that depend on time or crypto/rand cannot reproduce their output, so
  // resampling every entry would churn the file on every refresh.
  if (existing[name] && existing[name].desc === desc) {
    generators[name] = existing[name];
    continue;
  }

  try {
    const out = execSync(`${binPath} --seed 42 -n 10 ${name} 2>/dev/null`, {
      timeout: 5000,
      encoding: "utf-8",
    });
    const samples = out.trim().split("\n").filter(Boolean);
    generators[name] = { desc, samples };
  } catch {
    generators[name] = { desc, samples: [] };
  }
}

fs.mkdirSync(path.dirname(outputPath), { recursive: true });
fs.writeFileSync(outputPath, JSON.stringify(generators, null, 2));
