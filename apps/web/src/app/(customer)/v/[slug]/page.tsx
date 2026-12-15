import { StorePage } from "./store-page";

export default async function CustomerStorePage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  return <StorePage slug={slug} />;
}
