## Keenable (live web search and fetch)

The `keenable` Python SDK is installed. Reach for it whenever a task needs
facts beyond your knowledge cutoff or the contents of a specific URL.

    from keenable import Keenable
    keenable = Keenable()                                    # key (if any) handled by the proxy

    results = keenable.search("fastest inference providers 2026", max_results=5)
    print(results.to_context())                              # numbered, citable block

    pages = keenable.fetch([r.url for r in results.results[:2]], max_chars=20000)
    for page in pages.results:                               # results[i] is for urls[i]
        print(page.error or page.content)                    # clean markdown

Constraints that come from the sandbox, not from Keenable:

- This kit adds `api.keenable.ai` to the sandbox network policy; it does not
  open the web. Hosts outside the policy return a proxy 403 to curl or
  requests, so read any URL you find in a result through `keenable.fetch`
  instead. Under a deny-all policy, `api.keenable.ai` is the only web host.
- With no stored key the SDK uses Keenable's public tier, which has a lower
  hourly rate limit. A rate-limit error means wait, or ask the user to run
  `sbx secret set -g keenable`; it is not a misconfigured kit.
- Keenable logs requests under its default data policy, with or without a key
  (https://docs.keenable.ai/data-privacy); do not send secrets in queries or URLs.
- `fetch` returns a per-URL `error` inside a successful response, so check
  `page.error` before using `page.content`.
