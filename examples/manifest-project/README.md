# An editable fake fleet

Copy `omabit.manifest` to your Urbit code repository, then review:

```sh
omabit project plan
omabit project up --runner YOUR_RUNNER
omabit project observe --runner YOUR_RUNNER --project example
```

The starter uses eight fake identities under ~zod and ~nec. Trim `ships`, change
per-ship limits or project defaults, and select a personal runtime/pill before
starting it on a smaller machine. Aggregate budgets are advisory. The default
per-ship limits are4 GiB RAM, no swap and two CPUs; startup concurrency is two.
HTTP ports8080–8087 are runner-loopback ports and may be changed or set to0 for
automatic assignment. Native control is explicitly enabled in this example.

Keep the manifest, pill/runtime hashes and checkpoint annotations in Git. Keep
large pills/binaries in your artifact collection or use explicit HTTPS sources.
Use a stopped fleet checkpoint to skip fresh bootstrap, and `up --project example`
to restart that saved fleet without reapplying repository defaults. Cleanup is
explicit; see the [guide](../../docs/manifest-projects.md).
