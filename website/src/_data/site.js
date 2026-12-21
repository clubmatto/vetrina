export default {
  url: "https://matto.club",
  description: "A software artisans company",
  traccia:
    process.env.NODE_ENV === "production"
      ? {
          site: "matto.club",
          key: "pk_65ebace9b61f2434fbf8c7f83c1f99da17fea69445733cd3",
        }
      : null,
};
