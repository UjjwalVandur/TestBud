import { clerkMiddleware } from "@clerk/nextjs/server";

// Next.js 16 renamed Middleware to Proxy. The proxy only establishes the Clerk
// session; authorization happens where protected content is rendered (the
// (app) route-group layout calls auth.protect()), as Clerk recommends instead
// of path-matching in middleware.
export default clerkMiddleware({
  signInUrl: "/sign-in",
  signUpUrl: "/sign-up",
});

export const config = {
  matcher: [
    // Skip Next.js internals and static files, unless found in search params.
    "/((?!_next|[^?]*\\.(?:html?|css|js(?!on)|jpe?g|webp|png|gif|svg|ttf|woff2?|ico|csv|docx?|xlsx?|zip|webmanifest)).*)",
    // Always run for API routes.
    "/(api|trpc)(.*)",
  ],
};
