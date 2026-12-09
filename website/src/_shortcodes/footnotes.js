// Sources belong at the end of a long post, not in the middle of a sentence.
// markdown-it-footnote collects the definitions and emits them as one list
// after the last block; the plugin's horizontal rule is dropped because the
// post opens the list with its own heading.
import footnote from "markdown-it-footnote";

export function footnotes(md) {
  md.use(footnote);

  md.renderer.rules.footnote_block_open = () =>
    '<section class="footnotes">\n<ol class="footnotes-list">\n';
  md.renderer.rules.footnote_block_close = () => "</ol>\n</section>\n";
}
