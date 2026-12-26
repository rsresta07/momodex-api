# Notifications

Push messages through Firebase, plus a list in the app. Ported from `push-notification-kit` by way of Budget Predictor. Without the four settings below, the site shows nothing about notifications and everything else works as usual.

## What is sent

| Kind | When | To |
|---|---|---|
| `spots` | A spot is added | Everyone who had an account by then, except admins |
| `reviews` | The critic logs a visit that becomes the spot's score | People who rated that spot |
| `ratings` | Someone rates a spot | Admins |

Each person can switch a kind off. It is then still listed, only not pushed. Comments are never in the message, because it shows on lock screens.

## Set it up

Make a Firebase project just for Momodex. Do not reuse keys from another project.

1. Open <https://console.firebase.google.com> and add a project. Analytics is not needed.
2. **Project settings → General → Your apps → Web (`</>`)**: register an app and note `apiKey` and `appId`.
3. **Project settings → Cloud Messaging → Web Push certificates → Generate key pair**: note the key.
4. **Project settings → Service accounts → Generate new private key**: downloads a JSON file. It is a **secret**: keep it outside the project folders and never commit or send it.
5. Fill in `.env` and restart the API:

   | Name | Value |
   |---|---|
   | `FIREBASE_WEB_API_KEY` | `apiKey` |
   | `FIREBASE_WEB_APP_ID` | `appId`, like `1:123456:web:abc` |
   | `FIREBASE_WEB_VAPID_KEY` | The key from step 3 |
   | `FIREBASE_SERVICE_ACCOUNT` | The JSON as one line: `base64 -w0 key.json` |

6. The API log says `Notifications are on`, or names the setting that is wrong.
7. On the site: sign in, open the bell, **Turn on**, then **Send a test**.

Check it on real devices before relying on it: with the site closed, on Android, on a computer, and on an iPhone. An iPhone needs iOS 16.4 or newer, and Momodex must be installed to the Home Screen first.

## How it works

1. Saving a spot, review or rating calls `Service.Wake()`. The rules also run every 10 minutes, in case something was missed.
2. A rule in `internal/notify/rules.go` finds what happened in the last 24 hours. Its key makes each message go out once per person.
3. The queue in the `notifications` table sends it, trying up to 5 times. Devices Firebase no longer knows are removed.
4. `momodex-ui/public/sw.js` shows the message and opens the right page on tap.

A sleeping free server sends nothing until it wakes.

## When nothing arrives

| Check | How |
|---|---|
| Is it on? | The API log at startup |
| Does the person have a device? | A row in `push_tokens` |
| What happened to the message? | `status` and `last_error` in `notifications`; per device in `notification_deliveries` |
| `no device` | Nobody turned it on in that browser |
| `SENDER_ID_MISMATCH` | The web values and the service account come from different Firebase projects |
| Brave | Turn on "Use Google services for push messaging" |
