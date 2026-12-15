import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";

interface HubPrice {
  currency: string;
  amount_cents: number;
  sellable: boolean;
}

interface HubPlan {
  kind: string;
  billing_interval: string;
  duration_days: number;
  name: string;
  prices: HubPrice[];
}

interface HubProduct {
  slug: string;
  name: string;
  sales_state: string;
  plans: HubPlan[];
}

interface HubCatalog {
  products: HubProduct[];
}

interface SitePrice {
  monthly: { eur: number | null; usd: number | null };
  yearly: { eur: number | null; usd: number | null };
}

interface SiteProduct {
  slug: string;
  name: string;
  sales_state: string;
  sellable: boolean;
  trial_days: number | null;
  price: SitePrice;
  account_url: string;
}

interface Snapshot {
  generated_at: string;
  products: Record<string, SiteProduct>;
}

const catalogURL =
  process.env.HUB_CATALOG_URL ?? "https://hub.matto.club/v1/catalog";
const accountURL = process.env.ACCOUNT_URL ?? "https://account.matto.club";
const outputPath = path.join(process.cwd(), "src", "_data", "catalog.json");

function sellablePrice(
  product: HubProduct,
  interval: string,
  currency: string,
): number | null {
  const plan = product.plans.find(
    (candidate) =>
      candidate.kind === "paid" && candidate.billing_interval === interval,
  );
  const price = plan?.prices.find(
    (candidate) =>
      candidate.currency.toUpperCase() === currency && candidate.sellable,
  );
  return price === undefined ? null : price.amount_cents / 100;
}

function snapshotProduct(product: HubProduct): SiteProduct {
  const trial = product.plans.find((plan) => plan.kind === "trial");
  return {
    slug: product.slug,
    name: product.name,
    sales_state: product.sales_state,
    sellable: product.plans.some(
      (plan) =>
        plan.kind === "paid" && plan.prices.some((price) => price.sellable),
    ),
    trial_days: trial?.duration_days ?? null,
    price: {
      monthly: {
        eur: sellablePrice(product, "monthly", "EUR"),
        usd: sellablePrice(product, "monthly", "USD"),
      },
      yearly: {
        eur: sellablePrice(product, "yearly", "EUR"),
        usd: sellablePrice(product, "yearly", "USD"),
      },
    },
    account_url: `${accountURL}/products?product=${encodeURIComponent(product.slug)}`,
  };
}

async function main(): Promise<void> {
  let catalog: HubCatalog;
  try {
    const response = await fetch(catalogURL, {
      headers: { Accept: "application/json" },
      signal: AbortSignal.timeout(10_000),
    });
    if (!response.ok) {
      throw new Error(`Hub answered ${response.status}`);
    }
    catalog = (await response.json()) as HubCatalog;
  } catch (error) {
    try {
      await readFile(outputPath);
      console.warn(
        `catalog: keeping the checked-in snapshot (${error instanceof Error ? error.message : String(error)})`,
      );
      return;
    } catch {
      throw new Error(
        `catalog: cannot fetch ${catalogURL} and no checked-in snapshot exists`,
      );
    }
  }

  if (!Array.isArray(catalog.products)) {
    throw new Error("catalog: Hub response has no products array");
  }

  const snapshot: Snapshot = {
    generated_at: new Date().toISOString(),
    products: Object.fromEntries(
      catalog.products.map((product) => [
        product.slug,
        snapshotProduct(product),
      ]),
    ),
  };

  await writeFile(outputPath, `${JSON.stringify(snapshot, null, 2)}\n`);
  console.log(
    `catalog: wrote ${Object.keys(snapshot.products).length} products to ${outputPath}`,
  );
}

main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : error);
  process.exitCode = 1;
});
