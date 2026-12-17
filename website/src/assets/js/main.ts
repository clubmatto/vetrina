import "./browser";
import { initConsultingGraph } from "./consulting-graph";
import { initDownloadTabs } from "./downloads";
import "./toc";

declare const API_BASE_URL: string;

// Theme toggle functionality
const themeToggle = document.getElementById("themeToggle");
const lightIcon = themeToggle?.querySelector<HTMLElement>(".theme-icon-light");
const systemIcon =
  themeToggle?.querySelector<HTMLElement>(".theme-icon-system");
const darkIcon = themeToggle?.querySelector<HTMLElement>(".theme-icon-dark");

function getResolvedTheme(theme: string): string {
  if (theme === "system") {
    return window.matchMedia("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light";
  }
  return theme;
}

function applyTheme(theme: string) {
  if (!document.documentElement) return;

  const resolved = getResolvedTheme(theme);
  document.documentElement.style.setProperty("color-scheme", resolved);
  document.documentElement.setAttribute("data-color-scheme", resolved);
  localStorage.setItem("theme", theme);

  if (!lightIcon || !systemIcon || !darkIcon) return;

  lightIcon.classList.toggle(
    "active",
    theme !== "system" && resolved === "light",
  );
  systemIcon.classList.toggle("active", theme === "system");
  darkIcon.classList.toggle(
    "active",
    theme !== "system" && resolved === "dark",
  );
}

function getNextTheme(currentTheme: string): string {
  if (currentTheme === "light") return "dark";
  if (currentTheme === "dark") return "system";
  return "light";
}

if (themeToggle) {
  themeToggle.addEventListener("click", () => {
    const currentTheme = localStorage.getItem("theme") || "light";
    applyTheme(getNextTheme(currentTheme));
  });
}

const storedTheme = localStorage.getItem("theme");
applyTheme(storedTheme || "system");

const darkModeMq = window.matchMedia("(prefers-color-scheme: dark)");
darkModeMq.addEventListener("change", () => {
  const theme = localStorage.getItem("theme") || "system";
  if (theme === "system") {
    applyTheme("system");
  }
});

// Mobile navigation toggle
const hamburger = document.querySelector<HTMLElement>(".hamburger");
const mainNav = document.querySelector<HTMLElement>(".main-nav");

if (hamburger && mainNav) {
  hamburger.addEventListener("click", () => {
    const isOpen = mainNav.classList.toggle("nav-open");
    hamburger.setAttribute("aria-expanded", String(isOpen));
  });

  document.addEventListener("click", (e) => {
    if (!mainNav.contains(e.target as Node)) {
      mainNav.classList.remove("nav-open");
      hamburger.setAttribute("aria-expanded", "false");
    }
  });

  mainNav.querySelectorAll(".nav-links a").forEach((link) => {
    link.addEventListener("click", () => {
      mainNav.classList.remove("nav-open");
      hamburger.setAttribute("aria-expanded", "false");
    });
  });
}

// Contact form submission
const contactForm = document.querySelector<HTMLFormElement>(".contact-form");
if (contactForm) {
  const successEl = document.createElement("div");
  successEl.className = "form-success";
  successEl.style.display = "none";
  contactForm.appendChild(successEl);
  const errorEl = document.createElement("div");
  errorEl.className = "form-error";
  errorEl.style.display = "none";
  contactForm.appendChild(errorEl);

  contactForm.addEventListener("submit", async (e) => {
    e.preventDefault();

    const formData = new FormData(contactForm);
    const data: Record<string, string> = {};
    formData.forEach((value, key) => {
      data[key] = value.toString();
    });

    const submitBtn =
      contactForm.querySelector<HTMLButtonElement>(".submit-btn");
    if (submitBtn) {
      submitBtn.disabled = true;
      submitBtn.textContent = "Sending...";
    }

    errorEl.style.display = "none";

    try {
      const resp = await fetch(`${API_BASE_URL}/contact`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
      });

      if (resp.ok) {
        contactForm.reset();
        successEl.textContent =
          "Thanks for reaching out! We'll get back to you soon.";
        successEl.style.display = "block";
      } else {
        const body = await resp.json().catch(() => ({}));
        errorEl.textContent =
          (body as { error?: string }).error ||
          "Something went wrong. Please try again.";
        errorEl.style.display = "block";
      }
    } catch {
      errorEl.textContent =
        "Could not reach the server. Please try again later.";
      errorEl.style.display = "block";
    } finally {
      if (submitBtn) {
        submitBtn.disabled = false;
        submitBtn.textContent = "Send Message";
      }
    }
  });
}

// Copy button for blog code blocks
document.querySelectorAll("article.post .post-content pre").forEach((pre) => {
  const button = document.createElement("button");
  button.className = "copy-button";
  button.textContent = "Copy";
  button.setAttribute("aria-label", "Copy code to clipboard");
  button.addEventListener("click", async () => {
    const code = pre.querySelector("code");
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code.textContent || "");
      button.textContent = "Copied!";
      button.classList.add("copied");
      setTimeout(() => {
        button.textContent = "Copy";
        button.classList.remove("copied");
      }, 1500);
    } catch {}
  });
  pre.classList.add("has-copy-button");
  pre.appendChild(button);
});

// Home page scrolling functionality
const scrollDivider = document.querySelector<HTMLElement>(".scroll-divider");
const whoWeAre = document.querySelector<HTMLElement>(".who-we-are");
const scrollArrow = document.querySelector<HTMLElement>(".scroll-arrow");

if (scrollDivider && whoWeAre && scrollArrow) {
  let isScrolledDown = false;

  function updateArrowDirection() {
    if (!whoWeAre) return;
    if (!scrollArrow) return;
    const whoWeAreTop = whoWeAre.getBoundingClientRect().top;
    const windowHeight = window.innerHeight;

    const newIsScrolledDown = whoWeAreTop < windowHeight * 0.5;

    if (newIsScrolledDown !== isScrolledDown) {
      isScrolledDown = newIsScrolledDown;
      scrollArrow.classList.toggle("scrolled-down", isScrolledDown);
    }
  }

  function ease(t: number, b: number, c: number, d: number) {
    t /= d / 2;
    if (t < 1) return (c / 2) * t * t + b;
    t--;
    return (-c / 2) * (t * (t - 2) - 1) + b;
  }

  function smoothScrollTo(targetPosition: number) {
    const startPosition = window.pageYOffset;
    const distance = targetPosition - startPosition;
    const duration = 1200;
    let start: number | null = null;

    function animation(currentTime: number) {
      if (start === null) start = currentTime;
      const timeElapsed = currentTime - start;
      const run = ease(timeElapsed, startPosition, distance, duration);
      window.scrollTo(0, run);
      if (timeElapsed < duration) requestAnimationFrame(animation);
    }

    requestAnimationFrame(animation);
  }

  scrollDivider.addEventListener("click", () => {
    const targetPosition = isScrolledDown ? 0 : (whoWeAre?.offsetTop ?? 0);
    smoothScrollTo(targetPosition);
  });

  window.addEventListener("scroll", updateArrowDirection, { passive: true });

  updateArrowDirection();
}

initDownloadTabs();
initConsultingGraph();
