// Getting a photograph ready to send with a review.
//
// A phone's camera makes a file of several megabytes with where and when it
// was taken written inside. What a review needs is a picture a few hundred
// kilobytes in size that says nothing but what it shows. Drawing the picture
// onto a canvas and saving the canvas does both: it is made smaller, and a
// canvas holds pixels only. The API does not rely on this; it writes every
// photograph out again itself before keeping it.

/** The longer side of a photograph as it is sent, in pixels. */
const LONGEST_SIDE = 1600;

/** The most bytes the API accepts for one photograph. */
export const MAX_PHOTO_BYTES = 1_500_000;

/** What the API stores and the only kind of file it takes. */
export const PHOTO_TYPE = "image/jpeg";

// Tried in turn until the file is small enough. The first nearly always is.
const QUALITIES = [0.85, 0.7, 0.55, 0.4];

/** Why a file could not be made into a photograph to send. */
export type PhotoProblem =
  // The file is not a picture this browser can open.
  | "not-a-picture"
  // It could not be made small enough, which a photograph always can.
  | "too-large";

function save(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, PHOTO_TYPE, quality));
}

/**
 * Makes a chosen file into the JPEG that is sent: at most LONGEST_SIDE pixels
 * on its longer side, the right way up, with nothing in it but the picture.
 * Rejects with an Error whose message is a PhotoProblem.
 */
export async function shrink(file: Blob): Promise<Blob> {
  let picture: ImageBitmap;
  try {
    // "from-image" turns the picture the way the camera was held, which the
    // file records beside the pixels and the saved copy will no longer say.
    picture = await createImageBitmap(file, { imageOrientation: "from-image" });
  } catch {
    throw new Error("not-a-picture" satisfies PhotoProblem);
  }
  try {
    const scale = Math.min(1, LONGEST_SIDE / Math.max(picture.width, picture.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.round(picture.width * scale));
    canvas.height = Math.max(1, Math.round(picture.height * scale));
    const context = canvas.getContext("2d");
    if (!context) {
      throw new Error("not-a-picture" satisfies PhotoProblem);
    }
    // JPEG has no transparency; without this a cut-out picture gets a black ground.
    context.fillStyle = "#fff";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(picture, 0, 0, canvas.width, canvas.height);

    for (const quality of QUALITIES) {
      const saved = await save(canvas, quality);
      if (saved && saved.size <= MAX_PHOTO_BYTES) {
        return saved;
      }
    }
    throw new Error("too-large" satisfies PhotoProblem);
  } finally {
    picture.close();
  }
}

/** Reads the reason out of what shrink rejected with. */
export function photoProblem(reason: unknown): PhotoProblem {
  return reason instanceof Error && reason.message === "too-large" ? "too-large" : "not-a-picture";
}
