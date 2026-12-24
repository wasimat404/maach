// Where the photographs of reviews are uploaded to and shown from: the origin
// of the media bucket. The browser may load images from it and send uploads
// to it, and from nowhere else outside this site and the API, so the page's
// policy has to name it (see lib/content-policy.ts).
//
// Locally that is LocalStack. In production it is the bucket's own address,
// such as https://maach-media.s3.ap-south-1.amazonaws.com, and has to be given
// when the app is built: without it every photograph would be refused by the
// policy, and silently.
export function mediaOrigin(): string {
  const url = process.env.NEXT_PUBLIC_MEDIA_ORIGIN;
  if (!url) {
    if (process.env.NODE_ENV !== "production") {
      return "http://localhost:4566";
    }
    throw new Error("NEXT_PUBLIC_MEDIA_ORIGIN must be set when building for production");
  }
  return new URL(url).origin;
}

// Where a shop's documents are uploaded to when it registers: the origin of
// the bucket that holds them, which is not the media bucket (see the API's
// S3_KYC_BUCKET). The browser only ever sends files there; nothing in it is
// shown on a page, so the policy lets requests go to it and no images come
// from it. Required for a production build for the reason above.
export function documentsOrigin(): string {
  const url = process.env.NEXT_PUBLIC_DOCUMENTS_ORIGIN;
  if (!url) {
    if (process.env.NODE_ENV !== "production") {
      return "http://localhost:4566";
    }
    throw new Error("NEXT_PUBLIC_DOCUMENTS_ORIGIN must be set when building for production");
  }
  return new URL(url).origin;
}
