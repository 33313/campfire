import { test, expect } from "@playwright/test";

import { BUCKET_ICON_GROUPS, BUCKET_ICONS, BUCKET_COLOURS }
  from "../internal/web/src/lib/icons.js";

test("the bucket sets are the server's, in order", async ({ request }) => {
  const { bucketIcons, bucketColors } = await (await request.get("/api/instance")).json();
  expect(Object.keys(BUCKET_ICONS)).toEqual(bucketIcons);
  expect(Object.values(BUCKET_ICON_GROUPS).flatMap(Object.keys)).toEqual(bucketIcons);
  expect(Object.keys(BUCKET_COLOURS)).toEqual(bucketColors);
});
