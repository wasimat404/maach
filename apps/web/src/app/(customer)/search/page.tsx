import { redirect } from "next/navigation";

// Search moved into Explore. Old links and bookmarks still land somewhere.
export default function SearchPage() {
  redirect("/explore");
}
