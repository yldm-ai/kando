// The calls to action the analytics count (src/lib/analytics.ts): a click on a download says only which system and architecture it was for, and a link that is no call to action makes no event.
import { expect, it } from "vite-plus/test";
import { ctaEvent } from "../src/lib/analytics";
import { debPackage, everyAPIURL, googlePlayURL, macDisk, releaseFileURL, releasesURL, repoURL, testFlightURL, windowsSetup } from "../src/lib/site";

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
