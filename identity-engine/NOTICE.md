# LM Fingerpoint Detector notice

This worker vendors the MIT licensed `Ikaleio/dubias` (formerly `Ikaleio/lm-detector`) source at commit
`aa45af3b51486be84e43c47a9c1dda806a1caf36`:
https://github.com/Ikaleio/dubias

The vendored source, detector, reference bank and calibration data are kept
under `vendor/lm-detector`. `manifest.json` records SHA-256 checksums and the
build verifies them before compiling. The local HTTP adapter and Sub2API
integration are original modifications; they run on Node 24 and only bind the
worker to loopback.

Historical BazaarLink reports and their official links remain readable in the
database/UI. New runs never call BazaarLink or require a public Base URL.
