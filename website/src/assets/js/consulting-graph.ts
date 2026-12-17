const SVG_NS = "http://www.w3.org/2000/svg";
const NARROW_QUERY = "(max-width: 1100px)";

interface Point {
  x: number;
  y: number;
}

export function initConsultingGraph(): void {
  const graph = document.querySelector<HTMLElement>("[data-consulting-graph]");
  if (!graph) return;

  const svg = graph.querySelector<SVGSVGElement>(".consulting-graph__edges");
  const ai = graph.querySelector<HTMLElement>(".consulting-graph__ai");
  const canvas = graph.querySelector<HTMLElement>(".consulting-graph__canvas");
  const status = graph.querySelector<HTMLElement>(
    "[data-consulting-graph-status]",
  );
  if (!svg || !ai || !canvas) return;

  const branches = Array.from(
    graph.querySelectorAll<HTMLElement>(".consulting-graph__branch"),
  );
  const narrow = window.matchMedia(NARROW_QUERY);
  let activeBranch: HTMLElement | null = null;
  let frame = 0;

  const centerInSvg = (element: Element, viewport: DOMRect): Point => {
    const bounds = element.getBoundingClientRect();
    return {
      x: bounds.left - viewport.left + bounds.width / 2,
      y: bounds.top - viewport.top + bounds.height / 2,
    };
  };

  const makePath = (from: Point, to: Point, bend: number): SVGPathElement => {
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("class", "consulting-graph__edge");

    const dx = to.x - from.x;
    const dy = to.y - from.y;
    const controlX = (from.x + to.x) / 2 - dy * bend;
    const controlY = (from.y + to.y) / 2 + dx * bend;
    path.setAttribute(
      "d",
      `M ${from.x.toFixed(1)} ${from.y.toFixed(1)} Q ${controlX.toFixed(1)} ${controlY.toFixed(1)} ${to.x.toFixed(1)} ${to.y.toFixed(1)}`,
    );

    return path;
  };

  const renderEdges = (): void => {
    svg.replaceChildren();
    if (narrow.matches) return;

    const viewport = svg.getBoundingClientRect();
    if (viewport.width === 0 || viewport.height === 0) return;
    svg.setAttribute("viewBox", `0 0 ${viewport.width} ${viewport.height}`);

    const center = centerInSvg(ai, viewport);

    branches.forEach((branch, index) => {
      const node = branch.querySelector<HTMLElement>(".consulting-graph__node");
      if (!node) return;

      const branchName = branch.dataset.branch ?? "";
      const nodeCenter = centerInSvg(node, viewport);
      const edge = makePath(center, nodeCenter, index % 2 === 0 ? 0.07 : -0.07);
      edge.dataset.branch = branchName;
      if (branch === activeBranch) edge.classList.add("is-active");
      svg.append(edge);

      if (branch !== activeBranch) return;

      branch
        .querySelectorAll<HTMLElement>(".consulting-graph__detail")
        .forEach((detail, detailIndex) => {
          const detailEdge = makePath(
            nodeCenter,
            centerInSvg(detail, viewport),
            detailIndex % 2 === 0 ? 0.05 : -0.05,
          );
          detailEdge.dataset.branch = branchName;
          detailEdge.classList.add("consulting-graph__edge--detail");
          svg.append(detailEdge);
        });
    });
  };

  const scheduleRender = (): void => {
    if (frame) cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      frame = 0;
      renderEdges();
    });
  };

  const setActive = (branch: HTMLElement | null): void => {
    activeBranch = branch;
    graph.classList.toggle("consulting-graph--has-active", branch !== null);

    for (const candidate of branches) {
      const isActive = candidate === branch;
      candidate.classList.toggle("is-active", isActive);

      candidate
        .querySelector<HTMLButtonElement>(".consulting-graph__node")
        ?.setAttribute("aria-expanded", String(isActive));

      const details = candidate.querySelector<HTMLElement>(
        ".consulting-graph__details",
      );
      if (details) details.hidden = !isActive;
    }

    if (status) {
      const label =
        branch
          ?.querySelector<HTMLElement>(".consulting-graph__node-label")
          ?.textContent?.trim() ?? "";
      status.textContent = branch
        ? `${label} details shown.`
        : "Details closed.";
    }

    scheduleRender();
  };

  for (const branch of branches) {
    const button = branch.querySelector<HTMLButtonElement>(
      ".consulting-graph__node",
    );
    if (!button) continue;
    button.addEventListener("click", () => {
      setActive(branch.classList.contains("is-active") ? null : branch);
    });
  }

  graph.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !activeBranch) return;
    const branch = activeBranch;
    setActive(null);
    branch.querySelector<HTMLButtonElement>(".consulting-graph__node")?.focus();
  });

  document.addEventListener("click", (event) => {
    if (!activeBranch) return;
    if (event.target instanceof Node && !graph.contains(event.target)) {
      setActive(null);
    }
  });

  window.addEventListener("resize", scheduleRender);
  window.addEventListener("load", scheduleRender);
  narrow.addEventListener("change", scheduleRender);
  if ("ResizeObserver" in window) {
    new ResizeObserver(scheduleRender).observe(canvas);
  }
  void document.fonts.ready.then(scheduleRender);

  scheduleRender();
}
