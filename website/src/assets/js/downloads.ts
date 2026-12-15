// Pro downloads have one tab per OS/architecture. The browser knows its OS
// and (through User-Agent Client Hints) its CPU architecture, so the first
// tab is chosen for the visitor instead of always starting at the top of the
// list. Safari and Firefox don't expose architecture; on a Mac that fallback
// favours Apple silicon, which is what most current Macs are.

interface UADataValues {
  architecture?: string;
  platform?: string;
}

interface UAData {
  platform?: string;
  getHighEntropyValues?: (hints: string[]) => Promise<UADataValues>;
}

function uaData(): UAData | undefined {
  return (navigator as Navigator & { userAgentData?: UAData }).userAgentData;
}

function detectPlatformSync(): string | null {
  const ua = navigator.userAgent.toLowerCase();
  if (/iphone|ipad|ipod|android/.test(ua)) return null;

  const platform = (uaData()?.platform ?? navigator.platform).toLowerCase();
  if (platform.includes("mac") || ua.includes("mac os x")) {
    return "darwin-arm64";
  }
  if (platform.includes("linux") || ua.includes("linux")) {
    return /aarch64|arm64|armv8/.test(`${platform} ${ua}`)
      ? "linux-arm64"
      : "linux-amd64";
  }
  return null;
}

async function detectPlatform(): Promise<string | null> {
  const data = uaData();
  if (!data?.getHighEntropyValues) return detectPlatformSync();
  try {
    const values = await data.getHighEntropyValues([
      "architecture",
      "platform",
    ]);
    const platform = (values.platform ?? "").toLowerCase();
    const architecture = (values.architecture ?? "").toLowerCase();
    const arm = architecture.startsWith("arm");
    if (platform.includes("mac")) {
      return arm ? "darwin-arm64" : "darwin-amd64";
    }
    if (platform.includes("linux")) {
      return arm ? "linux-arm64" : "linux-amd64";
    }
  } catch {
    // Not every browser permits the high-entropy hint; the sync fallback
    // still picks the right OS and a sensible default for the Mac.
  }
  return detectPlatformSync();
}

function initOne(container: HTMLElement): void {
  const tabs = Array.from(
    container.querySelectorAll<HTMLButtonElement>("[data-download-tab]"),
  );
  const panels = Array.from(
    container.querySelectorAll<HTMLElement>("[data-download-panel]"),
  );
  if (tabs.length === 0) return;

  const available = new Set(
    tabs
      .map((tab) => tab.dataset.downloadTab ?? "")
      .filter((key) => key !== ""),
  );
  let userPicked = false;

  const select = (key: string | undefined, focus = false): void => {
    const chosen =
      tabs.find((tab) => tab.dataset.downloadTab === key) ?? tabs[0];
    if (!chosen) return;
    const chosenKey = chosen.dataset.downloadTab;
    for (const tab of tabs) {
      const selected = tab === chosen;
      tab.classList.toggle("active", selected);
      tab.setAttribute("aria-selected", String(selected));
      tab.tabIndex = selected ? 0 : -1;
      if (selected && focus) tab.focus();
    }
    for (const panel of panels) {
      panel.hidden = panel.dataset.downloadPanel !== chosenKey;
    }
  };

  tabs.forEach((tab, index) => {
    tab.addEventListener("click", () => {
      userPicked = true;
      select(tab.dataset.downloadTab);
    });
    tab.addEventListener("keydown", (event) => {
      let next = index;
      if (event.key === "ArrowRight") {
        next = (index + 1) % tabs.length;
      } else if (event.key === "ArrowLeft") {
        next = (index - 1 + tabs.length) % tabs.length;
      } else if (event.key === "Home") {
        next = 0;
      } else if (event.key === "End") {
        next = tabs.length - 1;
      } else {
        return;
      }
      event.preventDefault();
      userPicked = true;
      select(tabs[next]?.dataset.downloadTab, true);
    });
  });

  const initial = detectPlatformSync();
  select(initial ?? undefined);
  void detectPlatform().then((detected) => {
    // Never move the tab out from under a click that happened while the
    // high-entropy hint was resolving.
    if (userPicked || detected === null || !available.has(detected)) return;
    select(detected);
  });
}

export function initDownloadTabs(): void {
  document
    .querySelectorAll<HTMLElement>("[data-download-tabs]")
    .forEach(initOne);
}
