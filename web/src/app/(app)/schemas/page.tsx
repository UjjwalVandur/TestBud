import { redirect } from "next/navigation";

// Specs are browsed per project now.
export default function SchemasIndex() {
  redirect("/projects");
}
