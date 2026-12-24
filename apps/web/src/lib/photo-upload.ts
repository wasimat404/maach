import { api } from "@/lib/api";
import { PHOTO_TYPE } from "@/lib/photo";

/** What sending a photograph failed at, when it was not the API refusing. */
export class PhotoNotSent extends Error {}

/** What a photograph of an order is for. A key handed out for one cannot be used for the other. */
export type PhotoPurpose = "review" | "issue";

/**
 * Sends one photograph to the bucket and returns the key it is named by when
 * the review or the report is sent. The API says where to send it; the file
 * itself never passes through the API on its way in.
 */
export async function sendPhoto(purpose: PhotoPurpose, orderId: string, photo: Blob): Promise<string> {
  const request = { params: { path: { id: orderId } }, body: { size_bytes: photo.size } };
  const { data } =
    purpose === "review"
      ? await api.POST("/v1/orders/{id}/review/photos", request)
      : await api.POST("/v1/orders/{id}/issue/photos", request);
  if (!data) {
    throw new PhotoNotSent();
  }
  const sent = await fetch(data.upload_url, { method: "PUT", headers: { "Content-Type": PHOTO_TYPE }, body: photo });
  if (!sent.ok) {
    throw new PhotoNotSent();
  }
  return data.key;
}
