# Why the phone says the pairing code is missing

- Date: 2026-11-28
- Type: bug-postmortem
- Questions: Why does the pair page say the code is missing when the terminal shows one? Does the server drop the query? Does the terminal QR still encode the URL the page can read? What should the phone open so a wrapped or query-stripped scan still pairs?

## Recommendation

Put the token in the path, `/pair/<token>`, and keep accepting `?code=` as a second input. Draw the QR with one column per module, using half-blocks, so a level-M symbol plus its quiet zone fits in 80 columns. The page must treat `/pair/<token>` as the pair route and read that segment.

The missing-code screen is shown only when `location.search` has no `code`. The file server does not remove the query. A 90-column QR wraps on an 80-column terminal, so the picture the phone scans is not the matrix that was encoded. A path token is still visible when the query is absent, and the shorter path URL fits on one 80-column line for the measured example host.

## Verdict table

| option | phone can see a token that is not in the query | QR fits in 80 columns | old `?code=` links still pair |
|---|---|---|---|
| Keep `?code=` and the `██` QR | no | no, measured 90 columns | yes |
| Path token only, same `██` QR | yes | no | no |
| Path token, still accept `?code=`, half-block QR | yes | yes, 45 columns for the measured symbol | yes |

## Findings

### Why the page says the code is missing

The pair screen's missing-code branch runs when the trimmed `code` query parameter is empty. The read uses `URLSearchParams(window.location.search)`. `Location.search` is the query string, a `?` plus the parameters, or `""` when the URL has no query [S5]. The URL Standard keeps the path and the query as separate parts, and `?` is what starts the query [S4]. A token that sits in the path is not in `location.search`.

The route check treats only `/pair` and `/pair/` as the pair route. `/pair/<token>` does not match. After a failed session check the pair screen can still appear, and it then reads only the query.

The Go static handler serves `index.html` for an unknown non-file path and does not redirect. It does not strip the query. When this screen is showing, the document URL had no non-empty `code` query at render time. A code that is only in the terminal, or only in the path, still produces this screen.

### What the QR actually is

`rsc.io/qr` `Encode` returns a square grid. `Size` is the number of modules on a side. Level M is the middle error-correction level [S1]. Denso Wave requires a four-module quiet zone on every side [S3].

Measured on 2026-11-28 with `rsc.io/qr` v0.2.0, level M, quiet zone 4, and the current two-column `██` renderer:

| payload | bytes | modules | columns | rows |
|---|---|---|---|---|
| `https://roam.example.ts.net/pair?code=` + 43-char token | 81 | 37 | 90 | 45 |
| `http://192.168.1.20:8080/pair?code=` + 43-char token | 78 | 37 | 90 | 45 |
| `https://roam.example.ts.net/pair/` + 43-char token | 76 | 37 | 90 | 45 |

The current renderer writes two columns per module. Tailscale's CLI hit the same shape: `██` made a login QR too tall for a normal 80×25 terminal, and the fix was half-blocks (`▀`, `▄`) so one column is one module [S2]. For the 37-module symbol above, half-blocks are 45 columns and about 23 rows. That fits an 80-column terminal. The path form does not shrink the symbol version, so it does not by itself stop the wrap.

The query-form example URL is 81 characters, so the printed line also wraps at 80. Its `?code=` prefix is 38 characters, so the first line of an 80-column wrap still contains `code`. A first-line open then sends a truncated token, which is a used-or-invalid code, not the missing-code screen. A terminal narrower than that prefix can drop `code` from the first line. The path form of the same example is 76 characters and fits on one line. A real origin longer than `https://roam.example.ts.net` can still wrap the path form. The QR width does not depend on that.

### What is not the cause

The manifest `start_url` is the URL to load when the user launches an installed app from the home screen [S6]. A normal browser navigation to a scanned URL is not that launch. There is no service worker in the web app. Production rendering does not double-post the way React development Strict Mode does. An empty or already used token is a 401 from `POST /api/v1/pair`, which the page shows as a pairing error, not as the missing-code screen.

## Trade-offs

The token moves into the path, so it shows up in the same places a query token already showed up: the terminal, the phone history, and the server access log. It stays single-use and five minutes. Old links that use `?code=` still pair. The QR gets shorter and wider in module density; level M and the four-module quiet zone stay.

## Knowledge gaps

- The phone's terminal width was not measured. The 90-column wrap is true for an 80-column terminal. A wider terminal would not wrap this symbol.
- Whether a particular phone scanner opens the printed text, a damaged QR, or a previously scanned URL was not captured. The Apple Developer Forums thread about Safari reusing an older QR URL could not be retrieved (bot wall), so that mechanism stays unverified.
- An installed home-screen icon opens `start_url` `/` and would drop a pairing token [S6]. That is a different action from scanning into the browser.

## Sources

| id | tier | title | url | retrieved |
|---|---|---|---|---|
| S1 | 1 | rsc.io/qr package docs, v0.2.0 | https://pkg.go.dev/rsc.io/qr | 2026-11-28 |
| S2 | 1 | tailscale issue 17083, QR too tall for 80×25 | https://github.com/tailscale/tailscale/issues/17083 | 2026-11-28 |
| S3 | 1 | Denso Wave, quiet zone is four modules | https://www.qrcode.com/en/howto/code.html | 2026-11-28 |
| S4 | 1 | URL Standard, path and query are separate | https://url.spec.whatwg.org/ | 2026-11-28 |
| S5 | 1 | MDN Location.search | https://developer.mozilla.org/en-US/docs/Web/API/Location/search | 2026-11-28 |
| S6 | 1 | W3C App Manifest, start_url | https://www.w3.org/TR/appmanifest/#start_url-member | 2026-11-28 |

## Anecdotes (optional)

| pointer | note |
|---|---|
| https://developer.apple.com/forums/thread/738411 | Reported Safari reuse of an older scanned URL when only the query changes. Page did not load. Not used as evidence. |
