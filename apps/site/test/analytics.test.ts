// The calls to action the analytics count (src/lib/analytics.ts): a click on a download says only which system and architecture it was for, and a link that is no call to action makes no event.
import { afterEach, expect, it, vi } from "vite-plus/test";
import { ctaEvent } from "../src/lib/analytics";
import {
  debPackage,
  everyAPIURL,
  googlePlayURL,
  installCommand,
  macDisk,
  releaseFileURL,
  releasesURL,
  repoURL,
  testFlightURL,
  windowsSetup,
} from "../src/lib/site";
import { attr, builtLangs, pageFile, readOut, tags, text } from "./helpers";

it("names the system and architecture of a release file's download", () => {
  expect(ctaEvent(releaseFileURL("1.2.3", macDisk("1.2.3", "arm64")))).toEqual({
    event: "download_clicked",
    props: { os: "macos", arch: "arm64", store: "github" },
  });
  expect(ctaEvent(releaseFileURL("1.2.3", windowsSetup("1.2.3", "amd64")))?.props).toEqual({ os: "windows", arch: "x64", store: "github" });
  expect(ctaEvent(releaseFileURL("1.2.3", debPackage("1.2.3", "arm64")))?.props).toEqual({ os: "linux", arch: "arm64", store: "github" });
});

it("counts the phone apps' stores, the repository and EveryAPI", () => {
  expect(ctaEvent(testFlightURL)).toEqual({ event: "download_clicked", props: { os: "ios", store: "testflight" } });
  expect(ctaEvent(googlePlayURL)).toEqual({ event: "download_clicked", props: { os: "android", store: "google_play" } });
  expect(ctaEvent(repoURL)?.event).toBe("github_clicked");
  expect(ctaEvent(releasesURL)?.props).toEqual({ target: "releases" });
  expect(ctaEvent(everyAPIURL)?.event).toBe("everyapi_clicked");
});

it("makes no event for a link that is no call to action", () => {
  for (const href of ["#start", "/privacy/", "/zh-CN/", "mailto:support@yldm.ai"]) {
    expect(ctaEvent(href), href).toBeUndefined();
  }
});

it("counts a link to a tab of the download panel apart from a download", () => {
  expect(ctaEvent("#start", "linux")).toEqual({ event: "download_options_clicked", props: { tab: "linux" } });
});

// The links as the pages really have them, not as this test writes them: a download button whose address the analytics would not know fails here.
it("knows every download link of the built home pages", () => {
  for (const l of builtLangs()) {
    const html = readOut(pageFile(l));
    const events = tags(html, "a").flatMap((a) => ctaEvent(attr(a, "href"), attr(a, "data-os") || undefined) ?? []);
    const downloads = events.filter((e) => e.event === "download_clicked").map((e) => `${e.props["os"]} ${e.props["arch"] ?? ""}`.trim());
    // The hero's and the closing call's button, and the panel's tabs.
    expect(downloads.toSorted(), l.code).toEqual(
      [
        ...["macos arm64", "macos arm64", "macos arm64", "macos x64"],
        ...["linux x64", "linux arm64", "windows x64", "windows arm64"],
        ...["ios", "ios", "android", "android"],
      ].toSorted(),
    );
    expect(events.filter((e) => e.event === "download_options_clicked").length, l.code).toBe(2);
    // No link to a file or a store is left out for being written another way.
    const files = tags(html, "a").filter((a) => /\.(dmg|exe|deb|AppImage|apk)$|testflight|play\.google/.test(attr(a, "href")));
    expect(files.length, l.code).toBe(downloads.length);
    // The install command, whose copy button captureInstallCopied counts, is on the page.
    expect(text(html), l.code).toContain(installCommand);
  }
});

interface Sent {
  event: string;
  props: Record<string, unknown>;
  options: unknown;
}

// FakeLink stands in for the page's Element: a link with its attributes, in the section named labelled.
class FakeLink {
  constructor(
    readonly attrs: Record<string, string>,
    readonly labelled: string,
  ) {}
  getAttribute(name: string): string | null {
    return this.attrs[name] ?? null;
  }
  closest(selector: string): FakeLink | null {
    if (selector === "a[href]") {
      return this;
    }
    return selector === "[aria-labelledby]" ? new FakeLink({ "aria-labelledby": this.labelled }, "") : null;
  }
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.doUnmock("posthog-js/dist/module.slim.no-external");
  vi.resetModules();
});

it("sends a click by beacon, even one made before PostHog has loaded, and a middle click but no right click", async () => {
  const sent: Sent[] = [];
  const listeners = new Map<string, (event: unknown) => void>();
  vi.stubGlobal("window", {});
  vi.stubGlobal("Element", FakeLink);
  vi.stubGlobal("document", {
    addEventListener: (type: string, fn: (event: unknown) => void) => listeners.set(type, fn),
    removeEventListener: (type: string) => listeners.delete(type),
  });
  vi.resetModules();
  vi.doMock("posthog-js/dist/module.slim.no-external", () => ({
    posthog: {
      init: () => undefined,
      capture: (event: string, props: Record<string, unknown>, options: unknown) => sent.push({ event, props, options }),
    },
  }));
  const { startAnalytics } = await import("../src/lib/analytics");
  const stop = startAnalytics("home", "ja");
  const link = new FakeLink({ href: releaseFileURL("1.2.3", macDisk("1.2.3", "arm64")) }, "hero-title");
  // Nothing is awaited between the page's start and the clicks, so PostHog has not loaded yet.
  listeners.get("click")?.({ type: "click", button: 0, target: link });
  listeners.get("auxclick")?.({ type: "auxclick", button: 1, target: link });
  listeners.get("auxclick")?.({ type: "auxclick", button: 2, target: link });
  listeners.get("click")?.({ type: "click", button: 0, target: new FakeLink({ href: "/privacy/" }, "") });
  await vi.waitFor(() => expect(sent.length).toBe(3));
  const click = {
    event: "download_clicked",
    props: { os: "macos", arch: "arm64", store: "github", placement: "hero", page: "home", lang: "ja" },
    options: { transport: "sendBeacon" },
  };
  expect(sent).toEqual([{ event: "$pageview", props: { page: "home", lang: "ja" }, options: undefined }, click, click]);
  stop();
  expect(listeners.size).toBe(0);
});
