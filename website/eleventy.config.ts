import type { EleventyConfig } from "@11ty/eleventy";
import syntaxHighlight from "@11ty/eleventy-plugin-syntaxhighlight";
import { eleventyImageTransformPlugin } from "@11ty/eleventy-img";
import { eq } from "./src/_filters/comparison.js";
import { formatDate } from "./src/_filters/date.js";
import { asset } from "./src/_filters/asset.js";
import { posts, postsByYear } from "./src/_collections/posts.js";
import { seriesPosts } from "./src/_collections/series.js";
import { tags } from "./src/_collections/tags.js";
import { filterByTag } from "./src/_filters/tag.js";
import { lucideShortcode } from "./src/_shortcodes/lucide.js";
import { assetShortcode, svgShortcode } from "./src/_shortcodes/asset.js";
import { codefileShortcode, diffShortcode } from "./src/_shortcodes/code.js";
import { terminalFences } from "./src/_shortcodes/terminal.js";
import { headingIds } from "./src/_shortcodes/headings.js";
import { admonitions } from "./src/_shortcodes/admonitions.js";
import { footnotes } from "./src/_shortcodes/footnotes.js";
import { buildAll, watchAssets } from "./scripts/build.js";

// Liquid tags cannot span lines, but an editor re-flowing a long shortcode call
// will wrap one anyway, and the wrapped tag fails to parse — taking the whole
// template with it. Glue wrapped tags back together before Liquid sees them.
function joinWrappedTags(_data: unknown, content: string): string {
  const out: string[] = [];
  let pending: string | null = null;

  for (const line of content.split("\n")) {
    if (pending !== null) {
      pending = `${pending} ${line.trim()}`;
      if (!pending.includes("%}")) {
        continue;
      }
      out.push(pending);
      pending = null;
      continue;
    }

    if (line.trimStart().startsWith("{%") && !line.includes("%}")) {
      pending = line;
      continue;
    }

    out.push(line);
  }

  if (pending !== null) {
    out.push(pending);
  }

  return out.join("\n");
}

export default function (eleventyConfig: EleventyConfig) {
  eleventyConfig.addPlugin(syntaxHighlight);
  eleventyConfig.amendLibrary("md", terminalFences);
  eleventyConfig.amendLibrary("md", headingIds);
  eleventyConfig.amendLibrary("md", admonitions);
  eleventyConfig.amendLibrary("md", footnotes);
  eleventyConfig.addPlugin(eleventyImageTransformPlugin, {
    formats: ["avif", "webp", "jpeg", "gif"],
    widths: ["auto"],
    sharpOptions: {
      animated: true,
    },
    htmlOptions: {
      imgAttributes: {
        loading: "lazy",
        decoding: "async",
      },
    },
  });
  eleventyConfig.setServerOptions({
    watch: ["_site/assets/css/**/*.css", "_site/assets/js/main.js"],
  });

  eleventyConfig.addPreprocessor("drafts", "*", (data) => {
    if (data.draft && process.env.ELEVENTY_RUN_MODE === "build") {
      return false;
    }
  });
  eleventyConfig.addPreprocessor("wrappedTags", "md", joinWrappedTags);

  let isFirstBuild = true;

  eleventyConfig.on("eleventy.before", async () => {
    if (isFirstBuild) {
      await buildAll();
      isFirstBuild = false;

      // Eleventy templates do not depend on the CSS/JS sources, so asset
      // edits are rebuilt by a dedicated watcher. The dev server watches the
      // compiled output and hot-swaps stylesheets without a page reload.
      if (process.env.ELEVENTY_RUN_MODE !== "build") {
        watchAssets();
      }
    }
  });

  eleventyConfig.addShortcode("lucide", lucideShortcode);
  eleventyConfig.addFilter("lucide", lucideShortcode);
  eleventyConfig.addShortcode("codefile", codefileShortcode);
  eleventyConfig.addShortcode("diff", diffShortcode);
  eleventyConfig.addShortcode("asset", assetShortcode);
  eleventyConfig.addShortcode("svg", svgShortcode);
  eleventyConfig.addLiquidFilter("safe", (value: unknown) => value);
  eleventyConfig.addLiquidFilter("json", (value: unknown) =>
    JSON.stringify(value),
  );
  eleventyConfig.addLiquidFilter("objectSize", (value: unknown) =>
    typeof value === "object" && value !== null ? Object.keys(value).length : 0,
  );

  eleventyConfig.addGlobalData(
    "today",
    () => new Date().toISOString().split("T")[0],
  );

  eleventyConfig.addGlobalData(
    "apiBaseUrl",
    () => process.env.API_URL || "https://api.matto.club",
  );

  eleventyConfig.addFilter("eq", eq);
  eleventyConfig.addFilter("formatDate", formatDate);
  eleventyConfig.addFilter("asset", asset);

  eleventyConfig.addPassthroughCopy({
    "../assets/js/alpine.3.15.12.min.js": "assets/js",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/logo.png": "assets/img/logo.png",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/logo.svg": "favicon.svg",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/fakedata/*.mp4": "assets/vhs/fakedata",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/fakedata/*.png": "assets/vhs/fakedata",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/db-diff/*.mp4": "assets/vhs/db-diff",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/db-diff/*.png": "assets/vhs/db-diff",
  });

  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/db-slice/*.mp4": "assets/vhs/db-slice",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/db-slice/*.png": "assets/vhs/db-slice",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/ai-kit/*.mp4": "assets/vhs/ai-kit",
  });
  eleventyConfig.addPassthroughCopy({
    "../assets/vhs/geppetto/*.mp4": "assets/vhs/geppetto",
  });
  eleventyConfig.addPassthroughCopy({
    "src/assets/writing": "assets/writing",
  });
  eleventyConfig.addPassthroughCopy({
    "src/assets/products": "assets/products",
  });
  // Cloudflare Pages reads its redirect rules from `_redirects` in the build
  // output, so the file is authored in src and copied out verbatim.
  eleventyConfig.addPassthroughCopy({
    "src/_redirects": "_redirects",
  });

  eleventyConfig.addCollection("posts", posts);
  eleventyConfig.addCollection("postsByYear", postsByYear);
  eleventyConfig.addCollection("seriesPosts", seriesPosts);
  eleventyConfig.addCollection("tagList", tags);

  eleventyConfig.addLiquidFilter("filterByTag", filterByTag);

  return {
    dir: {
      input: "src",
      output: "_site",
      includes: "_includes",
      layouts: "_layouts",
    },
  };
}
