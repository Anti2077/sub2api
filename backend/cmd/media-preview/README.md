# Offline media preflight

Run from backend. Reads JSON Lines on stdin, has no network transport and always emits enabled=false. Do not send credentials or URLs. All supplier prices are snapshot estimates in integer CNY fen. They never set a customer tariff.

```sh
go run ./cmd/media-preview <<'JSON'
{"Group":"Image2专线","Model":"m-img-2-fast","Quality":"default"}
{"Group":"Image2专线","Model":"gpt-img-2","Quality":"2k"}
{"Group":"特价视频专线","Model":"h3","Quality":"768p","Ratio":"4:3","Seconds":4}
{"Group":"即梦反代","Model":"sd-2.6-flash","Quality":"480p","Ratio":"16:9","Seconds":4,"Videos":1,"ReferenceSeconds":3}
JSON
```

The source snapshot in internal/pkg/monomedia/catalog.json contains the public media directory on 2027-01-01 at 18:05 Beijing time, limited to image and video. Require the exact group, model and lowercase tier. Keep default separate from explicit levels. Empty dimensions stay unspecified. A text template can omit size or propose a square for testing. It does not guarantee a pixel mapping, supported format, single output or successful delivery. No reference asset is serialized. Counts and whole measured reference seconds are for offline quoting only. Missing limits, ambiguous rates, unsupported roles and conflicts fail closed. Unknown input IDs have no fallback.

A supplier addition never activates a gateway route. Validate actual media bytes, expiry, identity, settlement and refund evidence for each concrete combination before adding a retail variant. Keep the original unique purchase records and durable video holds. Match the same variant in both authorized catalogs and in request validation. Never use supplier procurement estimates as the customer balance charge.

Run `go test -tags unit ./internal/pkg/monomedia ./internal/pkg/asyncvideo` and `go test -tags unit ./internal/service -run 'TestMono|TestAsyncVideo'`. The route suite runs under integration with an isolated Postgres instance.
