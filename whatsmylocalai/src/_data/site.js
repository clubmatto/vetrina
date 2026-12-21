export default {
  name: "What's my local AI?",
  url: "https://whatsmylocal.ai",
  description:
    "We detect your hardware right in your browser and tell you which local models to run with Ollama or LM Studio. The hardware scan stays on your machine; we count page views with cookieless analytics.",
  traccia:
    process.env.NODE_ENV === "production"
      ? {
          site: "whatsmylocal.ai",
          key: "pk_c1eb02afebf4b3b34fa30cc93226e72cb24c377224ef3faf",
        }
      : null,
};
