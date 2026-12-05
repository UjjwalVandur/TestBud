"use client";

import { useAuth } from "@clerk/nextjs";
import Link from "next/link";

import { Button } from "@/components/ui/button";

/** Sign-in/up or dashboard links depending on session; client-side so the page stays static. */
export function AuthButtons({ size = "default" }: { size?: "default" | "lg" }) {
  const { isLoaded, isSignedIn } = useAuth();
  if (isLoaded && isSignedIn) {
    return (
      <Button asChild size={size}>
        <Link href="/dashboard">Open dashboard</Link>
      </Button>
    );
  }
  return (
    <>
      <Button asChild variant="ghost" size={size}>
        <Link href="/sign-in">Sign in</Link>
      </Button>
      <Button asChild size={size}>
        <Link href="/sign-up">Get started</Link>
      </Button>
    </>
  );
}

export function PrimaryCta() {
  const { isLoaded, isSignedIn } = useAuth();
  const signedIn = isLoaded && isSignedIn;
  return (
    <Button asChild size="lg" className="h-10 px-4">
      <Link href={signedIn ? "/dashboard" : "/sign-up"}>{signedIn ? "Open dashboard" : "Start testing your API"}</Link>
    </Button>
  );
}
