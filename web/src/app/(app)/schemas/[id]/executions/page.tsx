import { redirect } from "next/navigation";

// Execution history moved to run-based pages.
export default async function LegacyExecutionsPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  redirect(`/schemas/${id}/runs`);
}
