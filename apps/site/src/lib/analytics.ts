// The site's product analytics, sent to PostHog (project 825101, US): a $pageview as each page loads and a few events when a download or another call to action is clicked. Nothing else: no autocapture, no session recording, no surveys, no heatmaps, and no scripts fetched from PostHog, as the build of posthog-js used here (module.slim.no-external) never loads one and the pages' Content Security Policy allows the site's own scripts only (buildtime/csp.ts, which allows posthogHost in connect-src alone). Events are kept in the page's memory, with no cookie or local storage, so a visitor is not followed from one page load to the next.
//
// posthog-js is loaded with import() once the page has hydrated, so it is in no script a page loads first and never runs in the prerender.
import type { PostHog } from "posthog-js/dist/module.slim.no-external";
import { everyAPIURL, googlePlayURL, releasesURL, repoURL, testFlightURL } from "./site";

// posthogKey is the project's API key, which PostHog makes public to be embedded in pages: it can only send events.
export const posthogKey = "phc_vWXJtDbPynT23xoh2jLiAPbUcjjzW3yEuzw2QoxHfboK";
// posthogHost is PostHog's US ingestion host, the only other address a page connects to.
export const posthogHost = "https://us.i.posthog.com";

export type Props = Record<string, string | number | boolean>;

let client: Promise<PostHog | null> | undefined;

// load starts PostHog once, in the browser only; it resolves to null where it cannot.
function load(): Promise<PostHog | null> {
  if (typeof window === "undefined") {
    return Promise.resolve(null);
  }
  client ??= import("posthog-js/dist/module.slim.no-external")
    .then(({ posthog }) => {
      posthog.init(posthogKey, {
        api_host: posthogHost,
        autocapture: false,
        capture_pageview: false,
        capture_pageleave: false,
        capture_dead_clicks: false,
        capture_heatmaps: false,
        capture_exceptions: false,
        capture_performance: false,
        rageclick: false,
        disable_session_recording: true,
        disable_surveys: true,
        disable_product_tours: true,
        disable_conversations: true,
        disable_web_experiments: true,
        disable_external_dependency_loading: true,
        advanced_disable_flags: true,
        persistence: "memory",
        person_profiles: "identified_only",
        respect_dnt: true,
        mask_personal_data_properties: true,
      });
      return posthog;
    })
    .catch(() => null);
  return client;
}

// capture sends event with props. A click that leaves the page sends by beacon, which the browser finishes after the page is gone.
export function capture(event: string, props?: Props, leaving = false): void {
  void load().then((ph) => ph?.capture(event, props, leaving ? { transport: "sendBeacon" } : undefined));
}

// captureInstallCopied records the Linux install command copied, which downloads Kando without a click on any link.
export function captureInstallCopied(lang: string): void {
  capture("install_command_copied", { os: "linux", page: "home", lang });
}

// capturePageview records the page that loaded: its kind (home, sites, privacy, plugin, 404) and language.
export function capturePageview(page: string, lang: string): void {
  capture("$pageview", { page, lang });
}

// fileOS is the system a release file is for, by its name (lib/site.ts's macDisk, windowsSetup, debPackage, archPackage, appImage).
function fileOS(name: string): string {
  if (name.includes("-macos-")) {
    return "macos";
  }
  if (name.includes("-windows-")) {
    return "windows";
  }
  if (name.includes("-linux-")) {
    return "linux";
  }
  return "other";
}

// fileArch is the architecture a release file is for, by its name.
function fileArch(name: string): string {
  const m = name.match(/-(arm64|x64|amd64|x86_64|aarch64)[-.]/);
  return m?.[1] ?? "other";
}

// ctaEvent is the event a click on a link to href makes, or undefined for a link that is no call to action: a download of a release file or from a phone's store, the repository on GitHub, or EveryAPI. tab is the link's data-os: the download panel's tab that a link to the panel opens, as Windows and Linux under the headline, which downloads nothing yet and so is an event of its own.
export function ctaEvent(href: string, tab?: string): { event: string; props: Props } | undefined {
  if (href.startsWith("#") && tab) {
    return { event: "download_options_clicked", props: { tab } };
  }
  const download = releasesURL + "/download/";
  if (href.startsWith(download)) {
    const name = href.slice(href.lastIndexOf("/") + 1);
    return { event: "download_clicked", props: { os: fileOS(name), arch: fileArch(name), store: "github" } };
  }
  if (href.startsWith(testFlightURL)) {
    return { event: "download_clicked", props: { os: "ios", store: "testflight" } };
  }
  if (href.startsWith(googlePlayURL)) {
    return { event: "download_clicked", props: { os: "android", store: "google_play" } };
  }
  if (href === repoURL || href === releasesURL || href.startsWith(repoURL + "#") || href.startsWith(repoURL + "/releases")) {
    return { event: "github_clicked", props: { target: href.startsWith(releasesURL) ? "releases" : "repository" } };
  }
  if (href.startsWith(everyAPIURL)) {
    return { event: "everyapi_clicked", props: {} };
  }
  return undefined;
}

// placement names where on the page a link is: the section its heading labels (hero, open, cta, …), or the header or footer.
function placement(link: Element): string {
  const labelled = link.closest("[aria-labelledby]")?.getAttribute("aria-labelledby");
  if (labelled) {
    return labelled.replace(/-title$/, "");
  }
  return link.closest("header, footer")?.localName ?? "page";
}

// listenForCTAs captures the clicks on the calls to action, one listener on the document for every link, and returns what stops it. A middle click, which opens a link in a new tab, comes as auxclick rather than click; so does a right click, which only opens the browser's menu.
export function listenForCTAs(page: string, lang: string): () => void {
  const onClick = (event: MouseEvent) => {
    if (event.type === "auxclick" && event.button !== 1) {
      return;
    }
    const link = event.target instanceof Element ? event.target.closest("a[href]") : null;
    const href = link?.getAttribute("href");
    if (!link || !href) {
      return;
    }
    const cta = ctaEvent(href, link.getAttribute("data-os") ?? undefined);
    if (cta) {
      capture(cta.event, { ...cta.props, placement: placement(link), page, lang }, true);
    }
  };
  document.addEventListener("click", onClick);
  document.addEventListener("auxclick", onClick);
  return () => {
    document.removeEventListener("click", onClick);
    document.removeEventListener("auxclick", onClick);
  };
}

// startAnalytics records the page's view and listens for its calls to action, for the root component's effect, and returns what stops the listening.
export function startAnalytics(page: string, lang: string): () => void {
  capturePageview(page, lang);
  return listenForCTAs(page, lang);
}
