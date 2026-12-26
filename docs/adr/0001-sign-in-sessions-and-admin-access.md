# ADR-0001: Sign-in, sessions and admin access

**Status:** Accepted and built, 2026-12-26
**Date:** 2026-12-26
**Deciders:** Project owner

## Context

Anyone may read Momodex. Two things need an identity: commenting (any signed-in person) and adding spots (the admin, who is the critic). The critic score is only worth something if nobody else can publish one.

The current sign-in does not protect that:

- `/auth/demo-login` is public. It gives the admin role to anyone who asks, and signs the caller in as any existing user whose email they send.
- It is the only sign-in that works. The Google button shows an alert.
- `JWT_SECRET` from `.env` is ignored, so tokens are signed with a key written in the source.
- The Google token check, once used, would accept a token issued for a different app.
- The token sits in `localStorage`, readable by any script on the page, and carries the role for 7 days, so removing someone's admin role does not take effect until it expires.

Constraints: one maintainer, no budget for paid services, few users, one Go API and one Next.js site. The site is not known to be online yet, so changing the sign-in should not disturb real users.

## Decision

Use Google as the only sign-in, with our own session in an HttpOnly cookie, following the design already running in the owner's Budget Predictor project.

1. **Google only.** The API verifies the ID token itself against Google's published keys: signature, audience, issuer, expiry and verified email. People are matched by Google's permanent subject id first, then by verified email.
2. **Cookie session.** A JWT in a cookie that is `HttpOnly`, `SameSite=Lax`, and `Secure` over HTTPS. The browser stores no token.
3. **One origin.** Next.js forwards `/api/*` to the Go API, so the browser only talks to the site and no cross-origin cookie is needed. CORS allows listed origins only.
4. **Admin is checked in the database** on each admin request, not read from the token. `ADMIN_EMAIL` decides who is admin at every sign-in, not only the first.
5. **No demo login,** not even for development. The first draft kept one behind a setting; the owner chose to match Budget Predictor.
6. **No default secret.** The API refuses to start without `JWT_SECRET`, and reads it after `.env` is loaded.

## Options Considered

### Option A: Repair the current design (Bearer token in `localStorage`)

| Dimension | Assessment |
|---|---|
| Complexity | Low: smallest change |
| Cost | Free |
| Scalability | Good: no session storage |
| Team familiarity | High: already in the code |

**Pros:** Least work. No cookie or proxy setup. Suits a future phone app.
**Cons:** A script injected into the page can steal a token valid for 7 days, the admin's included.

### Option B: Google sign-in with a cookie session (chosen)

| Dimension | Assessment |
|---|---|
| Complexity | Medium: the UI and API both change |
| Cost | Free |
| Scalability | Good: one small database read per admin request |
| Team familiarity | High: same design as Budget Predictor |

**Pros:** Page scripts cannot read the session. No passwords to store. Tested code to adapt. Two projects that work the same way.
**Cons:** Everyone needs a Google account. Every API call passes through the Next.js host. Cookies bring cross-site request risk, which `SameSite=Lax` and never changing data on `GET` keep small.

### Option C: A hosted sign-in service (Clerk, Auth0, Supabase Auth)

| Dimension | Assessment |
|---|---|
| Complexity | Medium: less code, one more system to set up |
| Cost | Usually a free tier; limits and prices not checked |
| Scalability | High |
| Team familiarity | Low |

**Pros:** More sign-in methods, account recovery and user management included.
**Cons:** Another provider to depend on. Users still have to be linked to our `users` table. More than one admin and simple comments need.

## Trade-off Analysis

All three can close the urgent holes, which are the open demo login, the known signing key and the missing audience check. They differ in what happens afterwards.

**A against B** is less work now against less damage later. Momodex shows text written by strangers, and React escapes it today, but one mistake would expose the admin's token under A. Under B such a script could still act while the page is open, but could not take the session away. With code to adapt, the extra work for B is modest.

**B against C** is a little code of our own against a dependency. C becomes attractive if people ask for sign-in without Google.

The main cost of B is shutting out people without a Google account. Reading stays public, so they lose only commenting.

## Consequences

**Easier**
- Trusting the critic score: only the configured admin can publish one.
- Removing an admin: it takes effect on the next request.
- UI code: no token handling in `api.ts`.

**Harder**
- Local setup needs a Google client ID that allows `http://localhost:3000`.
- Testing with `curl` needs a cookie.
- A future phone app would need its own token flow.

**To revisit**
- If people want to sign in without Google.
- If there is more than one critic: `ADMIN_EMAIL` holds a single address.
- Comments store a name, not a user id. Limiting people to one rating per spot needs that link, and a separate decision.

## Action Items

1. [x] API: Google token check, cookie session, admin checked in the database, demo login removed, `JWT_SECRET` required, CORS limited, tests.
2. [x] UI: `/api/*` forwarded, Google button, `useAuth()`, no token in `localStorage`.
3. [x] `.gitignore` added and `.env` no longer tracked.
4. [ ] In Google's console, allow `http://localhost` and `http://localhost:3000` for the client ID in use, then sign in once for real.
5. [ ] Change the database password in `.env` if it is used elsewhere; the old file stays in git history. Stop tracking `build/main`.
6. [ ] Before going online: set `ALLOWED_ORIGINS`, and add the site's address to the Google client ID.

Admins left over from the demo login are harmless: nobody can sign in as them without that Google account, and signing in resets the role.
